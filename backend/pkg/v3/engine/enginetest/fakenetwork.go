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

// RecordingNet decorates FakeNetwork with a capture of every published
// event, so a test can assert on what actually reached the wire —
// FakeNetwork delivers to engines but keeps no record of its own.
type RecordingNet struct {
	*FakeNetwork
	mu   sync.Mutex
	seen []nostr.Event
}

// NewRecordingNet builds a RecordingNet over a fresh FakeNetwork.
func NewRecordingNet() *RecordingNet {
	return &RecordingNet{FakeNetwork: &FakeNetwork{}}
}

func (r *RecordingNet) Publish(ctx context.Context, evt nostr.Event) error {
	r.mu.Lock()
	r.seen = append(r.seen, evt)
	r.mu.Unlock()
	return r.FakeNetwork.Publish(ctx, evt)
}

// OfKind returns a copy of the captured events of one kind.
func (r *RecordingNet) OfKind(kind int) []nostr.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []nostr.Event
	for _, e := range r.seen {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}
