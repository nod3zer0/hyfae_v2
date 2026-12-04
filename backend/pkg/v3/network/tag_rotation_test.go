package network

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The tags plane's maintenance turn (subscription-liveness ticket 06): the
// tags REQ is a standing replay at stand time, so material that reaches a
// selected relay after the subscription stood is invisible to it forever.
// rotateTagFreshness gives every pinned tag a bounded direct read per turn —
// the same fair-turn shape the author rotation gives the follow roster.

func tagRotationHarness(t *testing.T, tags []string) (*Backfill, *seedDialer) {
	manager, dialer, _ := seedSetup(t)
	store := NewNoteStore(len(tags) + 1)
	b := NewBackfill(manager, store, store, social.Contact{Node: social.NewNode("self", "")}, nil)
	b.SetTagSource(func() []string { return tags })
	b.SweepInterval = defaultBackfillSweepInterval
	b.now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	return b, dialer
}

func TestTagRotation_AllStaleTagsVisitedOneFairTurn(t *testing.T) {
	tags := make([]string, 100)
	for i := range tags {
		tags[i] = fmt.Sprintf("tag-%03d", i)
	}
	b, dialer := tagRotationHarness(t, tags)
	// A pinned tag whose newest held note is stale gets asked. Seed a
	// stale representative for the first ten so the day-zero tags and
	// the stale ones both exercise the loop.
	for i := range 10 {
		b.sink.Put(Note{ID: fmt.Sprintf("stale-%03d", i), Kind: KindTextNote,
			Timestamp: b.now().Add(-2 * time.Hour),
			Author:    social.Contact{Node: social.NewNode("author", "")},
			Tags:      []string{tags[i]}})
	}
	// Thirteen sweeps: 13×8 = 104 visits over 100 tags — the whole pin
	// set is covered with four revisits, and the cursor sits 4 in (the
	// same bounded-overlap shape the author rotation's split produces).
	for range 13 {
		b.rotateTagFreshness()
	}
	assert.Equal(t, 4, b.tagCursor, "13×8 visits over 100 tags land the cursor 4 in — full coverage, bounded overlap")
	assert.Positive(t, totalDialCalls(dialer), "stale and day-zero tags each get a bounded direct read")
	// The maintenance role's own concurrency budget (the spec's "start
	// with 1–2 concurrent queries") caps each read round at two dialled
	// seeds — the rest of the fallback fleet waits for the next round,
	// which is why per-seed counts stay small no matter the roster.
	assert.LessOrEqual(t, totalDialCalls(dialer), 2*13, "each turn spends at most the maintenance budget's two concurrent reads")
}

func TestTagRotation_FreshTagSkipsItsTurn(t *testing.T) {
	b, dialer := tagRotationHarness(t, []string{"fresh-tag", "stale-tag"})
	b.sink.Put(Note{ID: "fresh-note", Kind: KindTextNote, Timestamp: b.now(),
		Author: social.Contact{Node: social.NewNode("author", "")},
		Tags:   []string{"fresh-tag"}})
	b.rotateTagFreshness()
	require.True(t, b.store.Has("fresh-note"))
	// Only the stale (day-zero) tag gets its ask; the fresh one skips.
	// The maintenance budget admits two of the fallback fleet per read
	// round (the spec's 1–2 concurrent queries), so one tag's round
	// dials exactly two seeds.
	assert.Equal(t, 2, totalDialCalls(dialer),
		"one tag's bounded read at the maintenance budget's two concurrent seeds — the fresh tag's turn is skipped")
}

func TestTagRotation_FetchedTaggedNotesLandInTheStore(t *testing.T) {
	b, dialer := tagRotationHarness(t, []string{"golang"})
	late := Note{ID: "late-arrival", Kind: KindTextNote, Timestamp: b.now().Add(-30 * time.Minute),
		Author: social.Contact{Node: social.NewNode("stranger", "")},
		Tags:   []string{"golang"}}
	for _, conn := range dialer.conns {
		conn.notes = []Note{late}
	}
	b.rotateTagFreshness()
	require.True(t, b.store.Has("late-arrival"),
		"the tag turn's direct read lands material the standing tags REQ can never replay")
	assert.Empty(t, b.wantTrackPublished, "tag maintenance uses direct relay reads, not open-want editions")
}

func TestTagRotation_RosterShrinkRestartsFromTop(t *testing.T) {
	b, dialer := tagRotationHarness(t, []string{"one", "two", "three"})
	shrunk := []string{"one"}
	b.tagSource = func() []string { return shrunk }
	b.tagCursor = 2 // past the shrunken roster's end
	b.rotateTagFreshness()
	assert.Equal(t, 0, b.tagCursor, "a shrunken pin list restarts the rotation from the top instead of wrapping forever")
	assert.Positive(t, totalDialCalls(dialer))
}

func TestTagRotation_NilSourceKeepsTheLegOff(t *testing.T) {
	manager, dialer, _ := seedSetup(t)
	b := NewBackfill(manager, NewNoteStore(1), nil, social.Contact{Node: social.NewNode("self", "")}, nil)
	b.now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	b.rotateTagFreshness()
	assert.Equal(t, 0, totalDialCalls(dialer), "nil tag source: no tag leg, the pre-feature shape")
}
