package network

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectGaps_DanglingRefsAndAuthorCursor(t *testing.T) {
	store := NewNoteStore(8)
	// A reply we hold pointing at a parent P we do not have, seen on home-relay.
	store.Put(Note{
		ID: "r1", Author: contact("alice"), Timestamp: time.Unix(2000, 0),
		SeenOn: []string{"home-relay"}, ReplyTo: &NoteRef{ID: "P", Root: "P"},
	})
	// An older note by alice we do hold — sets her backfill cursor.
	store.Put(Note{ID: "a-old", Author: contact("alice"), Timestamp: time.Unix(1000, 0)})

	gaps := DetectGaps(store)
	require.NotEmpty(t, gaps)

	// The first gap collects referenced-but-missing ids with their thread-home hints.
	assert.Equal(t, []string{"P"}, gaps[0].IDs)
	assert.Contains(t, gaps[0].RelayHints, "home-relay")

	// A per-author cursor gap points at the oldest note we hold for that author.
	found := false
	for _, g := range gaps {
		if len(g.Authors) == 1 && g.Authors[0] == "alice" {
			found = true
			assert.Equal(t, time.Unix(1000, 0), g.Until)
		}
	}
	assert.True(t, found, "an author cursor gap is produced")
}

func TestDetectGaps_NoGapsWhenComplete(t *testing.T) {
	store := NewNoteStore(8)
	store.Put(Note{ID: "root", Author: contact("alice")})
	store.Put(Note{ID: "r1", Author: contact("bob"), ReplyTo: &NoteRef{ID: "root", Root: "root"}})

	gaps := DetectGaps(store)
	for _, g := range gaps {
		assert.Empty(t, g.IDs, "no dangling refs when every parent is held")
	}
}

func TestBackfill_Layer1FillsFromThreadHomeRelay(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := &fakeConn{queryNotes: []Note{{ID: "P", Author: contact("bob"), Content: "parent"}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	store.Put(Note{
		ID: "r1", Author: contact("alice"), Timestamp: time.Unix(2000, 0),
		SeenOn: []string{"home-relay"}, ReplyTo: &NoteRef{ID: "P", Root: "P"},
	})

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.sweep()

	assert.True(t, store.Has("P"), "missing parent fetched from its thread-home relay")
	assert.Empty(t, published, "no want-list needed once the relay served it")
}

func TestBackfill_Layer2FetchesKnownMissingIDWhenUnserved(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := &fakeConn{} // serves nothing
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	store.Put(Note{
		ID: "r1", Author: contact("alice"), Timestamp: time.Unix(2000, 0),
		SeenOn: []string{"home-relay"}, ReplyTo: &NoteRef{ID: "P", Root: "P"},
	})

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.Transports = []Transport{TransportWSS}
	b.sweep()

	require.False(t, store.Has("P"))
	require.Len(t, published, 1, "a fetch request is published for the still-missing known parent")
	fr, ok := ParseFetchRequest(published[0])
	require.True(t, ok, "a known-id gap is fetched directly, no discovery round")
	assert.Equal(t, []string{"P"}, fr.IDs)
	assert.Equal(t, []Transport{TransportWSS}, fr.Transports)
}

func TestBackfill_RecordHaveQueuesFetchForUnheldIDs(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	store.Put(Note{ID: "c1"}) // we already hold c1

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	// A peer announces it holds c1 (we have it) and c2 (we do not).
	b.RecordHave(Have{Request: "disc", IDs: []string{"c1", "c2"}}.ToNote(contact("peer")))
	b.sweep()

	require.Len(t, published, 1, "only the unheld announced id is fetched")
	fr, ok := ParseFetchRequest(published[0])
	require.True(t, ok)
	assert.Equal(t, []string{"c2"}, fr.IDs, "c1 is already held, only c2 is wanted")
}

func TestBackfill_RejectRetriesOnCompatibleTransport(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	handles := []string{"h1", "h2"}
	i := 0
	b.newHandle = func() string { h := handles[i]; i++; return h }

	// A fetch preferring yggdrasil.
	b.issueFetch([]string{"P"}, []Transport{TransportYggdrasil}, nil)
	require.Len(t, published, 1)
	fr0, ok := ParseFetchRequest(published[0])
	require.True(t, ok)
	assert.Equal(t, []Transport{TransportYggdrasil}, fr0.Transports)

	// A peer that can't carry yggdrasil but supports WSS rejects it.
	b.RecordReject(FetchReject{Request: "h1", Supported: []Transport{TransportWSS}}.ToNote(contact("peer")))

	require.Len(t, published, 2, "the fetch is re-issued over a supported transport")
	fr1, ok := ParseFetchRequest(published[1])
	require.True(t, ok)
	assert.Equal(t, []string{"P"}, fr1.IDs, "same ids, retried")
	assert.Equal(t, []Transport{TransportWSS}, fr1.Transports, "retried over the transport the peer supports")
}

func TestBackfill_RejectDropsWhenNoCompatibleTransportLeft(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }

	b.issueFetch([]string{"P"}, []Transport{TransportWSS}, nil)
	require.Len(t, published, 1)

	// The peer only supports WSS, which we already tried: nothing left to retry.
	b.RecordReject(FetchReject{Request: "h1", Supported: []Transport{TransportWSS}}.ToNote(contact("peer")))
	assert.Len(t, published, 1, "no retry when every supported transport is exhausted")
}

func TestBackfill_RequestRepliesPublishesDiscoveryWantList(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestReplies(Note{ID: "E", Kind: 1})

	require.Len(t, published, 1)
	w, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, []string{"E"}, w.RefEvents, "asks for notes referencing E")
	assert.Equal(t, []int{1}, w.Kinds)
}

func TestBackfill_RequestByIDPublishesAFetchAndMarksItPending(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	assert.False(t, b.IsPending("wanted-id"), "not pending before any request")
	b.RequestByID("wanted-id")
	assert.True(t, b.IsPending("wanted-id"), "pending immediately after RequestByID")

	require.Len(t, published, 1)
	fr, ok := ParseFetchRequest(published[0])
	require.True(t, ok)
	assert.Equal(t, []string{"wanted-id"}, fr.IDs)
}

func TestBackfill_RequestByIDIsANoOpWhenAlreadyHeld(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	store.Put(Note{ID: "already-held"})

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestByID("already-held")

	assert.Empty(t, published, "no fetch needed for content already held")
	assert.False(t, b.IsPending("already-held"))
}

func TestBackfill_IsPendingClearsOnceTheIDBecomesHeld(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestByID("wanted-id")
	require.True(t, b.IsPending("wanted-id"))

	store.Put(Note{ID: "wanted-id"})
	assert.False(t, b.IsPending("wanted-id"), "IsPending clears once the store holds it")
}

func TestBackfill_IsPendingExpiresAfterPendingTTLEvenIfNeverHeld(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.PendingTTL = time.Minute
	now := time.Unix(1000, 0)
	b.now = func() time.Time { return now }

	b.RequestByID("never-arrives")
	assert.True(t, b.IsPending("never-arrives"))

	now = now.Add(b.PendingTTL)
	assert.False(t, b.IsPending("never-arrives"), "a request that never resolves must age out, not stay pending forever")
}

func TestBackfill_PrunePendingDropsExpiredEntriesWithoutBeingQueried(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.PendingTTL = time.Minute
	now := time.Unix(1000, 0)
	b.now = func() time.Time { return now }

	b.RequestByID("never-arrives")
	now = now.Add(b.PendingTTL)
	b.prunePending()

	b.mu.Lock()
	_, stillTracked := b.pendingIDs["never-arrives"]
	b.mu.Unlock()
	assert.False(t, stillTracked, "prunePending must drop an expired entry even if IsPending is never called again")
}

func TestBackfill_StopWaitsForAnInFlightRequestProfile(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	dialer := &blockingDialer{transport: TransportWSS, release: make(chan struct{}), dialed: make(chan struct{})}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestProfile("alice", time.Time{})
	<-dialer.dialed // the goroutine has entered its (blocked) network call

	stopped := make(chan struct{})
	go func() {
		b.Stop()
		close(stopped)
	}()

	select {
	case <-stopped:
		t.Fatal("Stop returned before the in-flight RequestProfile goroutine finished")
	case <-time.After(50 * time.Millisecond):
	}

	close(dialer.release)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Stop never returned after the dial was unblocked")
	}
}

func TestBackfill_RequestProfileFetchesOlderHistoryAndTracksPending(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	conn := &fakeConn{queryNotes: []Note{{ID: "p1", Author: contact("alice"), Timestamp: time.Unix(100, 0)}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	assert.False(t, b.IsProfilePending("alice"))
	b.RequestProfile("alice", time.Time{})

	require.Eventually(t, func() bool {
		return store.Has("p1")
	}, time.Second, time.Millisecond, "profile history should be fetched into the store")
	require.Eventually(t, func() bool {
		return !b.IsProfilePending("alice")
	}, time.Second, time.Millisecond, "pending must clear once the goroutine finishes")
}

func TestGetHistoricalRelays_PrefersHintsAndOutboxSkipsTemp(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("alice", []Relay{relayA("alice-out", RelayOutbox)})
	// A temp relay registered in the view; history is not expected to live there.
	view.SetRelayList("owner", []Relay{{
		ID: "temp-relay", Addresses: []Address{{TransportWSS, "wss://temp"}}, Type: RelayTemp,
	}})
	r := NewRendezvous(view, "self", nil)

	eps := r.GetHistoricalRelays(Filter{
		Authors:    []string{"alice"},
		RelayHints: []string{"home", "temp-relay"},
	})
	ids := endpointIDs(eps)

	assert.Contains(t, ids, "home", "thread-home hint is used")
	assert.Contains(t, ids, "alice-out", "author outbox is used for archives")
	assert.NotContains(t, ids, "temp-relay", "temp relays are skipped for history")
}

func TestQuery_HistoricalModeRoutesThroughHints(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := &fakeConn{queryNotes: []Note{{ID: "P"}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	// Recent mode ignores RelayHints → nothing to query.
	recent, err := mgr.Query(Filter{RelayHints: []string{"home"}})
	require.NoError(t, err)
	assert.Empty(t, recent)

	// Historical mode routes to the hint relay and stamps provenance.
	hist, err := mgr.Query(Filter{RelayHints: []string{"home"}, Mode: QueryHistorical})
	require.NoError(t, err)
	require.Len(t, hist, 1)
	assert.Equal(t, "P", hist[0].ID)
	assert.Contains(t, hist[0].SeenOn, "home")
}

// TestBackfill_RecordHaveKicksAnEarlySweep pins the fast path
// (user-search ticket 01): a Have that actually contributes unheld
// ids triggers a fetch without waiting for the 2-minute tick --
// a name-search's answers are user-visible work. A Have contributing
// nothing (all ids already held) does not.
func TestBackfill_RecordHaveKicksAnEarlySweep(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	store.Put(Note{ID: "held"})

	// The early sweep runs on its own goroutine, so the recording
	// publish path must be mutex-guarded (the synchronous RecordHave
	// test above could get away without one; this one cannot).
	var mu sync.Mutex
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error {
		mu.Lock()
		defer mu.Unlock()
		published = append(published, n)
		return nil
	})
	countPublished := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(published)
	}
	b := NewBackfill(mgr, store, store, contact("self"), q)

	// A Have with only already-held ids: no early sweep fires.
	b.RecordHave(Have{Request: "disc-none", IDs: []string{"held"}}.ToNote(contact("peer")))
	assert.Never(t, func() bool { return countPublished() > 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"a Have adding nothing must not spawn a fetch")

	// A Have with an unheld id: the early sweep fetches it without
	// any tick.
	b.RecordHave(Have{Request: "disc-new", IDs: []string{"fresh"}}.ToNote(contact("peer")))
	assert.Eventually(t, func() bool { return countPublished() > 0 }, 2*time.Second, 10*time.Millisecond,
		"the unheld id must be fetched by the early sweep")
	mu.Lock()
	defer mu.Unlock()
	fr, ok := ParseFetchRequest(published[0])
	require.True(t, ok)
	assert.Equal(t, []string{"fresh"}, fr.IDs)
}

// TestBackfill_RecordMarkerAttributesOurFetches (ticket 05): a
// fulfillment marker naming one of our outstanding handles records a
// ledger row for the serving peer, and the fetch leaves the tracked set
// (a second marker on the same handle does not double-attribute). A
// marker for someone else's handle is ignored entirely.
func TestBackfill_RecordMarkerAttributesOurFetches(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }

	type serving struct {
		peer string
		ids  []string
	}
	var recorded []serving
	b.SetServedRecorder(func(peer string, ids []string) {
		recorded = append(recorded, serving{peer, ids})
	})

	// Our fetch for two unheld ids.
	b.issueFetch([]string{"P", "Q"}, nil, nil)
	require.Len(t, published, 1)

	// A marker on someone else's handle: nothing to attribute.
	b.RecordMarker(FulfillmentMarker{From: "peer", Request: "not-ours"}.ToNote(contact("peer")))
	require.Empty(t, recorded, "a marker for a foreign handle is not ours to attribute")

	// The peer's marker on our handle: one attribution, both ids.
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("peer")))
	require.Len(t, recorded, 1)
	assert.Equal(t, "peer", recorded[0].peer)
	assert.Equal(t, []string{"P", "Q"}, recorded[0].ids)

	// The fetch is gone from the tracked set: a repeat marker on the
	// same handle does not attribute again.
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("peer")))
	require.Len(t, recorded, 1, "a served handle is not attributed twice")
}

// TestBackfill_RecordMarkerClipsToUnheldIds (anti-gaming rule a, ticket
// 05): a marker on one of our fetch handles attributes only the ids we
// still LACKED when the marker arrived — a peer claiming credit for an
// id we already held (self-attributed filler, or a claim overlapping
// another peer's already-delivered volume) scores nothing for it.
func TestBackfill_RecordMarkerClipsToUnheldIds(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }

	type serving struct {
		peer string
		ids  []string
	}
	var recorded []serving
	b.SetServedRecorder(func(peer string, ids []string) {
		recorded = append(recorded, serving{peer, ids})
	})

	// We hold P already; the fetch asks for P and Q together.
	store.Put(Note{ID: "P", Kind: 1, Author: contact("author"), Content: "held", Raw: []byte("signed-P")})
	b.issueFetch([]string{"P", "Q"}, nil, nil)

	// The peer's marker names the whole request, but only Q was
	// genuinely new to us — the attribution is clipped to Q.
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("peer")))
	require.Len(t, recorded, 1)
	assert.Equal(t, []string{"Q"}, recorded[0].ids,
		"a marker claims only the ids we still lacked")
}

// TestBackfill_PaginateHoldsTheCursorSecond is relay-robustness ticket 02:
// the author-gap wire cursor is inclusive at whole-second precision, so a
// note the author published in the cursor's OWN second rides the page back
// at any engine's precision — the unfollow gate caught exactly this
// crossing the closed edge. paginate must deliver only strictly older.
func TestBackfill_PaginateHoldsTheCursorSecond(t *testing.T) {
	cursor := time.Unix(1_700_000_000, 0)

	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	conn := &fakeConn{queryNotes: []Note{
		{ID: "same-second", Author: contact("alice"), Timestamp: cursor},                    // the cursor's own second: must NOT arrive
		{ID: "newer-second", Author: contact("alice"), Timestamp: cursor.Add(time.Second)},  // newer still: out of range, must NOT arrive
		{ID: "older", Author: contact("alice"), Timestamp: cursor.Add(-5 * time.Second)},    // genuinely older: must arrive
	}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	// The store holds one note from alice AT the cursor second — the
	// oldest known, i.e. what DetectGaps would build the cursor from.
	store := NewNoteStore(8)
	store.Put(Note{ID: "cursor-note", Author: contact("alice"), Timestamp: cursor})

	b := NewBackfill(mgr, store, store, contact("self"), NewDeliveryQueueFunc(func(Note) error { return nil }))
	b.paginate(Gap{Authors: []string{"alice"}, Until: cursor})

	if !store.Has("older") {
		t.Fatal("the genuinely older note was not delivered — the boundary filter cut too deep")
	}
	if store.Has("same-second") {
		t.Fatal("a note from the cursor's own second crossed the author-gap page")
	}
	if store.Has("newer-second") {
		t.Fatal("a note newer than the cursor crossed the author-gap page")
	}
}
