package network

import (
	"sync"
)

// SurfaceLegBound caps the live surface-scoped subscriptions. A surface
// is a screen the reader is looking at: its leg lives exactly as long as
// the screen does, and the bound is the slot budget a relay's
// max_subscriptions leaves after the standing legs take their share.
// Overflow evicts the least-recently-touched surface first - the oldest
// idle screen loses its realtime leg, not the one the reader is on.
const SurfaceLegBound = 8

// SurfaceLegs manages the surface-scoped subscriptions: the screen-scoped
// REQs whose lifetime is the screen's, not the session's. The standing
// legs (posts, control, notice, serve-read) cover what follows the user
// everywhere; a surface leg covers what follows the user's ATTENTION -
// the tag screen's topic feed, the profile's archive, the post's context
// (replies, ratings, labels by reference).
//
// Two properties the standing legs' replan machinery deliberately does
// not have, and must not grow:
//
//   - Surface legs survive a replan. The standing legs tear down and
//     re-stand on every follow/relay-list change; a surface leg is
//     keyed by the screen's id, and tearing it down because the reader
//     followed someone would drop the context mid-read for no reason.
//   - Overflow evicts by recency, not by plan priority. The standing
//     legs' plan is a set-cover decision; a surface's claim to its slot
//     is "the reader is looking at it right now", and the LRU is the
//     honest order of that claim.
//
// Delivery shares the pump's ingest path: a surface leg's notes go
// through the same dedup and dispatch as the standing legs', so the
// storage plane sees one stream and the admission gates apply once.
type SurfaceLegs struct {
	mu     sync.Mutex
	legs   map[string]*surfaceLeg
	order  []string
	subber func(Filter) (*Subscription, error)
	cancel func(*Subscription)
}

type surfaceLeg struct {
	sub *Subscription
}

// NewSurfaceLegs builds the manager. subber stands a subscription (the
// connection manager's Subscribe: the planner resolves the relays);
// cancel tears one down. The delivery is per-leg - Stand takes it -
// because each leg's notes ride that leg's own cursor and backpressure
// posture, not one shared drain.
func NewSurfaceLegs(subber func(Filter) (*Subscription, error), cancel func(*Subscription)) *SurfaceLegs {
	return &SurfaceLegs{
		legs:   make(map[string]*surfaceLeg, 4),
		subber: subber,
		cancel: cancel,
	}
}

// Stand stands the surface's leg. An existing leg for the same id is
// replaced (a screen re-opened with different parameters - a different
// tag slice, a different post - is a new leg wearing the old id). The
// leg's notes pump into deliver on their own goroutine; a slow screen
// backpressures into the relay, which is the honest shape for a leg
// whose lifetime the reader controls.
func (s *SurfaceLegs) Stand(id string, filter Filter, deliver func(Note)) (*Subscription, error) {
	if id == "" || s.subber == nil || deliver == nil {
		return nil, nil
	}
	sub, err := s.subber(filter)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.legs[id]; ok {
		s.cancel(old.sub)
		for i, o := range s.order {
			if o == id {
				s.order = append(s.order[:i], s.order[i+1:]...)
				break
			}
		}
	}
	s.legs[id] = &surfaceLeg{sub: sub}
	s.order = append(s.order, id)
	// The recency eviction: the oldest idle surface loses its leg first.
	for len(s.legs) > SurfaceLegBound {
		oldest := s.order[0]
		if leg, ok := s.legs[oldest]; ok {
			s.cancel(leg.sub)
			delete(s.legs, oldest)
		}
		s.order = s.order[1:]
	}
	go func() {
		for n := range sub.Notes {
			deliver(n)
		}
	}()
	return sub, nil
}

// Drop cancels the surface's leg. A screen closed or navigated away
// from calls this; an unknown id is a no-op (the screen's dispose may
// race its own stand).
func (s *SurfaceLegs) Drop(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	leg, ok := s.legs[id]
	delete(s.legs, id)
	for i, o := range s.order {
		if o == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	if ok {
		s.cancel(leg.sub)
	}
}

// DropAll tears every surface leg down - the shutdown path's cleanup,
// called with the rest of the cycle's handles.
func (s *SurfaceLegs) DropAll() {
	s.mu.Lock()
	legs := s.legs
	s.legs = make(map[string]*surfaceLeg)
	s.order = nil
	s.mu.Unlock()
	for _, leg := range legs {
		s.cancel(leg.sub)
	}
}

// Count reports the live surface legs - the diagnostics read.
func (s *SurfaceLegs) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.legs)
}
