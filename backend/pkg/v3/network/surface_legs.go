package network

import (
	"errors"
	"fmt"
	"log"
	"reflect"
	"sort"
	"sync"
	"time"
)

// SurfaceLegBound caps live screen legs. Rendezvous separately bounds each
// Attention plan to four simultaneous source relays.
const SurfaceLegBound = 8

// DefaultSurfaceNavigationGrace absorbs the dispose/init pair of ordinary
// navigation without dropping and re-standing the same REQ.
const DefaultSurfaceNavigationGrace = 2 * time.Second

// SurfaceStandResult is the actual network path of one display leg. Accepted is
// never inferred from the plan: it is exactly the relays whose dial and REQ
// handshake succeeded.
type SurfaceStandResult struct {
	Accepted  []string       `json:"accepted"`
	Attempted []string       `json:"attempted"`
	Failed    []RelayFailure `json:"failed,omitempty"`
	Fallback  bool           `json:"fallback"`
	// SourceErrors names provenance/plan-source lookup failures supplied by the
	// composition root rather than hiding them behind a successful fallback.
	SourceErrors []string `json:"sourceErrors,omitempty"`
}

func surfaceResult(sub *Subscription) SurfaceStandResult {
	if sub == nil {
		return SurfaceStandResult{}
	}
	return SurfaceStandResult{
		Accepted:  append([]string(nil), sub.Relays...),
		Attempted: append([]string(nil), sub.Attempted...),
		Failed:    append([]RelayFailure(nil), sub.Failed...),
		Fallback:  sub.Fallback,
	}
}

type SurfaceLegs struct {
	mu     sync.Mutex
	legs   map[string]*surfaceLeg
	graced map[string]*surfaceLeg
	timers map[string]*time.Timer
	order  []string
	subber func(Filter) (*Subscription, error)
	cancel func(*Subscription)
	grace  time.Duration
	closed bool
}

type surfaceLeg struct {
	sub *Subscription

	cursorMu sync.Mutex
	cursor   time.Time
}

func (l *surfaceLeg) watermark() time.Time {
	l.cursorMu.Lock()
	defer l.cursorMu.Unlock()
	return l.cursor
}

func (l *surfaceLeg) record(note Note) {
	l.cursorMu.Lock()
	if note.Timestamp.After(l.cursor) {
		l.cursor = note.Timestamp
	}
	l.cursorMu.Unlock()
}

// NewSurfaceLegs builds the screen-scoped Attention owner over the existing
// ConnectionManager.Subscribe → Rendezvous → dial path.
func NewSurfaceLegs(subber func(Filter) (*Subscription, error), cancel func(*Subscription)) *SurfaceLegs {
	return &SurfaceLegs{
		legs:   make(map[string]*surfaceLeg, 4),
		graced: make(map[string]*surfaceLeg),
		timers: make(map[string]*time.Timer),
		subber: subber,
		cancel: cancel,
		grace:  DefaultSurfaceNavigationGrace,
	}
}

// Stand performs make-before-break. A material source change therefore re-stands
// only this id, keeps its cursor, and leaves the old leg live if the replacement
// fails. Reopening from the navigation-grace set reuses the identical REQ.
func (s *SurfaceLegs) Stand(id string, filter Filter, deliver func(Note)) (*Subscription, error) {
	if id == "" || s.subber == nil || deliver == nil {
		return nil, fmt.Errorf("surface stand requires an id, subscription path, and delivery")
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("surface legs are shut down")
	}
	if old := s.graced[id]; old != nil && reflect.DeepEqual(old.sub.Filter, filter) {
		delete(s.graced, id)
		if timer := s.timers[id]; timer != nil {
			timer.Stop()
			delete(s.timers, id)
		}
		s.legs[id] = old
		s.touchLocked(id)
		s.mu.Unlock()
		return old.sub, nil
	}
	gracedOld := s.graced[id]
	if gracedOld != nil {
		delete(s.graced, id)
		if timer := s.timers[id]; timer != nil {
			timer.Stop()
			delete(s.timers, id)
		}
	}
	old := s.legs[id]
	if old != nil {
		cursor := old.watermark()
		if filter.Since.IsZero() || cursor.After(filter.Since) {
			filter.Since = cursor
		}
	}
	s.mu.Unlock()

	sub, err := s.subber(filter)
	if err != nil {
		if gracedOld != nil {
			s.mu.Lock()
			if !s.closed {
				s.graced[id] = gracedOld
				s.armDropLocked(id, gracedOld)
			}
			s.mu.Unlock()
		}
		return nil, err
	}
	leg := &surfaceLeg{sub: sub, cursor: filter.Since}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		s.cancel(sub)
		return nil, errors.New("surface legs are shut down")
	}
	// A concurrent newer Stand may have replaced the old leg while this dial
	// ran. Cancel exactly what this call observed, never that newer surface.
	current := s.legs[id]
	s.legs[id] = leg
	s.touchLocked(id)
	var evicted []*Subscription
	for len(s.legs) > SurfaceLegBound && len(s.order) > 0 {
		oldest := s.order[0]
		s.order = s.order[1:]
		if evict := s.legs[oldest]; evict != nil {
			evicted = append(evicted, evict.sub)
			delete(s.legs, oldest)
			s.removeOrderLocked(oldest)
		}
	}
	s.mu.Unlock()

	if gracedOld != nil {
		s.cancel(gracedOld.sub)
	}
	if current != nil && current != leg {
		s.cancel(current.sub)
	}
	if old != nil && old != current {
		s.cancel(old.sub)
	}
	for _, cancelled := range evicted {
		s.cancel(cancelled)
	}
	go func() {
		for note := range sub.Notes {
			leg.record(note)
			deliver(note)
		}
	}()
	return sub, nil
}

func (s *SurfaceLegs) touchLocked(id string) {
	s.removeOrderLocked(id)
	s.order = append(s.order, id)
}

func (s *SurfaceLegs) removeOrderLocked(id string) {
	for i, existing := range s.order {
		if existing == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			return
		}
	}
}

// Drop moves only this Attention lease into short navigation grace. Durable
// gather/watch work is not represented here and is intentionally untouched.
func (s *SurfaceLegs) Drop(id string) {
	s.mu.Lock()
	leg := s.legs[id]
	if leg == nil {
		s.mu.Unlock()
		return
	}
	delete(s.legs, id)
	s.removeOrderLocked(id)
	s.graced[id] = leg
	s.armDropLocked(id, leg)
	s.mu.Unlock()
}

func (s *SurfaceLegs) armDropLocked(id string, leg *surfaceLeg) {
	if old := s.timers[id]; old != nil {
		old.Stop()
	}
	s.timers[id] = time.AfterFunc(s.grace, func() {
		s.mu.Lock()
		if s.graced[id] != leg {
			s.mu.Unlock()
			return
		}
		delete(s.graced, id)
		delete(s.timers, id)
		s.mu.Unlock()
		s.cancel(leg.sub)
	})
}

// DropAll bypasses grace: shutdown and explicit account teardown are not
// navigation, and no timer may resurrect work afterwards.
func (s *SurfaceLegs) DropAll() {
	s.mu.Lock()
	legs := s.legs
	graced := s.graced
	timers := s.timers
	s.legs = make(map[string]*surfaceLeg)
	s.graced = make(map[string]*surfaceLeg)
	s.timers = make(map[string]*time.Timer)
	s.order = nil
	s.closed = true
	s.mu.Unlock()
	for _, timer := range timers {
		timer.Stop()
	}
	for _, leg := range legs {
		s.cancel(leg.sub)
	}
	for _, leg := range graced {
		s.cancel(leg.sub)
	}
}

// ReplanAuthors re-stands only screens that name an author whose
// outbox/source information changed. The filter and delivery cursor stay the
// same; a fresh identical endpoint plan is a no-op, not a REQ churn event.
func (s *SurfaceLegs) ReplanAuthors(author string, deliverFor func(string) func(Note), planFor func(Filter) []string) {
	if s == nil || author == "" || deliverFor == nil || planFor == nil {
		return
	}
	s.mu.Lock()
	var ids []string
	for id, leg := range s.legs {
		for _, named := range leg.sub.Filter.Authors {
			if named == author {
				ids = append(ids, id)
				break
			}
		}
	}
	sort.Strings(ids)
	s.mu.Unlock()
	for _, id := range ids {
		s.mu.Lock()
		leg := s.legs[id]
		var filter Filter
		if leg != nil {
			filter = leg.sub.Filter
		}
		s.mu.Unlock()
		if leg == nil {
			continue
		}
		planned := planFor(filter)
		if len(planned) > 4 {
			planned = planned[:4]
		}
		s.mu.Lock()
		current := s.legs[id]
		if current == nil {
			s.mu.Unlock()
			continue
		}
		actual := append([]string(nil), current.sub.Relays...)
		s.mu.Unlock()
		if sameRelayIDs(planned, actual) {
			continue
		}
		if _, err := s.Stand(id, filter, deliverFor(id)); err != nil {
			// Stand's make-before-break contract keeps the old surface usable.
			log.Printf("network: surface %s source replan failed: %v", id, err)
		}
	}
}

func sameRelayIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a)+len(b))
	for _, id := range a {
		counts[id]++
	}
	for _, id := range b {
		counts[id]--
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}

// Count reports visible surface legs, excluding those awaiting grace expiry.
func (s *SurfaceLegs) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.legs)
}
