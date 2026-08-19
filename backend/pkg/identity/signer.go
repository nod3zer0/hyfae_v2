package identity

import (
	"fmt"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
)

// Signer wraps a Nostr private key, deriving its public key once at
// construction instead of leaving every caller to re-derive it (and pass
// the raw key material around) independently.
type Signer struct {
	privKey string
	pubKey  string
}

func NewSigner(privKeyHex string) (*Signer, error) {
	pub, err := nostr.GetPublicKey(privKeyHex)
	if err != nil {
		return nil, fmt.Errorf("identity: derive pubkey: %w", err)
	}
	return &Signer{privKey: privKeyHex, pubKey: pub}, nil
}

func (s *Signer) Pubkey() string {
	return s.pubKey
}

func (s *Signer) Sign(evt *nostr.Event) error {
	return evt.Sign(s.privKey)
}

func (s *Signer) ConversationKey(otherPub string) ([32]byte, error) {
	return nip44.GenerateConversationKey(otherPub, s.privKey)
}
