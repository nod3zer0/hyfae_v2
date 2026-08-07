package relay

import (
	"context"

	"github.com/nbd-wtf/go-nostr"
)

// PublishToRelays broadcasts a signed event to all of mgr's configured relays. Fire-and-forget.
func PublishToRelays(ctx context.Context, mgr *Manager, evt *nostr.Event) {
	if mgr == nil {
		return
	}
	mgr.PublishToAll(ctx, *evt)
}

// PublishToOutbox broadcasts a signed event to mgr's outbox relays only.
func PublishToOutbox(ctx context.Context, mgr *Manager, evt *nostr.Event) {
	if mgr == nil {
		return
	}
	mgr.PublishToRole(ctx, *evt, RoleOutbox, RoleGeneral)
}
