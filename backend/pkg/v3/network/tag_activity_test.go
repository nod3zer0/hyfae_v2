package network

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeAtlas is an in-memory TagActivityAtlas for the view's
// write-behind proof; the SQL store's own contract is pinned in
// repository/sql/tag_activity_test.go.
type fakeAtlas struct {
	rows  map[string]map[string]int // tag -> subject -> observations
	fail bool
}

func (f *fakeAtlas) RecordTagActivity(_ context.Context, e TagActivityEntry) error {
	if f.fail {
		return errors.New("store down")
	}
	if f.rows == nil {
		f.rows = map[string]map[string]int{}
	}
	bySubject := f.rows[e.Tag]
	if bySubject == nil {
		bySubject = map[string]int{}
		f.rows[e.Tag] = bySubject
	}
	bySubject[e.Subject] += e.Observations
	return nil
}

func (f *fakeAtlas) ListTagActivity(_ context.Context, kind string) ([]TagActivityEntry, error) {
	var out []TagActivityEntry
	for tag, bySubject := range f.rows {
		for subject, count := range bySubject {
			out = append(out, TagActivityEntry{Tag: tag, Subject: subject, Kind: kind, Observations: count})
		}
	}
	return out, nil
}

func (f *fakeAtlas) PruneTagActivity(context.Context, int64) error { return nil }

// TestView_TagActivitySurvivesRestart is network-resilience ticket 02's
// whole point, compressed into the view's two halves: observations
// accumulate in memory, a flush drains them into the atlas, and a
// fresh view seeded from the same atlas routes the tag exactly as the
// first one did — a restart forgets nothing the flush already wrote.
func TestView_TagActivitySurvivesRestart(t *testing.T) {
	first := NewNetworkView()
	first.RecordTagActivity("mycology", "relay-a")
	first.RecordTagActivity("mycology", "relay-a")
	first.RecordTagActivity("mycology", "relay-b")

	atlas := &fakeAtlas{}
	first.FlushTagActivity(context.Background(), atlas, time.Now())

	if got := len(first.tagActivityDeltas); got != 0 {
		t.Fatalf("flush left %d tags of deltas behind", got)
	}
	if atlas.rows["mycology"]["relay-a"] != 2 || atlas.rows["mycology"]["relay-b"] != 1 {
		t.Fatalf("atlas rows = %+v, want relay-a=2 and relay-b=1", atlas.rows)
	}

	// The restart: a fresh view, seeded, routes before any live
	// observation arrives.
	second := NewNetworkView()
	second.SeedTagActivity(context.Background(), atlas)
	relays := second.RelaysByTagActivity("mycology", 2)
	if len(relays) != 2 {
		t.Fatalf("seeded view offers %d relays, want 2", len(relays))
	}
	if relays[0].ID != "relay-a" {
		t.Fatalf("most active relay is %s, want relay-a (2 observations)", relays[0].ID)
	}
}

// TestView_FlushFailureKeepsDeltas: a store failure must not drop the
// evidence — the deltas stay for the next tick's retry, the
// lossy-only-inside-a-minute decision's other half.
func TestView_FlushFailureKeepsDeltas(t *testing.T) {
	v := NewNetworkView()
	v.RecordTagActivity("go", "relay-a")

	atlas := &fakeAtlas{fail: true}
	v.FlushTagActivity(context.Background(), atlas, time.Now())
	if v.tagActivityDeltas["go"]["relay-a"] != 1 {
		t.Fatal("failed flush dropped the delta")
	}

	// The store recovers: the next flush writes both the retried
	// delta and the newer one.
	atlas.fail = false
	v.RecordTagActivity("go", "relay-a")
	v.FlushTagActivity(context.Background(), atlas, time.Now())
	if atlas.rows["go"]["relay-a"] != 2 {
		t.Fatalf("atlas counted %d, want both observations after retry", atlas.rows["go"]["relay-a"])
	}
}

// TestView_NilAtlasIsNoOp: a host without the atlas keeps the
// pre-ticket behavior exactly — in-memory observation, no flush, no
// seed, no crash.
func TestView_NilAtlasIsNoOp(t *testing.T) {
	v := NewNetworkView()
	v.RecordTagActivity("go", "relay-a")
	v.FlushTagActivity(context.Background(), nil, time.Now())
	v.SeedTagActivity(context.Background(), nil)
	if relays := v.RelaysByTagActivity("go", 1); len(relays) != 1 {
		t.Fatal("in-memory observation itself changed with a nil atlas")
	}
	if v.tagActivityDeltas["go"]["relay-a"] != 1 {
		t.Fatal("nil-atlas flush disturbed the deltas")
	}
}
