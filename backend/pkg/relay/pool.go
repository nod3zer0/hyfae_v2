package relay

import (
	"context"
	"log"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

var GlobalPool *nostr.SimplePool

// Subscription represents a module's interest in a set of Nostr events.
// Each module registers its own filter and handler; pool.go dispatches
// matching events without any module-specific knowledge.
type Subscription struct {
	// Name is used only for logging and debugging.
	Name    string
	Filters nostr.Filters
	Handler func(ctx context.Context, ev *nostr.Event)
}

var registrations []Subscription

// Register adds a module's subscription to the global registry.
// Must be called before StartupSync.
func Register(s Subscription) {
	registrations = append(registrations, s)
	log.Printf("[relay] registered subscription: %s", s.Name)
}

func InitPool(ctx context.Context) {
	GlobalPool = nostr.NewSimplePool(ctx)
}

// StartupSync connects to all configured relays and dispatches incoming
// events to each registered module handler. It is generic — it has no
// knowledge of any specific Nostr kind or application logic.
func StartupSync(ctx context.Context, db *store.DB) {
	if GlobalPool == nil {
		InitPool(ctx)
	}

	if len(registrations) == 0 {
		log.Println("[relay] No subscriptions registered, skipping sync daemon.")
		return
	}

	relays, err := db.Q.GetRelays(ctx)
	if err != nil || len(relays) == 0 {
		log.Println("[relay] No configured relays, skipping sync daemon.")
		return
	}

	var relayUrls []string
	for _, r := range relays {
		relayUrls = append(relayUrls, r.Url)
	}

	// Merge all registered filters into a single subscription to avoid
	// opening redundant WebSocket subscriptions to the same relay.
	var merged nostr.Filters
	for _, reg := range registrations {
		merged = append(merged, reg.Filters...)
	}

	sub := GlobalPool.SubMany(ctx, relayUrls, merged)
	go func() {
		for ev := range sub {
			for _, reg := range registrations {
				if filtersMatch(reg.Filters, ev.Event) {
					reg.Handler(ctx, ev.Event)
				}
			}
		}
	}()

	log.Printf("[relay] Sync daemon started: %d subscription(s) across %d relay(s)", len(registrations), len(relayUrls))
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

// DispatchForTest runs the same dispatch logic as the live loop against the
// current registrations. Intended for use in unit tests only.
func DispatchForTest(ev *nostr.Event) {
	ctx := context.Background()
	for _, reg := range registrations {
		if filtersMatch(reg.Filters, ev) {
			reg.Handler(ctx, ev)
		}
	}
}

