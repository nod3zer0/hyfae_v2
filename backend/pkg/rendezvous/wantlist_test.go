package rendezvous

import (
	"testing"
	"time"
)

func TestNeedsAuthorRangeWant_NoCursorYet(t *testing.T) {
	w := newWantlistManager(nil, nil)
	since, until, needed := w.NeedsAuthorRangeWant("author1", 1000)
	if !needed {
		t.Fatal("expected a want to be needed when no cursor exists yet")
	}
	if since != 0 || until != 1000 {
		t.Fatalf("since=%d until=%d, want since=0 until=1000", since, until)
	}
}

func TestNeedsAuthorRangeWant_AlreadyCovered(t *testing.T) {
	w := newWantlistManager(nil, nil)
	w.recordCursor("author:author1", 500, 2000)

	_, _, needed := w.NeedsAuthorRangeWant("author1", 1000)
	if needed {
		t.Fatal("expected no want needed: viewport (1000) is within already-fetched range [500,2000]")
	}
}

func TestNeedsAuthorRangeWant_GapBelowCursor(t *testing.T) {
	w := newWantlistManager(nil, nil)
	w.recordCursor("author:author1", 500, 2000)

	since, until, needed := w.NeedsAuthorRangeWant("author1", 100)
	if !needed {
		t.Fatal("expected a want needed: viewport (100) is below the oldest fetched (500)")
	}
	if until != 500 {
		t.Fatalf("until = %d, want 500 (fill the gap down to what's already covered)", until)
	}
	_ = since
}

func TestNeedsTagRangeWant_SameSemanticsAsAuthorRange(t *testing.T) {
	w := newWantlistManager(nil, nil)
	w.recordCursor("tag:bitcoin", 500, 2000)

	if _, _, needed := w.NeedsTagRangeWant("bitcoin", 1000); needed {
		t.Fatal("expected no want needed within already-covered range")
	}
	if _, _, needed := w.NeedsTagRangeWant("bitcoin", 100); !needed {
		t.Fatal("expected a want needed below the covered range")
	}
}

func TestDebounced_BlocksRapidRepeat(t *testing.T) {
	w := newWantlistManager(nil, nil)

	if !w.debounced("author:author1") {
		t.Fatal("first call should proceed")
	}
	if w.debounced("author:author1") {
		t.Fatal("immediate repeat should be blocked by the debounce guard")
	}
}

func TestDebounced_AllowsAfterInterval(t *testing.T) {
	w := newWantlistManager(nil, nil)
	w.debounceMu.Lock()
	w.lastCall["author:author1"] = time.Now().Add(-2 * minBroadcastInterval)
	w.debounceMu.Unlock()

	if !w.debounced("author:author1") {
		t.Fatal("expected the call to proceed once the debounce interval has elapsed")
	}
}

func TestWithinRange(t *testing.T) {
	cases := []struct {
		ts, since, until int64
		want             bool
	}{
		{ts: 100, since: 0, until: 0, want: true},     // fully open
		{ts: 100, since: 50, until: 0, want: true},    // open-ended upper bound
		{ts: 100, since: 150, until: 0, want: false},  // below lower bound
		{ts: 100, since: 0, until: 50, want: false},   // above upper bound
		{ts: 100, since: 50, until: 150, want: true},  // within bounds
		{ts: 100, since: 100, until: 100, want: true}, // exact boundary match
	}
	for _, c := range cases {
		if got := withinRange(c.ts, c.since, c.until); got != c.want {
			t.Errorf("withinRange(%d,%d,%d) = %v, want %v", c.ts, c.since, c.until, got, c.want)
		}
	}
}
