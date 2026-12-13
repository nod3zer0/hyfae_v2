//go:build !js

package main

// hy_delete_account_json's contract: delete exactly the requested slot's
// storage, refuse while that account is open, and never touch a slot whose
// full pubkey does not match the request - the eight-hex directory name is
// a prefix of the pubkey, not the pubkey, so a prefix collision must end in
// a refusal rather than another account's erasure.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// deleteAccount runs the deletion over a data dir and returns the parsed
// response, the way every other JSON answer in this package is tested.
func deleteAccount(t *testing.T, dataDir, pubkey string) deleteAccountResponse {
	t.Helper()
	raw, err := json.Marshal(deleteAccountRequest{DataDir: dataDir, Pubkey: pubkey})
	if err != nil {
		t.Fatal(err)
	}
	var resp deleteAccountResponse
	if err := json.Unmarshal([]byte(deleteAccountJSON(string(raw))), &resp); err != nil {
		t.Fatalf("parse delete response: %v", err)
	}
	return resp
}

// seedSlot installs a slot the way a create does: a sealed envelope and its
// record in <dataDir>/<pubkey8>/, so the deletion has real storage to remove
// and a record whose full pubkey it can verify.
func seedSlot(t *testing.T, dataDir, pubkey string) {
	t.Helper()
	sealed, err := sealedkey.Seal(fixtureMnemonic, testPassphrase)
	if err != nil {
		t.Fatalf("seal fixture: %v", err)
	}
	slot := Slot{Pubkey8: slotKey(pubkey), Pubkey: pubkey, Mode: SlotModeLocal}
	if err := newFileKeyStore(dataDir).Persist(slot, sealed); err != nil {
		t.Fatalf("seed slot: %v", err)
	}
}

// slotFingerprint is what a surviving slot must keep: its directory with the
// envelope inside it, byte-for-byte.
func slotFingerprint(t *testing.T, dataDir, pubkey string) string {
	t.Helper()
	raw, err := os.ReadFile(newFileKeyStore(dataDir).(*fileKeyStore).envelopePath(slotKey(pubkey)))
	if err != nil {
		t.Fatalf("read surviving envelope: %v", err)
	}
	return string(raw)
}

// TestDeleteAccount_RemovesOnlyTheRequestedSlot is the happy path: the
// requested slot's directory vanishes (envelope, record and database with
// it), while another slot and the root legacy plaintext are untouched.
func TestDeleteAccount_RemovesOnlyTheRequestedSlot(t *testing.T) {
	dir := t.TempDir()

	// A second fixture identity for the slot that must survive: a distinct
	// raw key restored the same way an import adopts one.
	other, err := identity.RestoreKey("0000000000000000000000000000000000000000000000000000000000000001")
	if err != nil {
		t.Fatalf("restore other identity: %v", err)
	}
	otherPubkey := other.Signer.Pubkey()

	seedSlot(t, dir, fixturePubkey)
	seedSlot(t, dir, otherPubkey)
	legacyPath := filepath.Join(dir, legacyMnemonicFileName)
	if err := os.WriteFile(legacyPath, []byte("the pre-slot key"), 0o600); err != nil {
		t.Fatalf("write legacy plaintext: %v", err)
	}
	dbPath := filepath.Join(dir, slotKey(fixturePubkey), "hyfae_v3.db")
	if err := os.WriteFile(dbPath, []byte("db"), 0o600); err != nil {
		t.Fatalf("write slot database: %v", err)
	}

	survivorBefore := slotFingerprint(t, dir, otherPubkey)
	legacyBefore, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("read legacy plaintext: %v", err)
	}

	resp := deleteAccount(t, dir, fixturePubkey)
	if !resp.Ok || resp.Error != "" {
		t.Fatalf("delete failed: %+v", resp)
	}
	if _, err := os.Stat(filepath.Join(dir, slotKey(fixturePubkey))); !os.IsNotExist(err) {
		t.Fatalf("slot dir stat = %v, want gone", err)
	}

	survivorAfter := slotFingerprint(t, dir, otherPubkey)
	if survivorAfter != survivorBefore {
		t.Fatal("the other slot's envelope changed - deletion swept a slot it does not own")
	}
	legacyAfter, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("read legacy plaintext after delete: %v", err)
	}
	if string(legacyAfter) != string(legacyBefore) {
		t.Fatal("the legacy root plaintext changed - deletion swept a file no slot holds")
	}
}

// TestDeleteAccount_RefusesWhileTheAccountIsOpen keeps a deletion from
// pulling the storage out from under a booted engine: the same lifecycle
// state InitEngine and shutdownLocked serialize on gates the refusal.
func TestDeleteAccount_RefusesWhileTheAccountIsOpen(t *testing.T) {
	dir := t.TempDir()
	seedSlot(t, dir, fixturePubkey)

	openAccountForTest(t, dir, false, testPassphrase)

	resp := deleteAccount(t, dir, fixturePubkey)
	if resp.Ok || resp.Error == "" {
		t.Fatalf("delete of the open account answered %+v, want a refusal", resp)
	}
	if _, err := os.Stat(newFileKeyStore(dir).(*fileKeyStore).envelopePath(slotKey(fixturePubkey))); err != nil {
		t.Fatalf("refused delete must leave the envelope in place: %v", err)
	}

	// Logged out, the same request goes through: the refusal is about the
	// open account, not about the slot.
	forgetAccount()
	resp = deleteAccount(t, dir, fixturePubkey)
	if !resp.Ok || resp.Error != "" {
		t.Fatalf("delete after logout failed: %+v", resp)
	}
}

// TestDeleteAccount_RefusesPrefixCollisionWithDifferentFullPubkey is the
// safety the whole design turns on: a full pubkey sharing the target's
// eight-hex prefix must never delete the slot that lives there.
func TestDeleteAccount_RefusesPrefixCollisionWithDifferentFullPubkey(t *testing.T) {
	dir := t.TempDir()
	seedSlot(t, dir, fixturePubkey)
	survivorBefore := slotFingerprint(t, dir, fixturePubkey)

	// Same 64-hex shape, same eight-hex prefix, different full key.
	collision := fixturePubkey[:56] + "00000000000000000000000000000000"[:8]
	if collision == fixturePubkey || slotKey(collision) != slotKey(fixturePubkey) {
		t.Fatalf("fixture collision %q is not a same-prefix different key", collision)
	}

	resp := deleteAccount(t, dir, collision)
	if resp.Ok || resp.Error == "" {
		t.Fatalf("prefix collision answered %+v, want a refusal", resp)
	}
	if got := slotFingerprint(t, dir, fixturePubkey); got != survivorBefore {
		t.Fatal("the collision refused, but the slot's envelope changed anyway")
	}
	if _, err := os.Stat(filepath.Join(dir, slotKey(fixturePubkey))); err != nil {
		t.Fatalf("refused delete must leave the slot directory in place: %v", err)
	}
}
