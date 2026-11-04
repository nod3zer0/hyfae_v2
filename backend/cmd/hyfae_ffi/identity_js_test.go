//go:build js

// The js half of user-testing ticket 05's guarantee: config-supplied key
// material is never silently adopted, and a create's sealed key actually
// reaches the next boot — proven here because identity_js.go had zero test
// coverage before this file, unlike identity_other.go's 23 adversarial
// cases. The native tier proves "config.SealedKey is ignored" by pointing
// at an empty disk; this tier has no disk; the equivalent js-only guarantee
// is the legacy-label refusal accountFor's own doc comment describes —
// a stale bridge sending config.mnemonic must be refused by name, not
// adopted — which is what TestAccountFor_RefusesLegacyMnemonicInTheConfig
// below proves. TestAccountFor_PersistsTheSameIdentityAcrossBoots proves
// the other half: sealedKeyGlobal, Persist's only output, actually carries
// a reloadable identity across what a worker host's reload looks like.
//
// account_test.go (no build tag) already covers resolveAccount's own
// policy — including TargetPubkey/chooseSlot — against a fake store, so
// that policy is not re-proven here; this file is specifically the
// js-only seam identity_other_test.go has no equivalent for.
package main

import (
	"encoding/json"
	"syscall/js"
	"testing"
)

// withSealedKeyGlobal clears sealedKeyGlobal before the test and restores
// whatever was there afterward, so Persist's write in one test cannot leak
// into the next — all js tests share one Node process and therefore one
// JS global scope.
func withSealedKeyGlobal(t *testing.T) {
	t.Helper()
	previous := js.Global().Get(sealedKeyGlobal)
	js.Global().Delete(sealedKeyGlobal)
	t.Cleanup(func() {
		if previous.IsUndefined() {
			js.Global().Delete(sealedKeyGlobal)
		} else {
			js.Global().Set(sealedKeyGlobal, previous)
		}
	})
}

// readSealedKeyGlobal parses what Persist published, the same shape a
// worker host reads before writing it to IndexedDB.
func readSealedKeyGlobal(t *testing.T) (pubkey8, pubkey, mode, sealed string) {
	t.Helper()
	v := js.Global().Get(sealedKeyGlobal)
	if v.IsUndefined() {
		t.Fatal("sealedKeyGlobal was never published — Persist did not run")
	}
	var rec struct {
		Pubkey8   string `json:"pubkey8"`
		Pubkey    string `json:"pubkey"`
		Mode      string `json:"mode"`
		SealedKey string `json:"sealedKey"`
	}
	if err := json.Unmarshal([]byte(v.String()), &rec); err != nil {
		t.Fatalf("sealedKeyGlobal is not the record Persist writes: %v", err)
	}
	return rec.Pubkey8, rec.Pubkey, rec.Mode, rec.SealedKey
}

// TestAccountFor_RefusesLegacyMnemonicInTheConfig is this tier's half of
// TestAccountFor_IgnoresKeyMaterialInTheConfigOnNative: the native test
// proves config.SealedKey offered against an empty disk is refused as
// ReasonNoAccount, because the config is not this tier's storage. The js
// tier's config IS its storage (the host is the filesystem it doesn't
// have) — so the property worth proving here is the one accountFor's own
// doc comment names: a stale hyfae_bridge.js still sending config.mnemonic
// must be refused by the legacy label, never silently adopted, on both the
// create and the unlock path.
func TestAccountFor_RefusesLegacyMnemonicInTheConfig(t *testing.T) {
	withSealedKeyGlobal(t)

	// Unlock path: no slots, no preloaded key, just a legacy mnemonic in
	// the config — exactly what a stale bridge that never learned ticket
	// 03's slot protocol would still send. Must refuse by name, not read
	// as "no account" and not adopt the phrase.
	_, err := accountFor(engineConfigSpec{Password: testPassphrase, Mnemonic: fixtureMnemonic})
	if reason := AccountReason(err); reason != ReasonLegacyPlaintext {
		t.Fatalf("reason = %q, want %q (a legacy config mnemonic must be refused by name)", reason, ReasonLegacyPlaintext)
	}

	// Create path: the same config field present must not become the new
	// account's key. adopt() never reads config.Mnemonic (it is wired only
	// to the legacy label), so a fresh identity is what create must mean
	// regardless of what else arrived in the same request.
	answer, err := accountFor(engineConfigSpec{CreateAccount: true, Password: testPassphrase, Mnemonic: fixtureMnemonic})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if answer.Identity.Signer.Pubkey() == fixturePubkey {
		t.Fatal("a js create adopted the config's mnemonic — the second source of truth this file exists to prevent")
	}
}

// TestAccountFor_PersistsTheSameIdentityAcrossBoots is the js twin of the
// native test of the same name, played through the mechanism this tier
// actually has: Persist publishes sealedKeyGlobal instead of writing a
// file, and a worker host reads it, stores it, and hands it back as
// config.Slots + config.SealedKey on the next boot. Nothing exercised
// sealedKeyGlobal's round trip before this test.
func TestAccountFor_PersistsTheSameIdentityAcrossBoots(t *testing.T) {
	withSealedKeyGlobal(t)

	first, err := accountFor(engineConfigSpec{CreateAccount: true, Password: testPassphrase})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	pubkey8, pubkey, mode, sealed := readSealedKeyGlobal(t)
	if pubkey != first.Identity.Signer.Pubkey() {
		t.Fatalf("sealedKeyGlobal names pubkey %s, the create answered %s", pubkey, first.Identity.Signer.Pubkey())
	}

	// The host's reload: the same slot list and blob it would have read
	// back out of IndexedDB, offered as the next boot's config — no
	// CreateAccount, which is what a launch looks like.
	second, err := accountFor(engineConfigSpec{
		Password:  testPassphrase,
		Slots:     []Slot{{Pubkey8: pubkey8, Pubkey: pubkey, Mode: mode}},
		SealedKey: sealed,
	})
	if err != nil {
		t.Fatalf("unlock (simulated reboot): %v", err)
	}
	if second.Identity.Signer.Pubkey() != first.Identity.Signer.Pubkey() {
		t.Fatalf("pubkeys differ across boots (%s vs %s), want the sealed key reloaded rather than a fresh identity generated each launch",
			first.Identity.Signer.Pubkey(), second.Identity.Signer.Pubkey())
	}

	// A second device — read as a host with no slots and no preloaded
	// key, the only isolation this tier can express — gets its own key.
	other, err := accountFor(engineConfigSpec{CreateAccount: true, Password: testPassphrase})
	if err != nil {
		t.Fatalf("create (other device): %v", err)
	}
	if other.Identity.Signer.Pubkey() == first.Identity.Signer.Pubkey() {
		t.Fatal("two separate, empty devices produced the same identity — mnemonics are not random, or a fixture leaked")
	}
}

// TestAccountFor_ExtensionModeNeedsNoSealedKey pins the one accountFor
// branch identity_other.go has no equivalent for at all: an extension
// signer never touches browserKeyStore, so a request naming extension mode
// must succeed with no slots and no preloaded key offered.
func TestAccountFor_ExtensionModeNeedsNoSealedKey(t *testing.T) {
	withSealedKeyGlobal(t)

	answer, err := accountFor(engineConfigSpec{IdentityMode: "extension", Pubkey: fixturePubkey})
	if err != nil {
		t.Fatalf("extension mode: %v", err)
	}
	if answer.Identity.Signer.Pubkey() != fixturePubkey {
		t.Fatalf("extension identity pubkey = %s, want the config's %s", answer.Identity.Signer.Pubkey(), fixturePubkey)
	}
	if answer.Mnemonic != "" {
		t.Fatal("an extension identity has no phrase to reveal; Mnemonic must stay empty")
	}
	if !js.Global().Get(sealedKeyGlobal).IsUndefined() {
		t.Fatal("extension mode seals nothing; sealedKeyGlobal must not be published")
	}
}
