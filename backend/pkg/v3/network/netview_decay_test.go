package network

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Network-pooling ticket 07: the relay-kind tag-activity ranking decays by
// recency (count × 2^(-age/RelayActivityHalfLife)) instead of ranking raw
// cumulative counts until the 30-day prune cliff removes them wholesale.
// These tests pin the three behaviors the ticket's acceptance named.

// fixedClock is the view's now seam driven by a mutable instant. The mutex
// makes it safe for the background goroutines (NIP-11 fetcher, decay sweeps)
// that read the clock while the test goroutine ticks it.
type fixedClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *fixedClock) tick(d time.Duration) { c.mu.Lock(); c.at = c.at.Add(d); c.mu.Unlock() }
func (c *fixedClock) now() time.Time       { c.mu.Lock(); defer c.mu.Unlock(); return c.at }

func newDecayView() (*NetworkView, *fixedClock) {
	clock := &fixedClock{at: time.Now()}
	v := NewNetworkView()
	v.now = clock.now
	return v, clock
}

// TestRelayActivityDecay_OldDominanceLosesToFreshActivity is the ticket's
// headline: a relay that hosted the tag heavily a month ago (100
// observations) must rank below one serving it now (10 observations).
// 100 × 2^(-30/7) ≈ 5.1 — under ten fresh observations. Before the decay
// the raw counts said 100 > 10 forever.
func TestRelayActivityDecay_OldDominanceLosesToFreshActivity(t *testing.T) {
	v, clock := newDecayView()

	// Thirty days ago: the once-loud relay.
	past := clock.at.Add(-30 * 24 * time.Hour)
	v.now = func() time.Time { return past }
	for range 100 {
		v.RecordTagActivity("go", "r-stale")
	}

	// Now: the currently-active relay.
	v.now = clock.now
	for range 10 {
		v.RecordTagActivity("go", "r-fresh")
	}

	got := endpointIDsFromRelays(v.RelaysByTagActivity("go", 2))
	if len(got) != 2 || got[0] != "r-fresh" || got[1] != "r-stale" {
		t.Fatalf("expected fresh 10-count relay to outrank stale 100-count relay, got %v", got)
	}
}

// TestRelayActivityDecay_SeededAtlasAgesAcrossRestarts: a durable atlas row
// restores at its raw count stamped with the row's last_seen, so the read
// time's single decay is what ages it — a node whose atlas sat untouched for
// six half-lives ranks a 500-observation row (worth 500 × 2^-6 ≈ 7.8) below
// ten observations made yesterday. The restart must not launder an old row
// into fresh-looking weight, nor decay it twice.
func TestRelayActivityDecay_SeededAtlasAgesAcrossRestarts(t *testing.T) {
	v, clock := newDecayView()

	atlas := &fakeAtlas{rows: map[string]map[string]int{
		"go": {"r-seeded": 500},
	}}
	seedTime := clock.at.Add(-42 * 24 * time.Hour) // six half-lives
	v.SeedTagActivity(context.Background(), agedAtlas{atlas, seedTime.Unix()})

	for range 10 {
		v.RecordTagActivity("go", "r-newly-observed")
	}

	got := endpointIDsFromRelays(v.RelaysByTagActivity("go", 2))
	if len(got) != 2 || got[0] != "r-newly-observed" {
		t.Fatalf("expected 10 fresh observations to outrank a 6-half-life-old 500 row, got %v", got)
	}
}

// TestRelayActivityDecay_SeedDecaysExactlyOnce: the seed must restore the
// raw count with the row's stamp, not pre-decay it — otherwise the read's
// decay halves the age a second time and a row ages twice as fast as the
// half-life promises. 100 observations one half-life old are worth 50, not
// 25.
func TestRelayActivityDecay_SeedDecaysExactlyOnce(t *testing.T) {
	v, clock := newDecayView()

	atlas := &fakeAtlas{rows: map[string]map[string]int{
		"go": {"r-one-halflife": 100},
	}}
	seedTime := clock.at.Add(-RelayActivityHalfLife)
	v.SeedTagActivity(context.Background(), agedAtlas{atlas, seedTime.Unix()})

	// 40 fresh observations on another relay: the seeded row's decayed
	// worth is 50 (one halving), which must still outrank 40. Had the
	// seed pre-decayed too, the row would sit at 25 and lose.
	for range 40 {
		v.RecordTagActivity("go", "r-fresh-challenger")
	}

	got := endpointIDsFromRelays(v.RelaysByTagActivity("go", 2))
	if len(got) != 2 || got[0] != "r-one-halflife" {
		t.Fatalf("expected one-half-life-old 100 row (worth 50) to outrank 40 fresh, got %v", got)
	}
}

// TestRelayActivityDecay_SameSecondObservationsTie: observations recorded in
// the same second are the same instant for decay purposes, so equal counts
// stay an exact tie and the relay-ID tie-break decides — the integer-tie
// behavior the raw-count ranking always had. This is the regression pin for
// the float-dust failure: un-quantized ages differing by microseconds let
// recording order reorder relays the counts called equal, and a max-cut
// then dropped the wrong one.
func TestRelayActivityDecay_SameSecondObservationsTie(t *testing.T) {
	v, _ := newDecayView()

	// Record in deliberate non-lexical order: r-bbb first, r-aaa second.
	// Equal counts, microseconds apart — must tie, and the ID tie-break
	// must return aaa before bbb.
	for range 3 {
		v.RecordTagActivity("go", "r-bbb")
	}
	for range 3 {
		v.RecordTagActivity("go", "r-aaa")
	}

	got := endpointIDsFromRelays(v.RelaysByTagActivity("go", 1))
	if len(got) != 1 || got[0] != "r-aaa" {
		t.Fatalf("same-second equal counts must tie and break by ID, got %v", got)
	}
}

// agedAtlas serves a fakeAtlas's rows under a fixed last_seen stamp, so the
// seed's decay math has a controlled age without waiting on wall time.
type agedAtlas struct {
	*fakeAtlas
	lastSeen int64
}

func (a agedAtlas) ListTagActivity(ctx context.Context, kind string) ([]TagActivityEntry, error) {
	rows, err := a.fakeAtlas.ListTagActivity(ctx, kind)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].LastSeen = a.lastSeen
	}
	return rows, nil
}
