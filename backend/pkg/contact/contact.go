// Package contact is a base primitive: an OOP handle on another user that bundles
// the db / relay manager / signer a caller would otherwise thread by hand, and
// exposes intent-level methods (Send, Store) built on the shared messaging and
// store primitives. Feature modules construct one via engine.Contact(pubkey).
package contact

import (
	"context"
	"fmt"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// KindDirectMessage is the NIP-17 chat-message kind carried inside the gift wrap.
const KindDirectMessage = 14

// Contact is a handle on a peer identified by their hex pubkey, bound to the
// local user's signer and the engine's db / relay manager.
type Contact struct {
	pubkey string
	db     *store.DB
	mgr    *relay.Manager
	signer *identity.Signer
}

// New builds a Contact. pubkey is the peer's hex pubkey; signer is the local
// user's signer.
func New(pubkey string, db *store.DB, mgr *relay.Manager, signer *identity.Signer) *Contact {
	return &Contact{pubkey: pubkey, db: db, mgr: mgr, signer: signer}
}

// Pubkey returns the peer's hex pubkey.
func (c *Contact) Pubkey() string { return c.pubkey }

// Send gift-wraps message (NIP-59) and publishes it to the peer via the shared
// messaging primitive.
func (c *Contact) Send(ctx context.Context, message string) error {
	if c.mgr == nil {
		return fmt.Errorf("contact: relay manager not ready")
	}
	rumor := c.rumor(message)
	return messaging.PublishEncrypted(ctx, c.mgr, c.signer, c.pubkey, rumor)
}

// Store persists an outgoing message locally (encrypted with the conversation
// key) so it appears in message history without a round-trip through relays.
func (c *Contact) Store(ctx context.Context, message string) error {
	key, err := c.signer.ConversationKey(c.pubkey)
	if err != nil {
		return fmt.Errorf("contact: conversation key: %w", err)
	}
	encrypted, err := nip44.Encrypt(message, key)
	if err != nil {
		return fmt.Errorf("contact: encrypt: %w", err)
	}

	// Build + sign an event purely to obtain a stable content-addressed ID.
	evt := c.rumor(message)
	if err := c.signer.Sign(&evt); err != nil {
		return fmt.Errorf("contact: sign: %w", err)
	}

	// Ensure the peer node row exists before inserting (FK constraint).
	if err := c.db.Q.InsertNode(ctx, c.pubkey); err != nil {
		return fmt.Errorf("contact: insert node: %w", err)
	}
	if err := c.db.Q.InsertDirectMessage(ctx, dbgen.InsertDirectMessageParams{
		ID:               evt.ID,
		SenderPub:        c.signer.Pubkey(),
		ReceiverPub:      c.pubkey,
		EncryptedContent: encrypted,
		CreatedAt:        int64(evt.CreatedAt),
	}); err != nil {
		return fmt.Errorf("contact: insert message: %w", err)
	}
	return nil
}

func (c *Contact) rumor(message string) nostr.Event {
	return nostr.Event{
		Kind:      KindDirectMessage,
		PubKey:    c.signer.Pubkey(),
		Content:   message,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", c.pubkey}},
	}
}
