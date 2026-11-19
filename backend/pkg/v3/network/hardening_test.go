package network

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── protocol hardening (relays-as-trackers ticket 07) ────────────────────────

// TestBackfill_ForgedMarkerCannotPreventServing: a marker from a peer that
// has never completed a delivery stays a pending claim — the fetch stays
// tracked and the ids it named keep being wanted — and once the claimed
// ids actually arrive in the store, the claim promotes (the fetch is
// untracked, the delivery attributed). A forged marker's ids never
// arrive, so it cannot take the fetch out of the served set.
func TestBackfill_ForgedMarkerCannotPreventServing(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }
	clock := refNow
	b.now = func() time.Time { return clock }

	var attributed []string
	b.SetServedRecorder(func(peer string, ids []string) {
		attributed = append(attributed, peer)
	})

	// Our fetch for one unheld id, then the forger's marker on it.
	b.issueFetch([]string{"P"}, nil, nil)
	require.Len(t, published, 1)
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("forger")))

	// The fetch is STILL tracked: the marker alone did not untrack it.
	b.mu.Lock()
	_, stillTracked := b.fetches["h1"]
	claims := len(b.pendingClaims)
	b.mu.Unlock()
	assert.True(t, stillTracked, "a forged marker must not untrack the fetch")
	assert.Equal(t, 1, claims, "the forged claim pends for its ids")
	assert.Empty(t, attributed, "nothing attributed yet")

	// The claimed id never arrives; a sweep passes — the claim expires,
	// the fetch stays tracked, and the id is re-fetchable.
	clock = clock.Add(10 * time.Minute)
	b.sweep()
	b.mu.Lock()
	_, stillTracked = b.fetches["h1"]
	pending := len(b.pendingClaims)
	b.mu.Unlock()
	assert.True(t, stillTracked, "the expired claim leaves the fetch tracked")
	assert.Equal(t, 0, pending, "the expired claim is gone")

	// The honest case: the forger (now a real peer) delivers — the id
	// arrives in the store — and the NEXT marker claim promotes after the
	// delivery contributes.
	store.Put(Note{ID: "P", Author: contact("forger")})
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("forger")))
	b.sweep()
	assert.Equal(t, []string{"forger"}, attributed,
		"the delivery that actually contributed is the one attributed")
	b.mu.Lock()
	_, stillTracked = b.fetches["h1"]
	b.mu.Unlock()
	assert.False(t, stillTracked, "the contributed fetch is untracked")
}

// TestBackfill_ProvenMarkerIsHonoredImmediately: a peer that completed a
// delivery before is in the delivered set, and its marker untracks the
// fetch without waiting for a sweep.
func TestBackfill_ProvenMarkerIsHonoredImmediately(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }

	var attributed []string
	b.SetServedRecorder(func(peer string, ids []string) {
		attributed = append(attributed, peer)
	})

	// Seed the delivered set the way a completed delivery would have.
	b.mu.Lock()
	b.deliveredPeers["proven"] = struct{}{}
	b.mu.Unlock()

	b.issueFetch([]string{"P"}, nil, nil)
	require.Len(t, published, 1)
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("proven")))

	b.mu.Lock()
	_, stillTracked := b.fetches["h1"]
	b.mu.Unlock()
	assert.False(t, stillTracked, "a proven sender's marker is honored immediately")
	assert.Equal(t, []string{"proven"}, attributed)
}

// TestBackfill_ForgedHaveDoesNotSuppressReissue: a Have from an unknown
// peer names our tracked want's handle — the want still re-issues (the
// target stays pending) because the sender never delivered; the ids it
// named still enter the wanted set, where their content is verifiable.
func TestBackfill_ForgedHaveDoesNotSuppressReissue(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(n Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }

	// A tracked want on target t:w1.
	b.mu.Lock()
	b.wantTrackPublished["h1"] = wantTrack{target: "t:w1", publishedAt: b.now()}
	b.wantTargetPending["t:w1"] = struct{}{}
	b.mu.Unlock()

	// The forger's Have on our handle: the report-only counter counts it
	// (the panel says the want heard something), but the suppression
	// stays out of reach — the target stays pending and the want
	// re-issues on schedule.
	b.RecordHave(Have{Request: "h1", IDs: []string{"x"}}.ToNote(contact("forger")))

	b.mu.Lock()
	_, pending := b.wantTargetPending["t:w1"]
	_, answered := b.wantAnswered["h1"]
	_, wanted := b.wanted["x"]
	b.mu.Unlock()
	assert.True(t, pending, "the forged Have does not free the want for re-issue suppression")
	assert.True(t, answered, "the report-only counter counts the Have the want heard")
	assert.True(t, wanted, "the ids still enter the wanted set, verifiable content")

	// The proven peer's Have DOES suppress: the delivered set admits it.
	b.mu.Lock()
	b.deliveredPeers["proven"] = struct{}{}
	b.mu.Unlock()
	b.RecordHave(Have{Request: "h1", IDs: []string{"y"}}.ToNote(contact("proven")))
	b.mu.Lock()
	_, pending = b.wantTargetPending["t:w1"]
	b.mu.Unlock()
	assert.False(t, pending, "the proven peer's Have frees the want for its no-reissue rule")
}

// TestIntakeLimiter_BoundsFloods: one sender past its budget is dropped
// at the door, a fresh flood of identities grows the limiter only to its
// sender cap, and the window's expiry restores the budget.
func TestIntakeLimiter_BoundsFloods(t *testing.T) {
	l := NewIntakeLimiter(3, 2)
	clock := refNow
	l.now = func() time.Time { return clock }

	for i := 0; i < 3; i++ {
		assert.True(t, l.Allow("flood"), "the budget admits the first three")
	}
	assert.False(t, l.Allow("flood"), "the fourth event inside the window is dropped")

	// A second sender fits (its own budget), the third identity evicts
	// the least-recently-active one.
	assert.True(t, l.Allow("other"))
	clock = clock.Add(time.Minute + time.Second)
	assert.True(t, l.Allow("flood"), "the window's expiry restores the budget")
}

// TestBackfill_IntakeBudgetDropsFlood: the Have flood that costs nothing.
func TestBackfill_IntakeBudgetDropsFlood(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(n Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	flooded := 0
	for i := 0; i < BudgetIntakePerSenderMinute+5; i++ {
		b.coord.RecordReceived("have")
		if b.intake.Allow("flood") {
			flooded++
		}
	}
	assert.Equal(t, BudgetIntakePerSenderMinute, flooded,
		"the flood's budget is the per-sender cap, not the flood's size")
}

// TestParseWantList_ClampsOversizedSlices: the wire-shaped ceiling. An
// event claiming a thousand ids and a hundred authors parses to the
// budget's prefix, so no consumer downstream ever sees an unbounded slice.
func TestParseWantList_ClampsOversizedSlices(t *testing.T) {
	ids := make([]string, 0, BudgetWantIDsPerRequest+10)
	for i := 0; i < BudgetWantIDsPerRequest+10; i++ {
		ids = append(ids, strings.Repeat("a", 64))
	}
	authors := make([]string, 0, BudgetWantAuthorsPerRequest+10)
	for i := 0; i < BudgetWantAuthorsPerRequest+10; i++ {
		authors = append(authors, strings.Repeat("b", 64))
	}
	note := WantList{Handle: "h", IDs: ids, Authors: authors}.ToNote(contact("peer"))

	w, ok := ParseWantList(note)
	require.True(t, ok)
	assert.Len(t, w.IDs, BudgetWantIDsPerRequest, "the id ceiling clips the claim")
	assert.Len(t, w.Authors, BudgetWantAuthorsPerRequest, "the author ceiling clips the claim")
}

// TestFetchKey_IsHashed: the ledger's key material is fixed-length hashed,
// not the attacker-shaped raw concatenation.
func TestFetchKey_IsHashed(t *testing.T) {
	key := fetchKey(FetchRequest{From: "attacker", IDs: []string{strings.Repeat("x", 4096)}})
	assert.Len(t, key, 64, "the hashed key is a sha256 hex digest")
	assert.NotContains(t, key, "attacker", "the raw material does not ride in the key")
}
