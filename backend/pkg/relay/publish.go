package relay

import (
	"context"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// PublishToRelays broadcasts a signed event to all configured relays. Fire-and-forget.
func PublishToRelays(ctx context.Context, db *store.DB, evt *nostr.Event) {
	if GlobalManager != nil {
		GlobalManager.PublishToAll(ctx, *evt)
		return
	}
	if GlobalPool == nil {
		return
	}
	relays, err := db.Q.GetRelays(ctx)
	if err != nil || len(relays) == 0 {
		return
	}
	urls := make([]string, 0, len(relays))
	for _, r := range relays {
		urls = append(urls, r.Url)
	}
	resultsCh := GlobalPool.PublishMany(ctx, urls, *evt)
	go func() {
		for result := range resultsCh {
			if result.Error != nil {
				log.Printf("[relay] publish to %s FAILED: %v", result.RelayURL, result.Error)
			}
		}
	}()
}

// PublishToOutbox broadcasts a signed event to outbox relays only.
func PublishToOutbox(ctx context.Context, evt *nostr.Event) {
	if GlobalManager == nil {
		return
	}
	GlobalManager.PublishToRole(ctx, *evt, RoleOutbox, RoleGeneral)
}
