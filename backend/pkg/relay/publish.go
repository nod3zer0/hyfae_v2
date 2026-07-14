package relay

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/store"

	"github.com/nbd-wtf/go-nostr"
)

// PublishToRelays broadcasts a signed event to all configured relays. Fire-and-forget.
func PublishToRelays(ctx context.Context, db *store.DB, evt *nostr.Event) {
	if GlobalManager == nil {
		return
	}
	GlobalManager.PublishToAll(ctx, *evt)
}

// PublishToOutbox broadcasts a signed event to outbox relays only.
func PublishToOutbox(ctx context.Context, evt *nostr.Event) {
	if GlobalManager == nil {
		return
	}
	GlobalManager.PublishToRole(ctx, *evt, RoleOutbox, RoleGeneral)
}
