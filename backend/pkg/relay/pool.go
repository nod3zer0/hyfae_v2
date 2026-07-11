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

// StartupSync connects to all configured relays via the Manager and dispatches
// incoming events to each registered module handler.
func StartupSync(ctx context.Context, db *store.DB) {
	if GlobalPool == nil {
		InitPool(ctx)
	}

	mgr := NewManager(ctx, GlobalPool, db)
	mgr.SetHandlers(registrations)

	if len(registrations) == 0 {
		log.Println("[relay] No subscriptions registered, skipping sync daemon.")
		return
	}

	relays, err := db.Q.GetRelaysWithType(ctx)
	if err != nil || len(relays) == 0 {
		log.Println("[relay] No configured relays, skipping sync daemon.")
		return
	}

	var merged nostr.Filters
	for _, reg := range registrations {
		merged = append(merged, reg.Filters...)
	}

	for _, r := range relays {
		role := roleFromString(r.RelayType)
		if err := mgr.ConnectRelay(r.Url, role, merged); err != nil {
			log.Printf("[relay] Failed to connect %s: %v", r.Url, err)
		}
	}

	log.Printf("[relay] Sync daemon started: %d subscription(s) across %d relay(s)", len(registrations), len(relays))
}

func RegistrationCount() int {
	return len(registrations)
}

func RegistrationsSince(start int) []Subscription {
	if start >= len(registrations) {
		return nil
	}
	return registrations[start:]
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

