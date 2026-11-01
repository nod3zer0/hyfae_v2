//go:build js

// live-app-fixes ticket 09: the extension-identity settle protocol,
// executed under node (make wasmtest, ./cmd/hyfae_ffi enrolled
// there). The 2026-11-01 live failure — a signed-event unmarshal
// meeting a boolean — was a Promise resolver keeping only its first
// argument, so the [ok, value] pair HAS to cross as one array; these
// tests are the fence against a regression back to multi-argument
// Invoke.
//
// Only the Go half of the round trip runs here: hyfaeNip07Out and the
// window.nostr call are the worker's and main thread's share, and the
// stub answers through the REAL bridge's settleRequest exactly the way
// hyfae_worker.js's case "nip07res" does.
package main

import (
	"strings"
	"syscall/js"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

// stubRoundTrip installs a hyfaeNip07Out that settles each ask through
// the installed bridge and returns the params of the last ask seen, so
// the outgoing half is pinned as well.
func stubRoundTrip(t *testing.T, settle func(id js.Value, op, params string)) (lastParams func() string) {
	t.Helper()
	var captured string
	previous := js.Global().Get("hyfaeNip07Out")
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		captured = args[2].String()
		settle(args[0], args[1].String(), captured)
		return nil
	})
	js.Global().Set("hyfaeNip07Out", fn)
	t.Cleanup(func() {
		if previous.IsUndefined() {
			js.Global().Delete("hyfaeNip07Out")
		} else {
			js.Global().Set("hyfaeNip07Out", previous)
		}
		fn.Release()
	})
	return func() string { return captured }
}

// settleThroughBridge is the worker's own reply construction
// (hyfae_worker.js case "nip07res"), kept one call deep so a protocol
// change touching the arity breaks the round-trip test first.
func settleThroughBridge(id js.Value, ok bool, value string) {
	js.Global().Get("hyfaeNip07Bridge").Call("settleRequest", id, js.ValueOf(ok), js.ValueOf(value))
}

// TestExtensionSignerSettleRoundTrip proves the value crosses: the
// extension's signed event lands in the event — not the boolean ok,
// which is the regression shape ticket 09 diagnosed.
func TestExtensionSignerSettleRoundTrip(t *testing.T) {
	signedEvent := `{"id":"aa","pubkey":"from-extension","created_at":1,"kind":1,"tags":[],"content":"signed","sig":"bb"}`
	lastParams := stubRoundTrip(t, func(id js.Value, op, _ string) {
		if op != "signEvent" {
			t.Errorf("op = %q, want signEvent", op)
		}
		settleThroughBridge(id, true, signedEvent)
	})

	signer, err := newExtensionSigner("mypk")
	if err != nil {
		t.Fatalf("newExtensionSigner: %v", err)
	}
	evt := &nostr.Event{Content: "hello"}
	if err := signer.Sign(evt); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if evt.PubKey != "from-extension" {
		t.Fatalf("signed event pubkey = %q, want the extension's from-extension", evt.PubKey)
	}
	if op := lastParams(); !strings.Contains(op, "hello") || !strings.Contains(op, "event") {
		t.Fatalf("the ask did not carry the event: params = %q", op)
	}
}

// TestExtensionSignerRejectedAskNamesTheReason proves a failed settle
// fails the ask loudly with the extension's own message — the missing
// window.nostr branch must read like this at the caller, never hang.
func TestExtensionSignerRejectedAskNamesTheReason(t *testing.T) {
	stubRoundTrip(t, func(id js.Value, _, _ string) {
		settleThroughBridge(id, false, "window.nostr is gone")
	})

	signer, err := newExtensionSigner("mypk")
	if err != nil {
		t.Fatalf("newExtensionSigner: %v", err)
	}
	err = signer.Sign(&nostr.Event{})
	if err == nil {
		t.Fatal("silently succeeded a rejected signEvent")
	}
	if !strings.Contains(err.Error(), "signEvent: window.nostr is gone") {
		t.Fatalf("error = %q, want it to carry the extension's reason", err)
	}
}

// TestExtensionSignerMalformedAskNamesThePayload pins the diagnostic
// ticket 09 asked for: a settled value that is not an event at all
// reports what actually crossed, so the next "invalid character"
// report carries its own explanation.
func TestExtensionSignerMalformedAskNamesThePayload(t *testing.T) {
	stubRoundTrip(t, func(id js.Value, _, _ string) {
		settleThroughBridge(id, true, "<h1>Gateway Timeout</h1>")
	})

	signer, err := newExtensionSigner("mypk")
	if err != nil {
		t.Fatalf("newExtensionSigner: %v", err)
	}
	err = signer.Sign(&nostr.Event{})
	if err == nil {
		t.Fatal("silently succeeded a malformed signEvent reply")
	}
	if !strings.Contains(err.Error(), "unmarshal signed event") ||
		!strings.Contains(err.Error(), "<h1>Gateway Timeout</h1>") {
		t.Fatalf("error = %q, want the unmarshal failure naming its payload prefix", err)
	}
}

// TestExtensionSignerMalformedSettleIsLoud proves a settle whose arity
// broke (the worker's half of the pair contract) fails its ask instead
// of hanging the parked goroutine.
func TestExtensionSignerMalformedSettleIsLoud(t *testing.T) {
	stubRoundTrip(t, func(id js.Value, _, _ string) {
		// The old shape's way of breaking: args past the id missing.
		js.Global().Get("hyfaeNip07Bridge").Call("settleRequest", id)
	})

	signer, err := newExtensionSigner("mypk")
	if err != nil {
		t.Fatalf("newExtensionSigner: %v", err)
	}
	if _, err = signer.Encrypt("peerpk", "secret"); err == nil {
		t.Fatal("silently succeeded a malformed settle")
	}
	if !strings.Contains(err.Error(), "settle reply carried 1 arg(s)") {
		t.Fatalf("error = %q, want the arity named", err)
	}
}

// TestEncryptRoundTripDropsNothing proves the pair rule beyond
// signEvent: nip44Encrypt's string answer arrives whole.
func TestEncryptRoundTripDropsNothing(t *testing.T) {
	stubRoundTrip(t, func(id js.Value, _, _ string) {
		settleThroughBridge(id, true, "ciphertext-as-returned")
	})

	signer, err := newExtensionSigner("mypk")
	if err != nil {
		t.Fatalf("newExtensionSigner: %v", err)
	}
	got, err := signer.Encrypt("peerpk", "secret")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if got != "ciphertext-as-returned" {
		t.Fatalf("Encrypt returned %q, want the settled value verbatim", got)
	}
}
