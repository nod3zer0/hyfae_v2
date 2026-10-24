package identity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/account"
	v3identity "nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	identitymod "nod3zer0/hyfae-v2/backend/pkg/v3/modules/identity"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/identity"
)

// invoke calls one operation the way the transport does — by name, with a JSON
// payload — so the tests below exercise the same unmarshalling path a request from
// Dart takes, not a Go shortcut around it.
func invoke(t *testing.T, mod module.Module, name, payload string) (json.RawMessage, error) {
	t.Helper()

	for _, op := range mod.(module.Handler).Operations() {
		if op.Name == name {
			if op.Invoke == nil {
				t.Fatalf("operation %q has no Invoke", name)
			}
			return op.Invoke(context.Background(), json.RawMessage(payload))
		}
	}
	t.Fatalf("operation %q not found", name)
	return nil, nil
}

// newModule wires the module the way a host does, and returns the log capture it
// writes to. A nil custody means the registry's own instance — which is what
// hyfsim's personas and any host that knows nothing about custody get — and a
// non-nil one is the composition root's pre-made-instance wiring, the shape
// cmd/hyfae_ffi/engine.go uses. The two are the same call with one difference that
// several operations answer differently, which is why they share a helper: a test
// of state or reveal that got the wiring wrong would be testing the wrong module.
func newModule(t *testing.T, custody identitymod.Custody) (module.Module, *v3identity.Identity, *logCapture) {
	t.Helper()

	id, err := v3identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	var mod module.Module
	if custody == nil {
		info, ok := module.Registered()["identity"]
		if !ok {
			t.Fatal(`"identity" module was not registered`)
		}
		mod = info.New()
	} else {
		premade := &identitymod.Identity{}
		premade.AttachCustody(custody)
		mod = premade
	}

	logs := &logCapture{}
	if err := mod.(module.Provisioner).Provision(module.Context{Identity: id.Signer, Log: slog.New(logs)}); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	return mod, id, logs
}

func TestIdentityModule_WhoamiReturnsPubkeyAndNpub(t *testing.T) {
	mod, id, _ := newModule(t, nil)

	out, err := invoke(t, mod, "whoami", `{}`)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}

	var resp struct {
		Pubkey string `json:"pubkey"`
		Npub   string `json:"npub"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if resp.Pubkey != id.Signer.Pubkey() {
		t.Fatalf("pubkey = %q, want %q", resp.Pubkey, id.Signer.Pubkey())
	}
	wantNpub, err := nip19.EncodePublicKey(id.Signer.Pubkey())
	if err != nil {
		t.Fatalf("EncodePublicKey: %v", err)
	}
	if resp.Npub != wantNpub {
		t.Fatalf("npub = %q, want %q", resp.Npub, wantNpub)
	}
}

func TestIdentityModule_ValidateRejectsNoIdentity(t *testing.T) {
	info, ok := module.Registered()["identity"]
	if !ok {
		t.Fatal(`"identity" module was not registered`)
	}

	mod := info.New()
	if err := mod.(module.Provisioner).Provision(module.Context{}); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if err := mod.(module.Validator).Validate(); err == nil {
		t.Fatal("Validate did not reject a nil identity")
	}
}

func TestIdentityModule_ReprovisionWithNilIdentityClearsThePrevious(t *testing.T) {
	info, ok := module.Registered()["identity"]
	if !ok {
		t.Fatal(`"identity" module was not registered`)
	}

	id, err := v3identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	mod := info.New()
	provisioner := mod.(module.Provisioner)
	if err := provisioner.Provision(module.Context{Identity: id.Signer}); err != nil {
		t.Fatalf("Provision: %v", err)
	}

	// A signer removed/swapped (e.g. Engine.Restart re-provisioning every
	// module) must not leave the previous identity's pubkey/npub behind —
	// Validate should reject this exactly as it would a module that was
	// never provisioned at all.
	if err := provisioner.Provision(module.Context{}); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if err := mod.(module.Validator).Validate(); err == nil {
		t.Fatal("Validate did not reject a re-provision with a nil identity — stale pubkey/npub from the first Provision leaked through")
	}
}

// ---------------------------------------------------------------------------
// The custody-backed operations (user-testing ticket 05).
//
// Everything above answers for a public identity, which the module can do from
// module.Context alone. What follows is the half that needs the composition root's
// handle: what kind of key the account rests on, the phrase behind it, and
// re-sealing that phrase under a new passphrase. Those three are the module's whole
// contact with secret material, so they are tested against a stub whose every
// answer is declared in the test — including the answers the real handle gives on
// only some tiers (an extension identity, a legacy key still on disk).

// revealPhrase is the standard all-abandon BIP-39 vector, so a revealed phrase in
// these tests has the shape a real one has — twelve words, space separated — while
// being nobody's key.
const revealPhrase = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

// custodyStub is the composition root's side of the key, faked: it answers from
// fields rather than from an opened account, so the module's behaviour can be
// pinned without a key, a filesystem or an Argon2 derivation behind it. What the
// real handle does with the same inputs is pinned in cmd/hyfae_ffi
// (identity_other_test.go), and the two meet at the Custody interface.
type custodyStub struct {
	phrase string
	ok     bool
	legacy string

	// change is what a passphrase change answers. nil means "this test did not
	// decide", and ChangePassphrase then fails loudly rather than inventing a
	// success the real handle would not have produced.
	change func(current, next string) (string, error)

	calls                 int
	lastCurrent, lastNext string
}

func (s *custodyStub) Phrase() (string, bool) { return s.phrase, s.ok }

func (s *custodyStub) LegacyPlaintext() string { return s.legacy }

func (s *custodyStub) ChangePassphrase(current, next string) (string, error) {
	s.calls++
	s.lastCurrent, s.lastNext = current, next
	if s.change == nil {
		return "", fmt.Errorf("custodyStub: no change behaviour configured for this test")
	}
	return s.change(current, next)
}

// logCapture keeps every record the module logs. Two of the properties below are
// about what an operation *said* rather than what it returned — reveal has to be
// visible in diagnostics as an act, and neither an export nor a refusal may quote
// the thing it exported — and neither is checkable through a return value.
type logCapture struct {
	mu    sync.Mutex
	lines []string
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }

func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	var line strings.Builder
	fmt.Fprintf(&line, "%s %s", r.Level, r.Message)
	r.Attrs(func(a slog.Attr) bool {
		// Resolve, not the Value itself: some kinds' own String() is a debug
		// placeholder, and a capture printing that would fail the assertions
		// this handler exists to make.
		fmt.Fprintf(&line, " %s=%v", a.Key, a.Value.Resolve())
		return true
	})

	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, line.String())
	return nil
}

func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *logCapture) WithGroup(string) slog.Handler      { return c }

// text renders the capture as one entry per record.
func (c *logCapture) text() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.lines...)
}

// all is the whole capture joined into one string, for the absence assertions: "the
// phrase never reaches the log" is a claim about every line, not about the one a
// test happened to look at.
func (c *logCapture) all() string { return strings.Join(c.text(), "\n") }

func TestIdentityModule_StateReportsUnavailableCustodyForARegistryInstance(t *testing.T) {
	mod, id, logs := newModule(t, nil)

	out, err := invoke(t, mod, "state", `{}`)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	var state struct {
		Pubkey          string `json:"pubkey"`
		Npub            string `json:"npub"`
		Custody         string `json:"custody"`
		Revealable      bool   `json:"revealable"`
		LegacyPlaintext string `json:"legacyPlaintext"`
	}
	if err := json.Unmarshal(out, &state); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	// The identity half still answers, because it comes from the signer and
	// nothing else; only the custody half is honestly unknown.
	if state.Pubkey != id.Signer.Pubkey() || state.Npub == "" {
		t.Fatalf("state lost the public identity: %+v", state)
	}
	if state.Custody != "unavailable" {
		t.Fatalf("custody = %q, want %q: a host that attached nothing knows nothing about sealing", state.Custody, "unavailable")
	}
	if state.Revealable {
		t.Fatal("a registry instance claims its phrase could be revealed, and then reveal refuses — the settings row and the op would disagree")
	}
	if state.LegacyPlaintext != "" {
		t.Fatalf("legacyPlaintext = %q with no custody to have seen one", state.LegacyPlaintext)
	}
	if logs.all() != "" {
		t.Errorf("a state query logged %q: it reveals nothing, so it leaves no trace", logs.all())
	}
}

func TestIdentityModule_StateReportsALocalKeyAndTheLegacyFileBesideIt(t *testing.T) {
	stub := &custodyStub{phrase: revealPhrase, ok: true, legacy: "/home/user/.local/share/hyfae/identity.mnemonic"}
	mod, id, _ := newModule(t, stub)

	out, err := invoke(t, mod, "state", `{}`)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	var state struct {
		Pubkey          string `json:"pubkey"`
		Custody         string `json:"custody"`
		Revealable      bool   `json:"revealable"`
		LegacyPlaintext string `json:"legacyPlaintext"`
	}
	if err := json.Unmarshal(out, &state); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if state.Custody != "local" || !state.Revealable {
		t.Fatalf("state = %+v, want a local key whose phrase can be shown", state)
	}
	// The path is forwarded verbatim: the screen that tells the user an unsealed
	// key is still on this device has to name the one place they can act on, and
	// this module has no business inventing or rewriting it.
	if state.LegacyPlaintext != stub.legacy {
		t.Fatalf("legacyPlaintext = %q, want %q", state.LegacyPlaintext, stub.legacy)
	}
	if state.Pubkey != id.Signer.Pubkey() {
		t.Fatalf("pubkey = %q, want %q", state.Pubkey, id.Signer.Pubkey())
	}
}

// TestIdentityModule_StateReportsAnExtensionIdentityAsNotRevealable is the
// browser-extension case (ADR 0027): the node has an identity, window.nostr holds
// the key, and there is no phrase anywhere on this device to show. Reporting that
// as revealable would put a recovery-phrase row on screen that can only ever fail.
func TestIdentityModule_StateReportsAnExtensionIdentityAsNotRevealable(t *testing.T) {
	mod, _, _ := newModule(t, &custodyStub{})

	out, err := invoke(t, mod, "state", `{}`)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	var state struct {
		Custody    string `json:"custody"`
		Revealable bool   `json:"revealable"`
	}
	if err := json.Unmarshal(out, &state); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if state.Custody != "extension" {
		t.Fatalf("custody = %q, want %q", state.Custody, "extension")
	}
	if state.Revealable {
		t.Fatal("an identity signed by a browser extension claims to have a phrase to reveal")
	}
}

// TestIdentityModule_RevealReturnsThePhraseAndLogsItAsAnAct is the ticket's demand
// in both of its halves: the phrase comes back to the one caller that asked, and
// the export leaves a trace.
//
// The trace is what makes this safer than the op looks. A reveal is indistinguishable
// from a stolen-and-unlocked session by anything the app can see, so the honest
// mitigation is that the act is recorded — with the identity it happened to, and the
// length of what was shown, enough to spot a truncated phrase in a bug report — and
// never with the words themselves, which would turn a diagnostic log into a copy of
// every account ever revealed on this device.
func TestIdentityModule_RevealReturnsThePhraseAndLogsItAsAnAct(t *testing.T) {
	mod, id, logs := newModule(t, &custodyStub{phrase: revealPhrase, ok: true})

	out, err := invoke(t, mod, "reveal", `{}`)
	if err != nil {
		t.Fatalf("reveal: %v", err)
	}
	var resp struct {
		Mnemonic string `json:"mnemonic"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if resp.Mnemonic != revealPhrase {
		t.Fatal("reveal did not return the account's phrase")
	}

	lines := logs.text()
	if len(lines) != 1 {
		t.Fatalf("reveal produced %d log records (%q), want exactly one", len(lines), lines)
	}
	line := lines[0]
	for _, want := range []string{"INFO", "recovery phrase revealed", id.Signer.Pubkey(), "words=12"} {
		if !strings.Contains(line, want) {
			t.Errorf("the reveal record is missing %q: %s", want, line)
		}
	}
	if strings.Contains(line, revealPhrase) || strings.Contains(line, "abandon abandon") {
		t.Fatalf("the log line carried the phrase: %s", line)
	}
}

func TestIdentityModule_RevealRefusesWhereThereIsNothingToReveal(t *testing.T) {
	t.Run("no custody handle", func(t *testing.T) {
		mod, _, logs := newModule(t, nil)

		if out, err := invoke(t, mod, "reveal", `{}`); err == nil {
			t.Fatalf("reveal answered %s with no custody handle at all", out)
		}
		// A refusal must not look like an export in the diagnostics, or the log
		// line that makes reveal auditable stops meaning anything.
		if strings.Contains(logs.all(), "recovery phrase revealed") {
			t.Errorf("a refused reveal logged an export: %q", logs.all())
		}
	})

	t.Run("extension identity", func(t *testing.T) {
		mod, _, logs := newModule(t, &custodyStub{})

		out, err := invoke(t, mod, "reveal", `{}`)
		if err == nil {
			t.Fatalf("reveal answered %s for an identity with no phrase", out)
		}
		// The message says why, because this is the text a user sees when a stale
		// settings screen asked anyway.
		if !strings.Contains(err.Error(), "extension") {
			t.Errorf("the refusal does not name the extension: %v", err)
		}
		if strings.Contains(logs.all(), "recovery phrase revealed") {
			t.Errorf("a refused reveal logged an export: %q", logs.all())
		}
	})
}

// TestIdentityModule_ChangePasswordReportsARefusalInThePayload is why the response
// carries a reason at all: the ABI turns a module error into one prose string, so a
// reason that travels only as an error cannot be localised or routed to a field. A
// wrong current passphrase is a successful call with a negative answer.
func TestIdentityModule_ChangePasswordReportsARefusalInThePayload(t *testing.T) {
	stub := &custodyStub{phrase: revealPhrase, ok: true, change: func(_, _ string) (string, error) {
		return "", account.Fail(account.ReasonWrongPassphrase, "hyfae: wrong passphrase")
	}}
	mod, _, logs := newModule(t, stub)

	out, err := invoke(t, mod, "changePassword", `{"current":"mistyped","next":"a new passphrase that is long"}`)
	if err != nil {
		t.Fatalf("a refused change must answer, not error: %v", err)
	}
	var resp struct {
		Changed   bool   `json:"changed"`
		Reason    string `json:"reason"`
		SealedKey string `json:"sealedKey"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if resp.Changed || resp.Reason != "wrong-passphrase" {
		t.Fatalf("response = %+v, want changed=false with the boot vocabulary's reason", resp)
	}
	if resp.SealedKey != "" {
		t.Fatalf("a refused change handed back a new envelope: %q", resp.SealedKey)
	}
	// The words the user typed reach the handle unchanged and in the right slots:
	// swapping current and next would verify a passphrase against the wrong half
	// and read to the user as "wrong passphrase" forever.
	if stub.lastCurrent != "mistyped" || stub.lastNext != "a new passphrase that is long" {
		t.Fatalf("handle saw current=%q next=%q", stub.lastCurrent, stub.lastNext)
	}
	if !strings.Contains(logs.all(), "wrong-passphrase") {
		t.Errorf("a refused change left no trace: %q", logs.all())
	}
	if strings.Contains(logs.all(), "mistyped") || strings.Contains(logs.all(), "a new passphrase") {
		t.Fatalf("the log carried a passphrase: %q", logs.all())
	}
}

// TestIdentityModule_ChangePasswordPropagatesAnythingTheFormCannotFix is the other
// half of the reason split: a storage failure is not a red passphrase field, and
// turning one into a payload refusal would tell the user to retry something that
// fails identically forever.
func TestIdentityModule_ChangePasswordPropagatesAnythingTheFormCannotFix(t *testing.T) {
	stub := &custodyStub{phrase: revealPhrase, ok: true, change: func(_, _ string) (string, error) {
		return "", fmt.Errorf("read %s: input/output error", "/var/lib/hyfae/identity.sealed.json")
	}}
	mod, _, _ := newModule(t, stub)

	if out, err := invoke(t, mod, "changePassword", `{"current":"x","next":"y"}`); err == nil {
		t.Fatalf("a storage failure answered as a refusal instead of an error: %s", out)
	}
	if stub.calls != 1 {
		t.Fatalf("the handle was consulted %d times, want once", stub.calls)
	}
}

func TestIdentityModule_ChangePasswordSuccessCarriesTheHostsEnvelope(t *testing.T) {
	const hostBlob = `{"v":1,"kdf":"argon2id","nonce":"…","ciphertext":"…"}`
	stub := &custodyStub{phrase: revealPhrase, ok: true, change: func(_, _ string) (string, error) {
		return hostBlob, nil
	}}
	mod, id, logs := newModule(t, stub)

	out, err := invoke(t, mod, "changePassword", `{"current":"the old words","next":"the new words"}`)
	if err != nil {
		t.Fatalf("changePassword: %v", err)
	}
	var resp struct {
		Changed   bool   `json:"changed"`
		Reason    string `json:"reason"`
		SealedKey string `json:"sealedKey"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !resp.Changed {
		t.Fatalf("response = %+v, want changed", resp)
	}
	// The envelope the host has to persist is the response's job on the tier that
	// cannot write its own storage; on the other it is empty, which is the same
	// answer, not a different one.
	if resp.SealedKey != hostBlob {
		t.Fatalf("sealedKey = %q, want the envelope the handle returned", resp.SealedKey)
	}
	var fields map[string]any
	if err := json.Unmarshal(out, &fields); err != nil {
		t.Fatalf("Unmarshal as fields: %v", err)
	}
	if _, present := fields["reason"]; present {
		t.Errorf("the success path carries a reason field (%v): the vocabulary names refusals, and a UI must not have to remember to ignore it", fields["reason"])
	}

	line := logs.all()
	if !strings.Contains(line, "passphrase changed") || !strings.Contains(line, id.Signer.Pubkey()) {
		t.Errorf("a completed change is not observable as an act: %q", line)
	}
	if strings.Contains(line, "the old words") || strings.Contains(line, "the new words") {
		t.Fatalf("the log carried a passphrase: %q", line)
	}
}
