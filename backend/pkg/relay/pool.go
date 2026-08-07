package relay

import (
	"context"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// Subscription represents a module's interest in a set of Nostr events.
// Each module registers its own filter and handler; the Manager dispatches
// matching events without any module-specific knowledge.
type Subscription struct {
	// Name is used only for logging and debugging.
	Name    string
	Filters nostr.Filters
	Handler func(ctx context.Context, ev *nostr.Event)
}

// InitPool creates a new Nostr connection pool for one Manager instance.
func InitPool(ctx context.Context) *nostr.SimplePool {
	return nostr.NewSimplePool(ctx)
}

// StartupSync builds a Manager from pool and the given registry, connects to
// all configured relays, and dispatches incoming events to each registered
// module handler. pool must already exist (created via InitPool before any
// RegisterSync calls, since some modules use the pool immediately for
// historical backfill). Returns the Manager so callers can wire it into
// services that need to publish/query relay state later.
func StartupSync(ctx context.Context, db *store.DB, pool *nostr.SimplePool, registry *Registry) *Manager {
	mgr := NewManager(ctx, pool, db)

	subs := registry.All()
	mgr.SetHandlers(subs)

	if len(subs) == 0 {
		log.Println("[relay] No subscriptions registered, skipping sync daemon.")
		return mgr
	}

	relays, err := db.Q.GetRelaysWithType(ctx)
	if err != nil || len(relays) == 0 {
		log.Println("[relay] No configured relays, skipping sync daemon.")
		return mgr
	}

	var merged nostr.Filters
	for _, reg := range subs {
		merged = append(merged, reg.Filters...)
	}

	for _, r := range relays {
		role := roleFromString(r.RelayType)
		if err := mgr.ConnectRelay(r.Url, role, merged); err != nil {
			log.Printf("[relay] Failed to connect %s: %v", r.Url, err)
		}
	}

	log.Printf("[relay] Sync daemon started: %d subscription(s) across %d relay(s)", len(subs), len(relays))
	return mgr
}

// filtersMatch reports whether an event satisfies any filter in the slice.
func filtersMatch(filters nostr.Filters, ev *nostr.Event) bool {
	for _, f := range filters {
		if f.Matches(ev) {
			return true
		}
	}
	return false
}
