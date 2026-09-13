package identity_test

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

func TestNewLocalSigner_DerivesPubkey(t *testing.T) {
	privKey := nostr.GeneratePrivateKey()
	wantPub, err := nostr.GetPublicKey(privKey)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}

	signer, err := identity.NewLocalSigner(privKey)
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}
	if signer.Pubkey() != wantPub {
		t.Fatalf("Pubkey() = %q, want %q", signer.Pubkey(), wantPub)
	}
}

func TestNewLocalSigner_InvalidKey(t *testing.T) {
	_, err := identity.NewLocalSigner("not-a-valid-hex-key")
	if err == nil {
		t.Fatal("expected an error for an invalid key")
	}
}

func TestLocalSigner_SignProducesAVerifiableEvent(t *testing.T) {
	privKey := nostr.GeneratePrivateKey()
	signer, err := identity.NewLocalSigner(privKey)
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	evt := &nostr.Event{
		Kind:      1,
		PubKey:    signer.Pubkey(),
		CreatedAt: nostr.Now(),
		Content:   "hello",
	}
	if err := signer.Sign(evt); err != nil {
		t.Fatalf("Sign: %v", err)
	}

	ok, err := evt.CheckSignature()
	if err != nil {
		t.Fatalf("CheckSignature: %v", err)
	}
	if !ok {
		t.Fatal("signature did not verify against the signer's own pubkey")
	}
}

func TestLocalSigner_ConversationKeyIsSymmetric(t *testing.T) {
	privA := nostr.GeneratePrivateKey()
	pubA, err := nostr.GetPublicKey(privA)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	signerA, err := identity.NewLocalSigner(privA)
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	privB := nostr.GeneratePrivateKey()
	pubB, err := nostr.GetPublicKey(privB)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	signerB, err := identity.NewLocalSigner(privB)
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	keyAB, err := signerA.ConversationKey(pubB)
	if err != nil {
		t.Fatalf("ConversationKey: %v", err)
	}
	keyBA, err := signerB.ConversationKey(pubA)
	if err != nil {
		t.Fatalf("ConversationKey: %v", err)
	}
	if keyAB != keyBA {
		t.Fatal("conversation key is not symmetric between the two parties")
	}
}

// Signer is a port: a second implementation must be substitutable
// anywhere a module asks to sign something.
type fakeSigner struct{ pub string }

func (f fakeSigner) Pubkey() string                           { return f.pub }
func (f fakeSigner) Sign(*nostr.Event) error                  { return nil }
func (f fakeSigner) ConversationKey(string) ([32]byte, error) { return [32]byte{}, nil }

func TestSigner_IsSatisfiedByMoreThanLocalSigner(t *testing.T) {
	var _ identity.Signer = fakeSigner{}
	var _ identity.Signer = (*identity.LocalSigner)(nil)
}
