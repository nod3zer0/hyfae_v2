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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInitEngineReportsAStoreThatWillNotOpen(t *testing.T) {
	// A DSN whose parent directory does not exist: sqlite refuses it for the
	// same reason it refuses a full disk or a read-only folder on a real
	// device. dataDir stays writable so the identity stage succeeds and the
	// failure lands where the assertion says it lands.
	dir := t.TempDir()
	config, err := json.Marshal(map[string]string{
		"dataDir": dir,
		"dbDsn":   filepath.Join(dir, "no-such-directory", "hyfae_v3.db"),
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
	// The message is the verbatim engine text: what a report pastes, and the
	// reason it travels at all is that no screen can reconstruct it locally.
	if !strings.Contains(failure.Message, "store") {
		t.Errorf("message %q does not carry the stage either", failure.Message)
	}
}

func TestInitEngineReportsAnIdentityItCannotRead(t *testing.T) {
	// The user-facing half of ticket 05's custody work starts here: a key
	// that cannot be read has to be distinguishable from a store that cannot
	// be opened, because the two call for different actions (recover the key
	// versus free up the device), and the stage word is what distinguishes
	// them on the screen.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "identity.mnemonic"), []byte("this is not a mnemonic"), 0o600); err != nil {
		t.Fatalf("seed identity file: %v", err)
	}
	config, err := json.Marshal(map[string]string{"dataDir": dir})
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}

	initErr := InitEngine(string(config))
	if initErr == nil {
		t.Fatal("InitEngine accepted an identity it cannot parse")
	}
	if !strings.Contains(initErr.Error(), "identity") {
		t.Errorf("returned error %q does not name the failing stage", initErr)
	}
	if failure := decodeLastInitError(t); failure.Stage != "identity" {
		t.Errorf("stage = %q, want %q", failure.Stage, "identity")
	}
}

func TestInitEngineClearsThePreviousFailureOnSuccess(t *testing.T) {
	// The stale-report case: hy_init fails, the user fixes the disk and
	// retries, and the retry succeeds. A screen reading the LAST failure
	// would then tell them about a problem they no longer have, so
	// InitEngine clears the record before anything in it can fail.
	failed := filepath.Join(t.TempDir(), "missing", "hyfae_v3.db")
	if err := InitEngine(`{"dbDsn":` + jsonQuote(failed) + `}`); err == nil {
		t.Fatal("setup: expected the unopenable store to fail")
	}
	if decodeLastInitError(t).Stage == "" {
		t.Fatal("setup: expected a recorded failure before the good boot")
	}

	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()
	if got := LastInitErrorJSON(); got != "{}" {
		t.Errorf("LastInitErrorJSON() = %s after a successful boot, want {}", got)
	}

	// And the recovered boot ANSWERS, which is the difference between this
	// test and a call that merely returned nil. Looped rather than a single
	// wait: the standing pump may surface an unrelated event first, and a
	// fixed one-event wait would fail on ordering rather than on the thing
	// under test.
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
	for attempts := 0; attempts < 10; attempts++ {
		if evt := waitForEvent(t, ch, 5*time.Second); evt.RequestID == 7 {
			return
		}
	}
	t.Fatal("no answer to the identity query after a recovered boot")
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
