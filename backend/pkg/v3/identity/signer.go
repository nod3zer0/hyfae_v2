// Package identity provides the signing port and its local implementation.
package identity

import (
	"fmt"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
)

// Signer signs Nostr events on behalf of one identity, and derives a
// shared conversation key with another party for encrypted delivery.
// LocalSigner is the only implementation for now; the port is shaped so a
// future RemoteSigner (delegating to another device, NIP-46-style) can be
// substituted without changing how a module asks to sign something —
// see ADR 0004.
type Signer interface {
	Pubkey() string
	Sign(evt *nostr.Event) error
	ConversationKey(otherPub string) ([32]byte, error)
}

// LocalSigner holds a Nostr private key directly.
type LocalSigner struct {
	privKey string
	pubKey  string
}

var _ Signer = (*LocalSigner)(nil)

// NewLocalSigner wraps a hex-encoded private key, deriving its public key
// once at construction instead of leaving every caller to re-derive it
// (and pass the raw key material around) independently.
func NewLocalSigner(privKeyHex string) (*LocalSigner, error) {
	pub, err := nostr.GetPublicKey(privKeyHex)
	if err != nil {
		return nil, fmt.Errorf("identity: derive pubkey: %w", err)
	}
	return &LocalSigner{privKey: privKeyHex, pubKey: pub}, nil
}

func (s *LocalSigner) Pubkey() string { return s.pubKey }

func (s *LocalSigner) Sign(evt *nostr.Event) error { return evt.Sign(s.privKey) }

func (s *LocalSigner) ConversationKey(otherPub string) ([32]byte, error) {
	return nip44.GenerateConversationKey(otherPub, s.privKey)
}
