package engine

import (
	"context"
	"fmt"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/contact"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
)

// Contact returns a handle on the peer identified by pubkey (hex or npub),
// bound to the local user's signer (loaded from the database) and the engine's
// db + relay manager. It errors if no local identity has been set up yet.
func (e *Engine) Contact(pubkey string) (*contact.Contact, error) {
	// Accept npub as well as raw hex.
	peer := pubkey
	if _, decoded, err := nip19.Decode(pubkey); err == nil {
		if hexStr, ok := decoded.(string); ok {
			peer = hexStr
		}
	}

	me, err := e.db.Q.GetUser(context.Background())
	if err != nil {
		return nil, fmt.Errorf("engine: no local identity: %w", err)
	}
	signer, err := identity.NewSigner(me.EncryptedNostrPriv)
	if err != nil {
		return nil, fmt.Errorf("engine: build signer: %w", err)
	}

	return contact.New(peer, e.db, e.RelayManager(), signer), nil
}
