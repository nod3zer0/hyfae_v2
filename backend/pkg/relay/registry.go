package relay

import (
	"context"
	"log"
	"sync"

	"github.com/nbd-wtf/go-nostr"
)

// Registry holds a set of module subscriptions for one relay Manager
// instance. Each engine/simulated user owns its own Registry so multiple
// instances can coexist in one process without clobbering each other's
// subscriptions.
type Registry struct {
	mu         sync.Mutex
	subs       []Subscription
	registered map[string]bool
}

func NewRegistry() *Registry {
	return &Registry{registered: make(map[string]bool)}
}

// MarkRegistered claims a named idempotency slot (e.g. a module name) on
// this registry, returning true only the first time it's called for that
// name. Modules whose RegisterSync should only ever run once per engine use
// this instead of a package-level bool, which would incorrectly block a
// second, independent engine's first-ever call in the same process.
func (r *Registry) MarkRegistered(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.registered[name] {
		return false
	}
	r.registered[name] = true
	return true
}

// Register adds a module's subscription. Must be called before the Manager
// connects its relays, or the new subscription misses the initial sync.
func (r *Registry) Register(s Subscription) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.subs = append(r.subs, s)
	log.Printf("[relay] registered subscription: %s", s.Name)
}

func (r *Registry) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.subs)
}

func (r *Registry) Since(start int) []Subscription {
	r.mu.Lock()
	defer r.mu.Unlock()
	if start >= len(r.subs) {
		return nil
	}
	out := make([]Subscription, len(r.subs)-start)
	copy(out, r.subs[start:])
	return out
}

func (r *Registry) All() []Subscription {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Subscription, len(r.subs))
	copy(out, r.subs)
	return out
}

// DispatchForTest runs the same dispatch logic as the live loop against the
// current registrations. Intended for use in unit tests only.
func (r *Registry) DispatchForTest(ev *nostr.Event) {
	ctx := context.Background()
	for _, reg := range r.All() {
		if filtersMatch(reg.Filters, ev) {
			reg.Handler(ctx, ev)
		}
	}
}
