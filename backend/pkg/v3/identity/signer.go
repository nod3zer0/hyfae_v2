// Package identity provides the signing port and its local implementation.
package identity

import (
	"fmt"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
)

// Signer signs Nostr events on behalf of one identity, and encrypts and
// decrypts message traffic with another party. LocalSigner holds the
// private key directly; the port is deliberately capability-shaped —
// Encrypt/Decrypt instead of key exposure — so a remote signer (NIP-07's
// window.nostr, NIP-46 delegation) can be substituted without changing
// how a module asks for a sealed message. Remote signers cannot hand out
// the nip44 conversation key (it is derived from private key material
// they never expose), but they can perform the two operations this port
// names — see ADR 0027.
type Signer interface {
	Pubkey() string
	Sign(evt *nostr.Event) error
	Encrypt(otherPub, plaintext string) (string, error)
	Decrypt(otherPub, ciphertext string) (string, error)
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

// conversationKey derives the nip44 key shared with otherPub. Unexported:
// the port hands out the Encrypt/Decrypt capability, never the key
// material (ADR 0027 — remote signers can do the former, never the
// latter).
func (s *LocalSigner) conversationKey(otherPub string) ([32]byte, error) {
	return nip44.GenerateConversationKey(otherPub, s.privKey)
}

func (s *LocalSigner) Encrypt(otherPub, plaintext string) (string, error) {
	key, err := s.conversationKey(otherPub)
	if err != nil {
		return "", fmt.Errorf("identity: conversation key: %w", err)
	}
	return nip44.Encrypt(plaintext, key)
}

func (s *LocalSigner) Decrypt(otherPub, ciphertext string) (string, error) {
	key, err := s.conversationKey(otherPub)
	if err != nil {
		return "", fmt.Errorf("identity: conversation key: %w", err)
	}
	return nip44.Decrypt(ciphertext, key)
}
