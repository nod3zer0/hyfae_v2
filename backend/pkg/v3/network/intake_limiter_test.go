package network

import (
	"testing"
	"time"
)

// The intake limiter's arithmetic: one sliding minute per sender, the
// budget a budgets.go symbol owns. This is where the flood cap's
// numbers are pinned - the sim's flood step runs at the pump chain's
// real drain rate, where the bounded buffers shed a burst before the
// limiter ever sees it, so the per-window arithmetic lives here.
func TestIntakeLimiterBoundsSlidingMinute(t *testing.T) {
	l := NewIntakeLimiter(30, 8)
	now := time.Now()
	l.now = func() time.Time { return now }

	// Forty rapid arrivals from one sender: thirty admitted, ten declined.
	admitted := 0
	for i := 0; i < 40; i++ {
		if l.Allow("sybil") {
			admitted++
		}
	}
	if admitted != 30 {
		t.Fatalf("forty arrivals in one minute admitted %d, want 30", admitted)
	}
	if l.Allow("sybil") {
		t.Fatal("the window is full; the next arrival must be declined")
	}

	// The window slides: fifty-nine seconds later the early stamps are
	// still inside, one more second and they age out.
	now = now.Add(59 * time.Second)
	if l.Allow("sybil") {
		t.Fatal("a stamp from a minute ago is still inside the window")
	}
	now = now.Add(2 * time.Second)
	if !l.Allow("sybil") {
		t.Fatal("the aged-out stamps must return budget")
	}
}

func TestIntakeLimiterSendersAreIndependent(t *testing.T) {
	l := NewIntakeLimiter(30, 8)
	now := time.Now()
	l.now = func() time.Time { return now }

	for i := 0; i < 30; i++ {
		if !l.Allow("sybil") {
			t.Fatalf("arrival %d of the sybil's own budget was declined", i)
		}
	}
	if !l.Allow("honest") {
		t.Fatal("one sender's full window must not spend another sender's budget")
	}
}

func TestIntakeLimiterEvictsStaleSenders(t *testing.T) {
	l := NewIntakeLimiter(30, 2)
	now := time.Now()
	l.now = func() time.Time { return now }

	// Three senders, capacity two: the least-recently-active one yields
	// its seat, and the bound holds.
	for _, s := range []string{"a", "b", "c"} {
		if !l.Allow(s) {
			t.Fatalf("sender %s was declined while the map had room to evict", s)
		}
	}
	if !l.Allow("d") {
		t.Fatal("the fourth sender must evict the stalest, not be declined")
	}
}

func TestIntakeLimiterEmptySenderDeclined(t *testing.T) {
	l := NewIntakeLimiter(30, 8)
	if l.Allow("") {
		t.Fatal("an empty sender is not a sender")
	}
}
