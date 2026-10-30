package relay

import (
	"context"

	"github.com/nbd-wtf/go-nostr"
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

// filtersMatch reports whether an event satisfies any filter in the slice.
func filtersMatch(filters nostr.Filters, ev *nostr.Event) bool {
	for _, f := range filters {
		if f.Matches(ev) {
			return true
		}
	}
	return false
}
