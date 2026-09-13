package identity_test

import (
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

func TestGenerate_ProducesA24WordMnemonicAndAUsableSigner(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if got := len(strings.Split(id.Mnemonic, " ")); got != 24 {
		t.Fatalf("mnemonic word count = %d, want 24", got)
	}
	if id.Signer == nil {
		t.Fatal("Generate produced a nil signer")
	}
	if id.Signer.Pubkey() == "" {
		t.Fatal("signer has an empty pubkey")
	}
}

func TestGenerate_ProducesADifferentIdentityEachTime(t *testing.T) {
	a, err := identity.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	b, err := identity.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if a.Signer.Pubkey() == b.Signer.Pubkey() {
		t.Fatal("two calls to Generate produced the same pubkey")
	}
	if a.Mnemonic == b.Mnemonic {
		t.Fatal("two calls to Generate produced the same mnemonic")
	}
}

func TestRestoreMnemonic_ReproducesTheSamePubkeyAsGenerate(t *testing.T) {
	original, err := identity.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	restored, err := identity.RestoreMnemonic(original.Mnemonic)
	if err != nil {
		t.Fatalf("RestoreMnemonic: %v", err)
	}

	if restored.Signer.Pubkey() != original.Signer.Pubkey() {
		t.Fatalf("restored pubkey = %q, want %q (same mnemonic must derive the same identity)", restored.Signer.Pubkey(), original.Signer.Pubkey())
	}
}

func TestRestoreMnemonic_RejectsAnInvalidMnemonic(t *testing.T) {
	_, err := identity.RestoreMnemonic("not a valid mnemonic at all")
	if err == nil {
		t.Fatal("expected an error for an invalid mnemonic")
	}
}

func TestRestoreKey_FromHexProducesASignerWithTheMatchingPubkey(t *testing.T) {
	privHex := nostr.GeneratePrivateKey()
	wantPub, err := nostr.GetPublicKey(privHex)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}

	restored, err := identity.RestoreKey(privHex)
	if err != nil {
		t.Fatalf("RestoreKey: %v", err)
	}
	if restored.Signer.Pubkey() != wantPub {
		t.Fatalf("restored pubkey = %q, want %q", restored.Signer.Pubkey(), wantPub)
	}
	if restored.Mnemonic != "" {
		t.Fatalf("RestoreKey from a raw key should not fabricate a mnemonic, got %q", restored.Mnemonic)
	}
}

func TestRestoreKey_FromNsecProducesTheSameSignerAsFromHex(t *testing.T) {
	privHex := nostr.GeneratePrivateKey()
	wantPub, err := nostr.GetPublicKey(privHex)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	nsec, err := nip19.EncodePrivateKey(privHex)
	if err != nil {
		t.Fatalf("EncodePrivateKey: %v", err)
	}

	restored, err := identity.RestoreKey(nsec)
	if err != nil {
		t.Fatalf("RestoreKey(nsec): %v", err)
	}
	if restored.Signer.Pubkey() != wantPub {
		t.Fatalf("restored pubkey = %q, want %q", restored.Signer.Pubkey(), wantPub)
	}
}

func TestRestoreKey_RejectsGarbage(t *testing.T) {
	_, err := identity.RestoreKey("not-a-valid-key")
	if err == nil {
		t.Fatal("expected an error for an invalid key")
	}
}
