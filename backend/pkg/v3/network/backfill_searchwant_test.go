package network

// The standing-queries ticket's ledger tests: a user-initiated search want
// becomes a visible, cancelable row; a Have records who answered; a cancel
// retracts on the wire and drops the row.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSearchWant_TrackedAndAnswered pins the ledger's core half: a
// RequestContentSearch emission becomes a Pending row carrying the query,
// and a Have answering that handle records WHICH peer answered — the
// "who responded" evidence the row exists to show.
func TestSearchWant_TrackedAndAnswered(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestContentSearch("lichen network", KindTextNote, 7)
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)
	require.NotEmpty(t, want.Handle)

	pending := b.Pending()
	require.Len(t, pending.SearchWants, 1, "the user-initiated query want is a visible standing row")
	row := pending.SearchWants[0]
	assert.Equal(t, want.Handle, row.Handle)
	assert.Equal(t, "lichen network", row.Query)
	assert.Equal(t, []int{KindTextNote}, row.Kinds)
	assert.Equal(t, 0, row.ResponderCount, "nothing answered yet")
	assert.Zero(t, row.HaveCount)

	// A peer answers the handle. The Have reaches RecordHave the way a
	// real coordination session delivers it — parsed from a signed-shape
	// note authored by the responder.
	have := Have{Request: want.Handle, IDs: []string{"held-1"}}.ToNote(contact("peer-a"))
	b.RecordHave(have)

	pending = b.Pending()
	require.Len(t, pending.SearchWants, 1)
	row = pending.SearchWants[0]
	assert.Equal(t, 1, row.ResponderCount, "the Have recorded which peer answered")
	require.Len(t, row.Responders, 1)
	assert.Equal(t, "peer-a", row.Responders[0])
	assert.Equal(t, 1, row.HaveCount)

	// A second Have from the same peer: the responder count stays one
	// distinct peer, the Have count counts events.
	b.RecordHave(Have{Request: want.Handle, IDs: []string{"held-2"}}.ToNote(contact("peer-a")))
	pending = b.Pending()
	assert.Equal(t, 1, pending.SearchWants[0].ResponderCount)
	assert.Equal(t, 2, pending.SearchWants[0].HaveCount)

	// Automatic emissions never enter the ledger: a sweep-shaped kindless
	// tag want and a RefEvents want are not cancelable rows.
	b.emitWant(WantList{Tags: []string{"lichen"}})
	b.emitWant(WantList{RefEvents: []string{"E"}})
	assert.Len(t, b.Pending().SearchWants, 1, "only user-initiated search shapes are standing rows")
}

// TestSearchWant_TagSearchTracked pins RequestTagSearch's half: a
// tags-over-search-kind want is a standing row; an automatic kindless tag
// want is not.
func TestSearchWant_TagSearchTracked(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestTagSearch([]string{"mycology"}, KindTextNote, 5)
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)

	pending := b.Pending()
	require.Len(t, pending.SearchWants, 1)
	assert.Equal(t, want.Handle, pending.SearchWants[0].Handle)
	assert.Equal(t, []string{"mycology"}, pending.SearchWants[0].Tags)
	assert.Equal(t, []int{KindTextNote}, pending.SearchWants[0].Kinds)
}

func TestSearchWant_KindSearchCarriesCalendarKind(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestKind(31923, 50)
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, []int{31923}, want.Kinds)
	assert.Empty(t, want.Tags)
	assert.Empty(t, want.Query)
	assert.Equal(t, 50, want.Limit)
}

func TestSearchWant_CoordinateAndFollowerTargets(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestCoordinate("31923:organizer:board:night", 1)
	b.RequestFollowers("self")
	require.Len(t, published, 2)
	coordinate, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, []int{31923}, coordinate.Kinds)
	assert.Equal(t, []string{"organizer"}, coordinate.Authors)
	assert.Equal(t, "board:night", coordinate.DTag)
	followers, ok := ParseWantList(published[1])
	require.True(t, ok)
	assert.Equal(t, []int{KindFollowList}, followers.Kinds)
	assert.Equal(t, []string{"self"}, followers.RefPubkeys)
}

func TestBackfill_FollowerRefreshRidesOrdinarySweep(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.SetFollowerSource(func() string { return "self" })

	b.sweep()
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, []int{KindFollowList}, want.Kinds)
	assert.Equal(t, []string{"self"}, want.RefPubkeys)
}

// TestSearchWant_Cancel is the cancel half: RetractSearchWant removes the
// row and the emitted want carries Retracted — and parses back, because
// the retraction shape (Handle + Retracted, no other constraint) is valid
// on Retracted alone. Only the matching query cancels.
func TestSearchWant_Cancel(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestContentSearch("lichen network", KindTextNote, 7)
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)
	handle := want.Handle

	// A wrong query does not retract: a stale screen must not cancel a
	// different want that came to sit at the same handle.
	b.RetractSearchWant(handle, "different query")
	assert.Len(t, b.Pending().SearchWants, 1, "a mismatched query cancels nothing")
	assert.Len(t, published, 1)

	b.RetractSearchWant(handle, "lichen network")
	assert.Empty(t, b.Pending().SearchWants, "the cancelled row leaves the readout")

	require.Len(t, published, 2)
	retraction, ok := ParseWantList(published[1])
	require.True(t, ok, "an open-search-want retraction parses back — valid on Retracted alone")
	assert.True(t, retraction.Retracted)
	assert.Equal(t, handle, retraction.Handle)
	assert.Empty(t, retraction.Query, "a retraction carries no other constraint")
	assert.Equal(t, published[0].DTag, published[1].DTag, "the retraction supersedes the original at the same d-tag")

	// Cancelling again is a no-op, not a second wire emission.
	b.RetractSearchWant(handle, "lichen network")
	assert.Len(t, published, 2)
}

// TestSearchWant_ExpiresWithPendingTTL pins the lifecycle's exit: a want
// past PendingTTL leaves the readout — the same aging-out every other
// want gets, with no history row (a timeout is not a satisfaction).
func TestSearchWant_ExpiresWithPendingTTL(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	defer b.Stop()

	base := time.Unix(1700000000, 0)
	b.now = func() time.Time { return base }
	b.RequestContentSearch("lichen", KindTextNote, 7)
	require.Len(t, b.Pending().SearchWants, 1)

	b.now = func() time.Time { return base.Add(b.PendingTTL + time.Second) }
	b.prunePending()
	assert.Empty(t, b.Pending().SearchWants, "an aged-out want is no longer a standing row")
}

// TestSearchWant_NameSearchTracked pins the user-search ledger fix
// (2026-12-09): the people ask rides RequestNameSearch, so the want
// enters the same standing ledger every other user-initiated ask uses —
// the responder count, the have count and the handle the cancel keys
// on all come alive for the profile-name shape too. Before this fix the
// rendezvous op enqueued the want outside emitWant and the asker's row
// read "No answers yet / Nothing gathered yet" forever.
func TestSearchWant_NameSearchTracked(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	handle := b.RequestNameSearch("wasmtest", 0)
	require.NotEmpty(t, handle, "the op returns the handle the caller keys status on")
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, handle, want.Handle, "the returned handle is the emitted want's handle")
	assert.Equal(t, "wasmtest", want.Query)
	assert.Equal(t, []int{0}, want.Kinds, "the name want pins the profile-metadata kind")

	row := b.SearchWants()
	require.Len(t, row, 1, "the people ask is a visible standing row")
	assert.Equal(t, handle, row[0].Handle)
	assert.Equal(t, "wasmtest", row[0].Query)
	assert.Equal(t, []int{0}, row[0].Kinds)

	// The answerer's Have records the responder, exactly as for content.
	b.RecordHave(Have{Request: handle, IDs: []string{"k0-1"}, Authors: []string{"author-1"}}.ToNote(contact("peer-a")))
	row = b.SearchWants()
	require.Len(t, row, 1)
	assert.Equal(t, 1, row[0].ResponderCount, "the Have recorded which peer answered the people ask")
	assert.Equal(t, 1, row[0].HaveCount)

	// An empty query is refused, not emitted silently.
	before := len(published)
	assert.Empty(t, b.RequestNameSearch("   ", 0))
	assert.Len(t, published, before, "a blank name ask emits nothing")
}

// TestSearchWant_AnsweredNotifierFiresOnFirstResponder pins the
// search-answer notification's backend half (2026-12-09): the hook fires
// exactly once per (handle, responder) pair — the crossing from nobody
// to somebody is the bell moment — and repeats from the same peer and
// counts from further peers stay hook-silent (the count is the row's
// business, not the bell's). The query text rides the callback so the
// notification's title can name the ask.
func TestSearchWant_AnsweredNotifierFiresOnFirstResponder(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	type answer struct{ handle, query, peer string }
	var fires []answer
	// Single-threaded: RecordHave is called synchronously from this
	// test's goroutine, so the callback's append needs no lock.
	b.SetSearchWantAnsweredNotifier(func(handle, query, pubkey string) {
		fires = append(fires, answer{handle, query, pubkey})
	})

	b.RequestContentSearch("lichen network", KindTextNote, 7)
	require.Len(t, published, 1)
	want, ok := ParseWantList(published[0])
	require.True(t, ok)

	// Peer A's first Have: the bell fires once, carrying the query.
	b.RecordHave(Have{Request: want.Handle, IDs: []string{"held-1"}}.ToNote(contact("peer-a")))
	require.Len(t, fires, 1)
	assert.Equal(t, want.Handle, fires[0].handle)
	assert.Equal(t, "lichen network", fires[0].query)
	assert.Equal(t, "peer-a", fires[0].peer)

	// Peer A again: the count moves, the bell does not.
	fires = nil
	b.RecordHave(Have{Request: want.Handle, IDs: []string{"held-2"}}.ToNote(contact("peer-a")))
	assert.Empty(t, fires, "a repeat Have from the same peer is not a second answer")

	// Peer B's first Have: a new crossing, the bell fires for it.
	b.RecordHave(Have{Request: want.Handle, IDs: []string{"held-3"}}.ToNote(contact("peer-b")))
	require.Len(t, fires, 1)
	assert.Equal(t, "peer-b", fires[0].peer)
}

// TestSearchWant_AnsweredNotifierSilentForAutomatic pins the ledger's
// boundary: an automatic want (kindless tag shape) never enters
// searchWants, so its Haves never ring the bell — the notification is
// for the user's own asks, not the sweep's background traffic.
func TestSearchWant_AnsweredNotifierSilentForAutomatic(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	var fires int
	b.SetSearchWantAnsweredNotifier(func(handle, query, pubkey string) { fires++ })

	// An automatic kindless tag want.
	b.emitWant(WantList{Tags: []string{"lichen"}})
	require.Len(t, published, 1)
	auto, ok := ParseWantList(published[0])
	require.True(t, ok)
	require.Empty(t, b.Pending().SearchWants, "the automatic want is not a standing row")

	b.RecordHave(Have{Request: auto.Handle, IDs: []string{"held-1"}}.ToNote(contact("peer-a")))
	assert.Zero(t, fires, "an automatic want's answer never rings the bell")
}
