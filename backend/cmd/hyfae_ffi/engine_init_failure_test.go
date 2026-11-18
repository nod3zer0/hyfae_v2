package main

// User-testing ticket 01: a node that cannot boot must say why, in a form the
// app can put on a screen. What this replaces is three log.Fatalf calls
// inside a package compiled as `c-shared` and loaded into a live Flutter
// isolate: the process carrying the window exited, so "the data directory is
// full" and "the app closed" were the same event to the person watching.
//
// A Go test cannot assert "the host process survived" more strongly than by
// being a process that goes on running after the call, which is exactly what
// each of these does: the first assertion is that the test binary is still
// here to make the second one.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInitEngineReportsAMalformedConfig(t *testing.T) {
	// A truncated/corrupt host config must not silently become a zero-valued
	// boot: every default would be invented on the caller's behalf, with the
	// failure surfaces later and much further from the actual mistake.
	initErr := InitEngine("{")
	if initErr == nil {
		t.Fatal("InitEngine accepted a config it cannot parse")
	}
	failure := decodeLastInitError(t)
	if failure.Stage != "config" {
		t.Errorf("stage = %q, want %q", failure.Stage, "config")
	}
	if failure.Reason != ReasonStorage {
		t.Errorf("reason = %q, want %q", failure.Reason, ReasonStorage)
	}
	if !strings.Contains(failure.Message, "config") {
		t.Errorf("message %q does not carry the stage", failure.Message)
	}
}

func TestInitEngineReportsAStoreThatWillNotOpen(t *testing.T) {
	// A DSN whose parent directory does not exist: sqlite refuses it for the
	// same reason it refuses a full disk or a read-only folder on a real
	// device. dataDir stays writable so the identity stage succeeds and the
	// failure lands where the assertion says it lands.
	dir := t.TempDir()
	// The account first, and deliberately outside the config under test: since
	// user-testing ticket 05 boot resolves the key before it opens the store, so
	// without an account here this test would fail one stage earlier and assert
	// nothing about the store. (On the js build this pre-step cannot persist,
	// which is why this file's assertions run on the tiers that own a data
	// directory — the js build only has to keep compiling it.)
	if _, err := accountFor(engineConfigSpec{DataDir: dir, CreateAccount: true, Password: testPassphrase}); err != nil {
		t.Fatalf("setup: create the account: %v", err)
	}
	config, err := json.Marshal(map[string]any{
		"dataDir":  dir,
		"dbDsn":    filepath.Join(dir, "no-such-directory", "hyfae_v3.db"),
		"password": testPassphrase,
	})
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}

	initErr := InitEngine(string(config))
	if initErr == nil {
		t.Fatal("InitEngine accepted a store it cannot open")
	}
	if !strings.Contains(initErr.Error(), "store") {
		t.Errorf("returned error %q does not name the failing stage", initErr)
	}

	failure := decodeLastInitError(t)
	if failure.Stage != "store" {
		t.Errorf("stage = %q, want %q", failure.Stage, "store")
	}
	// The reason, which ticket 05 added: a store failure must not read to the
	// screen as anything about the passphrase. This is the case AccountReason's
	// default exists for — a failure with no account error inside it.
	if failure.Reason != ReasonStorage {
		t.Errorf("reason = %q, want %q", failure.Reason, ReasonStorage)
	}
	// The message is the verbatim engine text: what a report pastes, and the
	// reason it travels at all is that no screen can reconstruct it locally.
	if !strings.Contains(failure.Message, "store") {
		t.Errorf("message %q does not carry the stage either", failure.Message)
	}
}

// TestInitEngineReportsTheAccountStageSeparately covers the half of ticket 05
// that the ABI carries: a boot that could not produce a key says so with stage
// "identity" AND a reason, because "identity" alone cannot tell a screen whether
// to ask for a passphrase, offer to create an account, or name a legacy file it
// will not read. The reason values themselves are exercised against the policy
// in account_test.go and against a real key file in identity_other_test.go; what
// is pinned here is that the field survives the trip through
// hy_last_error_json, which is where a renamed or dropped field would silently
// turn every lock screen into a generic error screen.
func TestInitEngineReportsTheAccountStageSeparately(t *testing.T) {
	dir := t.TempDir()
	config, err := json.Marshal(map[string]string{"dataDir": dir})
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}

	initErr := InitEngine(string(config))
	if initErr == nil {
		t.Fatal("InitEngine booted a device that has no account")
	}
	failure := decodeLastInitError(t)
	if failure.Stage != "identity" {
		t.Errorf("stage = %q, want %q", failure.Stage, "identity")
	}
	if failure.Reason != ReasonNoAccount {
		t.Errorf("reason = %q, want %q", failure.Reason, ReasonNoAccount)
	}
	if !strings.Contains(failure.Message, "no account") {
		t.Errorf("message %q does not say what went wrong in words a report can carry", failure.Message)
	}
}

func TestInitEngineClearsThePreviousFailureOnSuccess(t *testing.T) {
	// The stale-report case: hy_init fails, the user fixes the disk and
	// retries, and the retry succeeds. A screen reading the LAST failure
	// would then tell them about a problem they no longer have, so
	// InitEngine clears the record before anything in it can fail.
	// A data directory that exists and holds an account, and a DSN inside it
	// that cannot be created: the failure has to land on the store stage, which
	// it only can since ticket 05 if the key stage passed first. An empty config
	// (the version of this test before accounts) now fails at "identity"
	// instead, which would leave this test asserting the wrong stage on a green
	// run.
	dir := t.TempDir()
	if _, err := accountFor(engineConfigSpec{DataDir: dir, CreateAccount: true, Password: testPassphrase}); err != nil {
		t.Fatalf("setup: create the account: %v", err)
	}
	failed := filepath.Join(dir, "missing", "hyfae_v3.db")
	bad, err := json.Marshal(map[string]any{"dataDir": dir, "dbDsn": failed, "password": testPassphrase})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := InitEngine(string(bad)); err == nil {
		t.Fatal("setup: expected the unopenable store to fail")
	}
	if failure := decodeLastInitError(t); failure.Stage != "store" {
		t.Fatalf("setup: stage = %q, want the failure to land on the store", failure.Stage)
	}

	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()
	if got := LastInitErrorJSON(); got != "{}" {
		t.Errorf("LastInitErrorJSON() = %s after a successful boot, want {}", got)
	}

	// And the recovered boot ANSWERS, which is the difference between this
	// test and a call that merely returned nil.
	req, err := json.Marshal(EngineRequest{
		RequestID: 7,
		Module:    "identity",
		Operation: "whoami",
		Type:      "query",
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	if !EnqueueRequest(string(req)) {
		t.Fatal("the engine after a recovered boot refused a request")
	}
	// waitForRequest fails the test itself if requestId 7 never comes back, so
	// there is nothing to assert after it beyond reaching this line.
	waitForRequest(t, ch, 7, 5*time.Second)
}

// decodeLastInitError reads the ABI payload hy_last_error_json hands Dart.
// Asserting the encoded shape, not just the Go value, is the point: the
// screen branches on `stage`, and a field renamed on one side of the FFI
// boundary would otherwise show up as every failure looking "unknown".
func decodeLastInitError(t *testing.T) InitFailure {
	t.Helper()
	var failure InitFailure
	raw := LastInitErrorJSON()
	if err := json.Unmarshal([]byte(raw), &failure); err != nil {
		t.Fatalf("hy_last_error_json payload %q does not decode: %v", raw, err)
	}
	return failure
}

// jsonQuote exists because the config is a JSON string by contract, and a
// temp path on this machine can hold characters that a hand-written %q
// would get wrong in a way the test would misreport as an engine failure.
func jsonQuote(s string) string {
	encoded, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}
