package network

import (
	"testing"
	"time"
)

// The surface legs' contract: a leg lives exactly as long as its screen,
// survives the standing legs' replans (they never touch this manager),
// and the bound evicts the least-recently-touched surface first.
func TestSurfaceLegsStandAndDrop(t *testing.T) {
	var cancelled []*Subscription
	subber := func(f Filter) (*Subscription, error) {
		sub := &Subscription{Filter: f}
		ch := make(chan Note, 8)
		sub.Notes = ch
		return sub, nil
	}
	cancel := func(sub *Subscription) {
		cancelled = append(cancelled, sub)
		sub.Cancel()
	}
	deliver := func(Note) {}
	s := NewSurfaceLegs(subber, cancel)
	_ = deliver

	if _, err := s.Stand("post:abc", Filter{Kinds: []int{1111, 8801}, TagValues: map[string][]string{"e": {"abc"}}}, deliver); err != nil {
		t.Fatalf("stand: %v", err)
	}
	if s.Count() != 1 {
		t.Fatalf("count after first stand: %d", s.Count())
	}
	// A re-stand with the same id replaces the old leg: the screen
	// re-opened with different parameters is a new leg wearing the id.
	if _, err := s.Stand("post:abc", Filter{Kinds: []int{1111}, TagValues: map[string][]string{"e": {"abc"}}}, deliver); err != nil {
		t.Fatalf("re-stand: %v", err)
	}
	if s.Count() != 1 {
		t.Fatalf("re-stand must replace, not stack: %d", s.Count())
	}
	if len(cancelled) != 1 {
		t.Fatalf("the replaced leg must be cancelled: %d", len(cancelled))
	}

	s.grace = 10 * time.Millisecond
	s.Drop("post:abc")
	if s.Count() != 0 {
		t.Fatalf("drop relinquishes the visible slot immediately: %d", s.Count())
	}
	if len(cancelled) != 1 {
		t.Fatal("navigation grace must not cancel the leg immediately")
	}
	if _, err := s.Stand("post:abc", Filter{Kinds: []int{1111}, TagValues: map[string][]string{"e": {"abc"}}}, deliver); err != nil {
		t.Fatalf("reopen during navigation grace: %v", err)
	}
	if len(cancelled) != 1 {
		t.Fatal("reopening during grace must reuse the identical leg")
	}
	s.DropAll()
	if len(cancelled) != 2 {
		t.Fatalf("final teardown must cancel the surviving leg: %d", len(cancelled))
	}
	// Dropping an unknown id is a no-op (the screen's dispose may race
	// its own stand).
	s.Drop("post:abc")
	if len(cancelled) != 2 {
		t.Fatal("dropping an unknown id must cancel nothing")
	}
}

func TestSurfaceLegsLRUEviction(t *testing.T) {
	cancelled := make(map[*Subscription]bool)
	deliver := func(Note) {}
	s := NewSurfaceLegs(
		func(Filter) (*Subscription, error) { return &Subscription{Notes: make(chan Note, 4)}, nil },
		func(sub *Subscription) { cancelled[sub] = true; sub.Cancel() },
	)
	_ = deliver
	// Fill to the bound: eight surfaces, each holding its slot.
	subs := make([]*Subscription, SurfaceLegBound+1)
	for i := range SurfaceLegBound + 1 {
		sub, err := s.Stand(surfaceID(i), Filter{Kinds: []int{1}}, deliver)
		if err != nil {
			t.Fatalf("stand %d: %v", i, err)
		}
		subs[i] = sub
	}
	if s.Count() != SurfaceLegBound {
		t.Fatalf("count at bound: %d", s.Count())
	}
	// Touch surface 0 again: it becomes the most recently used.
	subs[0], _ = s.Stand(surfaceID(0), Filter{Kinds: []int{1}}, deliver)
	// One more stand: the LRU (surface 1, untouched since) evicts - not
	// surface 0, which was just touched.
	if _, err := s.Stand(surfaceID(SurfaceLegBound+1), Filter{Kinds: []int{1}}, deliver); err != nil {
		t.Fatalf("overflow stand: %v", err)
	}
	if s.Count() != SurfaceLegBound {
		t.Fatalf("the bound must hold: %d", s.Count())
	}
	if !cancelled[subs[1]] {
		t.Fatal("the least-recently-touched surface must evict first")
	}
	if cancelled[subs[0]] {
		t.Fatal("the just-touched surface must survive the eviction")
	}
}

func TestSurfaceLegsDeliversThroughSharedIngest(t *testing.T) {
	notes := make(chan Note, 8)
	sub := &Subscription{}
	sub.Notes = notes
	got := make(chan Note, 8)
	s := NewSurfaceLegs(
		func(Filter) (*Subscription, error) { return sub, nil },
		func(*Subscription) {},
	)
	if _, err := s.Stand("tag:mycology", Filter{Kinds: []int{1}}, func(n Note) { got <- n }); err != nil {
		t.Fatalf("stand: %v", err)
	}
	notes <- Note{ID: "n1", Kind: 1}
	select {
	case n := <-got:
		if n.ID != "n1" {
			t.Fatalf("the leg's note: %+v", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the leg's note never reached the shared ingest")
	}
}

func TestSurfaceLegsDropAllTearsEverything(t *testing.T) {
	cancelled := 0
	deliver := func(Note) {}
	s := NewSurfaceLegs(
		func(Filter) (*Subscription, error) { return &Subscription{Notes: make(chan Note, 4)}, nil },
		func(*Subscription) { cancelled++ },
	)
	for i := range 5 {
		if _, err := s.Stand(surfaceID(i), Filter{Kinds: []int{1}}, deliver); err != nil {
			t.Fatalf("stand %d: %v", i, err)
		}
	}
	s.DropAll()
	if cancelled != 5 || s.Count() != 0 {
		t.Fatalf("drop-all: cancelled=%d count=%d", cancelled, s.Count())
	}
}

func surfaceID(i int) string {
	return "surface-" + string(rune('a'+i))
}

// A compile-time guard the surface legs rely on: the Subscription's
// Cancel is the teardown seam the manager's cancel closure wraps.
var _ = (*Subscription).Cancel
