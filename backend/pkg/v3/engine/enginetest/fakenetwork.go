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
	// bootBuffer, once bootBuffered is set, holds every published event
	// instead of fan-out (see ArmBootBuffer); an unarmed bus — every
	// module test's usage — delivers exactly as it always has.
	bootBuffer   []nostr.Event
	bootBuffered bool

	// PublishHook, when non-nil, is consulted by Publish before fan-out:
	// returning an error fails the publish (wire-absent) while local
	// application proceeds — the successful-but-unpublished rule's test seam.
	PublishHook func(nostr.Event) error
}

// Register adds e to the set of engines Publish broadcasts to.
func (n *FakeNetwork) Register(e *engine.Engine) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.engines = append(n.engines, e)
}

// ArmBootBuffer starts the subscriptions-up boot barrier
// (relay-robustness ticket 04): from now on Publish buffers each event
// instead of delivering it, until ReleaseBoot. The bus has no retention,
// so a fan-out during a multi-engine boot reaches only the engines
// registered so far — a half-attached world where a late engine's missed
// ancestry is permanent (the radek artifact: one fake-bus engine of fifty
// subscribed after turn-0 beats and FK-dropped its ratings forever).
// Buffering instead of blocking keeps boot live: a module's synchronous
// boot publish cannot deadlock on a release the boot itself performs.
func (n *FakeNetwork) ArmBootBuffer() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.bootBuffered = true
}

// ReleaseBoot ends the boot barrier: every buffered event is delivered to
// every now-registered engine — each event once, on the releasing
// goroutine, in publish order — and later publishes fan out live. Call it
// when every engine that will ever register has registered; a release
// before the last Register would put the late engine back into the hole
// the barrier exists to close.
func (n *FakeNetwork) ReleaseBoot() {
	n.mu.Lock()
	buffered := n.bootBuffer
	n.bootBuffer = nil
	n.bootBuffered = false
	engines := append([]*engine.Engine{}, n.engines...)
	n.mu.Unlock()
	for i := range buffered {
		for _, e := range engines {
			e.DeliverEvent(&buffered[i])
		}
	}
}

func (n *FakeNetwork) Publish(_ context.Context, evt nostr.Event) error {
	n.mu.Lock()
	if n.PublishHook != nil {
		if err := n.PublishHook(evt); err != nil {
			n.mu.Unlock()
			return err
		}
	}
	if n.bootBuffered {
		n.bootBuffer = append(n.bootBuffer, evt)
		n.mu.Unlock()
		return nil
	}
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
