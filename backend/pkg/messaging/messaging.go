// Package messaging is a base primitive for encrypted, gift-wrapped Nostr
// messaging (NIP-59). Feature modules (friendship, contact, …) build on it
// instead of re-implementing gift wrap + publish, so there is one code path for
// "send an encrypted event to a pubkey."
package messaging

import (
	"context"
	"fmt"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"github.com/nbd-wtf/go-nostr/nip59"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
)

// PublishEncrypted gift-wraps rumor for recipientPub (NIP-59) using signer's
// keys and publishes it to the recipient's relays via mgr.
func PublishEncrypted(ctx context.Context, mgr *relay.Manager, signer *identity.Signer, recipientPub string, rumor nostr.Event) error {
	conversationKey, err := signer.ConversationKey(recipientPub)
	if err != nil {
		return fmt.Errorf("messaging: conversation key: %w", err)
	}

	encrypt := func(plaintext string) (string, error) {
		return nip44.Encrypt(plaintext, conversationKey)
	}

	gw, err := nip59.GiftWrap(rumor, recipientPub, encrypt, signer.Sign, nil)
	if err != nil {
		return fmt.Errorf("messaging: gift wrap: %w", err)
	}

	relay.PublishToRelays(ctx, mgr, &gw)
	log.Printf("[messaging] Published gift-wrapped Kind %d to relays (gw ID: %s)", rumor.Kind, gw.ID[:8])
	return nil
}
