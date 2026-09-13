// Package enginetest provides small test doubles shared across the engine
// and module test suites, so a fix or extension to one applies everywhere
// rather than drifting across hand-copied duplicates.
package enginetest

import (
	"context"
	"sync"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
)

// FakeNetwork stands in for real relays: Publish broadcasts to every
// registered engine, exactly like a shared relay would, so subscriptions
// filter locally instead of the network doing any addressing.
type FakeNetwork struct {
	mu      sync.Mutex
	engines []*engine.Engine
}

// Register adds e to the set of engines Publish broadcasts to.
func (n *FakeNetwork) Register(e *engine.Engine) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.engines = append(n.engines, e)
}

func (n *FakeNetwork) Publish(_ context.Context, evt nostr.Event) error {
	n.mu.Lock()
	engines := append([]*engine.Engine{}, n.engines...)
	n.mu.Unlock()
	for _, e := range engines {
		e.DeliverEvent(&evt)
	}
	return nil
}
