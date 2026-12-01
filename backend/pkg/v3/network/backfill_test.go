package network

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSavedArticles is a SavedArticleSource test double: saved is the
// library snapshot ListSavedArticles returns; revisions is the live
// held-revision state HasRevision checks, settable independently so a
// test can simulate a revision arriving between sweeps without
// re-saving the article.
type fakeSavedArticles struct {
	saved     []SavedArticle
	revisions map[[2]string]bool
}

func (f *fakeSavedArticles) ListSavedArticles(context.Context) ([]SavedArticle, error) {
	return f.saved, nil
}

func (f *fakeSavedArticles) HasRevision(_ context.Context, author, dTag string) (bool, error) {
	return f.revisions[[2]string{author, dTag}], nil
}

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

	// A fetch preferring the direct-peer transport.
	b.issueFetch([]string{"P"}, []Transport{TransportP2P}, nil)
	require.Len(t, published, 1)
	fr0, ok := ParseFetchRequest(published[0])
	require.True(t, ok)
	assert.Equal(t, []Transport{TransportP2P}, fr0.Transports)

	// A peer that can't carry the direct-peer transport but supports WSS rejects it.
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

func TestBackfill_RequestContentSearchPublishesKindAwareWants(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestContentSearch("  lichen network  ", KindTextNote, 7)
	b.RequestContentSearch("lichen network", KindWikiRevision, 9)
	require.Len(t, published, 2)
	for i, want := range []struct {
		kind  int
		limit int
	}{{KindTextNote, 7}, {KindWikiRevision, 9}} {
		w, ok := ParseWantList(published[i])
		require.True(t, ok)
		assert.Equal(t, "lichen network", w.Query)
		assert.Equal(t, []int{want.kind}, w.Kinds)
		assert.Equal(t, want.limit, w.Limit)
		assert.NotEmpty(t, w.Handle)
	}

	// Invalid or empty inputs cannot become a public want-list.
	b.RequestContentSearch("   ", KindTextNote, 7)
	b.RequestContentSearch("lichen", 0, 7)
	b.RequestContentSearch("lichen", 1111, 7)
	assert.Len(t, published, 2)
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
	assert.Equal(t, []int{1, 1111}, w.Kinds)
}

// TestBackfill_ClosedWantRetractsOnceSatisfied is relays-as-trackers
// ticket 12's retraction rule, closed-want half: once every id a closed
// want named is held, the next sweep supersedes it with a Retracted
// marker at the same Handle/d-tag, so a late-arriving fulfiller reading
// the relay's stored copy does not waste effort answering a stale claim.
func TestBackfill_ClosedWantRetractsOnceSatisfied(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := &fakeConn{} // serves nothing on Query; satisfaction comes from the store directly
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.emitWant(WantList{Handle: "closed-1", IDs: []string{"n1", "n2"}})
	require.Len(t, published, 1, "the want itself is published")

	// Not yet satisfied: only one of the two named ids is held.
	store.Put(Note{ID: "n1", Author: contact("alice")})
	b.retractSatisfiedWants()
	assert.Len(t, published, 1, "no retraction while an id is still missing")

	// Satisfied: both ids now held.
	store.Put(Note{ID: "n2", Author: contact("bob")})
	b.retractSatisfiedWants()
	require.Len(t, published, 2, "a retraction is published once every named id is held")

	w, ok := ParseWantList(published[1])
	require.True(t, ok, "a retraction is itself a valid, parseable want-list")
	assert.True(t, w.Retracted)
	assert.Equal(t, "closed-1", w.Handle)
	assert.Equal(t, published[0].DTag, published[1].DTag, "the retraction supersedes the original at the same d-tag")

	// Idempotent: the want is no longer tracked, so a further sweep does not
	// re-retract it.
	b.retractSatisfiedWants()
	assert.Len(t, published, 2, "a satisfied want retracts exactly once")
}

// TestBackfill_OpenWantNeverRetracts is the retraction rule's open-want
// half: a want with no specific IDs (RequestReplies' RefEvents shape is
// the production example) has no satisfied state and is never
// retracted, however many Haves answer it or however much time passes.
func TestBackfill_OpenWantNeverRetracts(t *testing.T) {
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
	require.False(t, w.closed(), "RequestReplies emits an open (RefEvents) want, by construction")

	// Replies arrive and land in the store — the content the want was
	// asking about is now fully "answered" in spirit — but an open want
	// has no satisfied state to detect, so nothing retracts it: different
	// peers may still hold further replies this node has not seen yet.
	store.Put(Note{ID: "reply-1", Author: contact("peer-a"), ReplyTo: &NoteRef{ID: "E"}})
	store.Put(Note{ID: "reply-2", Author: contact("peer-b"), ReplyTo: &NoteRef{ID: "E"}})

	b.retractSatisfiedWants()
	assert.Len(t, published, 1, "an open want is never retracted, however much content answering it arrives")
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

func TestBackfill_RequestProfilePublishesAuthorWantList(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	published := make(chan Note, 1)
	q := NewDeliveryQueueFunc(func(n Note) error {
		published <- n
		return nil
	})
	b := NewBackfill(mgr, store, store, contact("self"), q)
	defer b.Stop()

	until := time.Unix(1700000000, 0)
	b.RequestProfile("alice", until)

	select {
	case note := <-published:
		want, ok := ParseWantList(note)
		require.True(t, ok)
		assert.Equal(t, []string{"alice"}, want.Authors)
		assert.Equal(t, until, want.Until)
	case <-time.After(time.Second):
		t.Fatal("profile request must publish a peer discovery want as well as asking relays")
	}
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

// TestBackfill_RecordMarkerAttributesOurFetches (ticket 05, hardened by
// ticket 07): a proven sender's marker naming one of our outstanding
// handles records a ledger row for the serving peer and untracks the
// fetch (a second marker does not double-attribute); a marker for
// someone else's handle is ignored; an UNPROVEN sender's marker stays a
// pending claim until its ids arrive (the forged-marker case lives in
// hardening_test.go).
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
	// The sender is proven (it completed a delivery before).
	b.mu.Lock()
	b.deliveredPeers["peer"] = struct{}{}
	b.mu.Unlock()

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
	// The sender is proven (it completed a delivery before), so its
	// marker is honored immediately (relays-as-trackers ticket 07).
	b.mu.Lock()
	b.deliveredPeers["peer"] = struct{}{}
	b.mu.Unlock()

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
		{ID: "same-second", Author: contact("alice"), Timestamp: cursor},                   // the cursor's own second: must NOT arrive
		{ID: "newer-second", Author: contact("alice"), Timestamp: cursor.Add(time.Second)}, // newer still: out of range, must NOT arrive
		{ID: "older", Author: contact("alice"), Timestamp: cursor.Add(-5 * time.Second)},   // genuinely older: must arrive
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

// TestBackfill_SavedArticleGapProducesClosedWant is relays-as-trackers
// ticket 19: a saved wiki article with no local revision yet is chased
// by the proactive sweep via a closed d-tag want, not left to a cold
// on-read widen.
func TestBackfill_SavedArticleGapProducesClosedWant(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.SetSavedArticles(&fakeSavedArticles{
		saved: []SavedArticle{{AuthorPubkey: "alice", DTag: "my-article", HasRevision: false}},
	})

	b.fillSavedArticleGaps()
	require.Len(t, published, 1, "a saved article with no local revision produces exactly one want")

	w, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, "my-article", w.DTag)
	assert.Equal(t, []string{"alice"}, w.Authors)
	assert.True(t, w.closed(), "a d-tag want is closed — it names one address, not a filter")

	// A second sweep does not re-ask: the want is already tracked as
	// outstanding, matching "gate on real need," not unconditional
	// re-asking.
	b.fillSavedArticleGaps()
	assert.Len(t, published, 1, "an already-outstanding d-tag want is not re-published every sweep")
}

// TestBackfill_SavedArticleWithRevisionNotReasked is ticket 19's other
// half: a saved article this node already holds a revision for is never
// asked for, mirroring widenThinArticle's own "zero local revisions"
// trigger condition.
func TestBackfill_SavedArticleWithRevisionNotReasked(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.SetSavedArticles(&fakeSavedArticles{
		saved: []SavedArticle{{AuthorPubkey: "alice", DTag: "already-held", HasRevision: true}},
	})

	b.fillSavedArticleGaps()
	assert.Empty(t, published, "a saved article already holding a revision is not asked for")
}

// TestBackfill_SavedArticleWantRetractsOnceRevisionArrives closes the
// loop: once the wiki module's own store reports the revision held,
// retractSatisfiedWants supersedes the d-tag want the same way it does a
// closed IDs want — the satisfaction check routes through
// SavedArticleSource.HasRevision, not Backfill's own ContentSource,
// since revisions never land there.
func TestBackfill_SavedArticleWantRetractsOnceRevisionArrives(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	articles := &fakeSavedArticles{
		saved:     []SavedArticle{{AuthorPubkey: "alice", DTag: "my-article", HasRevision: false}},
		revisions: map[[2]string]bool{},
	}
	b.SetSavedArticles(articles)

	b.fillSavedArticleGaps()
	require.Len(t, published, 1)

	// Not yet satisfied: the wiki store still reports no revision.
	b.retractSatisfiedWants()
	assert.Len(t, published, 1, "no retraction while the revision is still unheld")

	// The revision lands in the wiki module's own store (not
	// Backfill's ContentSource — that's the whole point of this seam).
	articles.revisions[[2]string{"alice", "my-article"}] = true
	b.retractSatisfiedWants()
	require.Len(t, published, 2, "a retraction is published once the wiki store holds the revision")

	w, ok := ParseWantList(published[1])
	require.True(t, ok)
	assert.True(t, w.Retracted)
}

// TestBackfill_RequestProfileFiresReadyNotifierOnlyWhenNewContentArrives
// is relays-as-trackers ticket 21's completion signal: the notifier
// fires once the goroutine actually turns up content this node did not
// already hold, never merely because the goroutine finished.
func TestBackfill_RequestProfileFiresReadyNotifierOnlyWhenNewContentArrives(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	conn := &fakeConn{queryNotes: []Note{{ID: "p1", Author: contact("alice"), Timestamp: time.Unix(100, 0)}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	var mu sync.Mutex
	var fired []string
	b.SetProfileReadyNotifier(func(pubkey string, _ time.Time) {
		mu.Lock()
		fired = append(fired, pubkey)
		mu.Unlock()
	})

	b.RequestProfile("alice", time.Time{})

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(fired) == 1
	}, time.Second, time.Millisecond, "the notifier should fire exactly once new content lands")
	mu.Lock()
	assert.Equal(t, []string{"alice"}, fired)
	mu.Unlock()

	// A second request that turns up nothing new (empty query results)
	// must not fire again.
	emptyConn := &fakeConn{}
	mgr2 := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr2.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: emptyConn})
	b2 := NewBackfill(mgr2, store, store, contact("self"), q)
	var fired2 bool
	b2.SetProfileReadyNotifier(func(string, time.Time) { fired2 = true })
	b2.RequestProfile("alice", time.Time{})
	require.Eventually(t, func() bool { return !b2.IsProfilePending("alice") }, time.Second, time.Millisecond)
	assert.False(t, fired2, "no notification when nothing new was found (alice's one post is already held)")
}

// TestBackfill_RequestRepliesFiresReadyNotifierOnceReplyCountRises is
// ticket 21's thread-completion signal: RequestReplies' want has no
// satisfied state of its own (it's open, per ticket 12), so the
// notifier only fires when checkRepliesReady (run from sweep) observes
// the reply count actually rise past the baseline taken at request
// time.
func TestBackfill_RequestRepliesFiresReadyNotifierOnceReplyCountRises(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	var fired []string
	b.SetRepliesReadyNotifier(func(parentID string, _ time.Time) {
		fired = append(fired, parentID)
	})

	b.RequestReplies(Note{ID: "E", Kind: 1})
	assert.True(t, b.IsRepliesPending("E"))

	// Not yet satisfied: no reply has landed.
	b.checkRepliesReady()
	assert.Empty(t, fired, "no notification before any reply arrives")
	assert.True(t, b.IsRepliesPending("E"))

	// A reply lands.
	store.Put(Note{ID: "r1", Author: contact("alice"), ReplyTo: &NoteRef{ID: "E", Root: "E"}})
	b.checkRepliesReady()
	require.Equal(t, []string{"E"}, fired, "the notifier fires once the reply count rises")
	assert.False(t, b.IsRepliesPending("E"), "satisfied asks stop being tracked as pending")

	// A further sweep does not re-fire for the same, now-untracked ask.
	store.Put(Note{ID: "r2", Author: contact("bob"), ReplyTo: &NoteRef{ID: "E", Root: "E"}})
	b.checkRepliesReady()
	assert.Equal(t, []string{"E"}, fired, "a resolved ask fires its notification exactly once")
}

// The exact root request's bounded wait observes new held replies itself;
// a two-minute periodic sweep cannot satisfy the 30-second UI contract.
func TestBackfill_RequestRepliesNotifiesWithinContentWait(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	defer b.Stop()

	store.Put(Note{ID: "held", Author: contact("alice"), ReplyTo: &NoteRef{ID: "root", Root: "root"}})
	ready := make(chan string, 1)
	b.SetRepliesReadyNotifierWithQuery(func(queryID, parentID string, _ time.Time) {
		ready <- queryID + ":" + parentID
	})
	status := b.RequestReplies(Note{ID: "root", Kind: KindTextNote})
	require.True(t, status.Pending)
	store.Put(Note{ID: "new", Author: contact("bob"), ReplyTo: &NoteRef{ID: "root", Root: "root"}})

	select {
	case got := <-ready:
		require.Equal(t, status.QueryID+":root", got)
	case <-time.After(time.Second):
		t.Fatal("new held reply did not resolve the root request without a sweep")
	}
}

// TestBackfill_RequestRepliesPendingTimesOutSilently is the open-want
// completion signal's negative case: a reply ask that never resolves
// ages out via PendingTTL like every other on-demand request, and
// because a timeout is not a completion, it never fires the notifier.
func TestBackfill_RequestRepliesPendingTimesOutSilently(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.PendingTTL = time.Minute
	now := time.Unix(1000, 0)
	b.now = func() time.Time { return now }

	fired := false
	b.SetRepliesReadyNotifier(func(string, time.Time) { fired = true })

	b.RequestReplies(Note{ID: "E", Kind: 1})
	assert.True(t, b.IsRepliesPending("E"))

	now = now.Add(b.PendingTTL)
	assert.False(t, b.IsRepliesPending("E"), "a reply ask that never resolves must age out")
	b.checkRepliesReady()
	assert.False(t, fired, "a timeout is not a completion and must never fire the notifier")
}

// TestBackfill_PendingReportsOnDemandReplies confirms a RequestReplies
// ask shows up in the same diagnostics readout OnDemandIDs/
// OnDemandProfiles already use (ticket 21 — this is the data the
// standing-requests screen, ticket 14, is built to display).
func TestBackfill_PendingReportsOnDemandReplies(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)

	b.RequestReplies(Note{ID: "E", Kind: 1})

	readout := b.Pending()
	require.Len(t, readout.OnDemandReplies, 1)
	assert.Equal(t, "E", readout.OnDemandReplies[0].ID)
}

// TestBackfill_WantOutcomesMeasuresSilenceCost pins media-webrtc ticket
// 11's report-only measurement: a want that hears a Have counts as
// answered, one that ages past the horizon silent counts as a dead end
// with its wait charged, and an emission replacing an unanswered want
// for the same target counts as a re-issue. Nothing here may change
// what the protocol does — the counters are the whole deliverable.
func TestBackfill_WantOutcomesMeasuresSilenceCost(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)

	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.PendingTTL = time.Minute

	clock := time.Now()
	b.now = func() time.Time { return clock }

	handleOf := func(i int) string {
		w, ok := ParseWantList(published[i])
		require.True(t, ok, "published note %d is a want", i)
		return w.Handle
	}

	// Two emissions for the same missing target: the second is a
	// re-issue by the measurement's own rule (previous want unanswered).
	b.emitWantLiteral(WantList{IDs: []string{"missing-1"}})
	b.emitWantLiteral(WantList{IDs: []string{"missing-1"}})
	// A third want that a peer answers.
	b.emitWantLiteral(WantList{IDs: []string{"held-1"}})
	require.Len(t, published, 3)
	answeredHandle := handleOf(2)

	out := b.Pending()
	assert.Equal(t, 3, out.WantOutcomes.Published)
	assert.Equal(t, 0, out.WantOutcomes.Answered)
	assert.Equal(t, 1, out.WantOutcomes.Reissued, "second emission for the same target is a re-issue")
	assert.Equal(t, 0, out.WantOutcomes.DeadEnd)

	// A peer's Have names the third want's handle: it is answered —
	// silence broken, even though we already hold the id it offers.
	b.RecordHave(Have{From: "peer", Request: answeredHandle, IDs: []string{"held-1"}}.ToNote(contact("peer")))
	out = b.Pending()
	assert.Equal(t, 1, out.WantOutcomes.Answered)

	// The horizon passes with the first two wants unheard: both are
	// dead ends, each charged the full TTL of waiting.
	clock = clock.Add(2 * time.Minute)
	b.prunePending()
	out = b.Pending()
	assert.Equal(t, 3, out.WantOutcomes.Published, "cumulative published survives the prune")
	assert.Equal(t, 2, out.WantOutcomes.DeadEnd, "both unanswered emissions are dead ends")
	assert.Equal(t, 240, out.WantOutcomes.DeadEndWaitSeconds, "two dead ends burned the full TTL each (2 × 120s)")
	assert.Equal(t, 1, out.WantOutcomes.Answered, "the answered want is not a dead end")

	// Report-only, verified structurally: the dead ends changed no
	// protocol state — the still-missing id can be wanted again and
	// the counter still counts. Reissued stays at 1: the horizon
	// charged the dead ends and freed their target (prunePending's own
	// contract), so the fresh emission for missing-1 is a first want,
	// not a re-issue. (The number here used to say 2 — the leaky shape
	// where a dead want left its target marked pending forever.)
	b.emitWantLiteral(WantList{IDs: []string{"missing-1"}})
	out = b.Pending()
	assert.Equal(t, 1, out.WantOutcomes.Reissued, "the target freed at the horizon, so the fresh emission is not a re-issue")
}
