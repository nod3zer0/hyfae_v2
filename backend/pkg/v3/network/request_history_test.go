package network

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRequestHistory struct {
	mu            sync.Mutex
	rows          []CompletedRequest
	lastRetention int
	lastLimit     int
	listFn        func(context.Context, int) ([]CompletedRequest, error)
}

func (f *fakeRequestHistory) RecordRequestSatisfaction(
	_ context.Context,
	entry CompletedRequest,
	retention int,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows = append(f.rows, entry)
	f.lastRetention = retention
	return nil
}

func (f *fakeRequestHistory) ListRequestHistory(ctx context.Context, limit int) ([]CompletedRequest, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastLimit = limit
	if f.listFn != nil {
		return f.listFn(ctx, limit)
	}
	return append([]CompletedRequest(nil), f.rows...), nil
}

func (f *fakeRequestHistory) snapshot() []CompletedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]CompletedRequest(nil), f.rows...)
}

func historyBackfill(store *NoteStore) (*Backfill, *fakeRequestHistory) {
	b := NewBackfill(nil, store, store, contact("self"), NewDeliveryQueueFunc(func(Note) error { return nil }))
	history := &fakeRequestHistory{}
	b.SetRequestHistory(history)
	return b, history
}

func TestBackfill_RequestHistoryRecordsEverySatisfiedKind(t *testing.T) {
	store := NewNoteStore(32)
	b, history := historyBackfill(store)
	started := time.Unix(1000, 0).UTC()
	finished := time.Unix(1100, 0).UTC()
	b.now = func() time.Time { return started }

	// On-demand id: the ordinary polling read observes newly held content and
	// converts the pending map entry into a completion.
	b.pendingIDs["post-id"] = started
	store.Put(Note{ID: "post-id"})
	b.now = func() time.Time { return finished }
	assert.False(t, b.IsPending("post-id"))

	// Open reply discovery: only a count above its request-time baseline counts
	// as satisfaction. No notifier is required for the history write.
	b.now = func() time.Time { return started }
	b.RequestReplies(Note{ID: "thread-id", Kind: KindTextNote})
	store.Put(Note{
		ID: "reply-id", Author: contact("alice"), Kind: KindTextNote,
		ReplyTo: &NoteRef{ID: "thread-id", Root: "thread-id"},
	})
	b.now = func() time.Time { return finished }
	b.checkRepliesReady()

	// Automatic Have -> wanted tracking: something arriving by another ingest
	// path satisfies the wait before the next sweep drains the set.
	b.now = func() time.Time { return started }
	b.wanted["wanted-id"] = started
	store.Put(Note{ID: "wanted-id"})
	b.now = func() time.Time { return finished }
	b.fetchWanted()

	// Saved-article closed wants carry their d-tag rather than an unknown
	// future revision id through the same completion ledger.
	b.now = func() time.Time { return started }
	b.emitWant(WantList{Handle: "saved-handle", Authors: []string{"alice"}, DTag: "article-id"})
	b.SetSavedArticles(&fakeSavedArticles{revisions: map[[2]string]bool{{"alice", "article-id"}: true}})
	b.now = func() time.Time { return finished }
	b.retractSatisfiedWants()

	rows := history.snapshot()
	require.Len(t, rows, 4)
	assert.Equal(t, []string{RequestKindID, RequestKindReplies, RequestKindWantedID, RequestKindSavedArticle}, []string{
		rows[0].Kind, rows[1].Kind, rows[2].Kind, rows[3].Kind,
	})
	assert.Equal(t, []string{"post-id", "thread-id", "wanted-id", "article-id"}, []string{
		rows[0].ID, rows[1].ID, rows[2].ID, rows[3].ID,
	})
	for _, row := range rows {
		assert.True(t, row.RequestedAt.Equal(started), "requested timestamp for %s", row.ID)
		assert.True(t, row.SatisfiedAt.Equal(finished), "satisfied timestamp for %s", row.ID)
	}
	assert.Equal(t, RequestHistoryRetention, history.lastRetention)
	assert.Empty(t, b.pendingIDs)
	assert.Empty(t, b.pendingReplies)
	assert.Empty(t, b.wanted)
	assert.Empty(t, b.closedWants)

	// A closed id want records each target rather than silently losing all but
	// the one id the compact pending readout used to display.
	b.emitWant(WantList{Handle: "ids-handle", IDs: []string{"first-id", "second-id"}})
	store.Put(Note{ID: "first-id"})
	store.Put(Note{ID: "second-id"})
	b.retractSatisfiedWants()
	rows = history.snapshot()
	require.Len(t, rows, 6)
	assert.Equal(t, "first-id", rows[4].ID)
	assert.Equal(t, "second-id", rows[5].ID)
	assert.Equal(t, RequestKindWantedID, rows[4].Kind)
}

func TestBackfill_RequestHistorySweepCompletesWithoutIsPendingPoll(t *testing.T) {
	store := NewNoteStore(8)
	b, history := historyBackfill(store)
	b.RequestByID("delivered-by-ingest")
	store.Put(Note{ID: "delivered-by-ingest"})

	b.checkIDsReady()

	rows := history.snapshot()
	require.Len(t, rows, 1)
	assert.Equal(t, "delivered-by-ingest", rows[0].ID)
	assert.Empty(t, b.pendingIDs)
}

func TestBackfill_PendingCarriesSubscriptionWantLedger(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)
	defer func() { _ = b.Stop() }()

	// Before the reconcile the scope is desired but unpublished: the
	// readout shows the pending state (empty handle).
	pending := b.Pending()
	require.Len(t, pending.SubscriptionWants, 1)
	assert.Equal(t, "person-notice:alice", pending.SubscriptionWants[0].Scope)
	assert.Empty(t, pending.SubscriptionWants[0].Handle, "unpublished = the visible pending state")

	// After the reconcile the handle is recorded: the readout shows the
	// outstanding edition and its publish age.
	b.RefreshSubscriptionWants()
	pending = b.Pending()
	require.Len(t, pending.SubscriptionWants, 1)
	assert.NotEmpty(t, pending.SubscriptionWants[0].Handle, "published = the outstanding edition's handle")
	assert.Positive(t, pending.SubscriptionWants[0].UpdatedAt, "the publish age is the renegotiation anchor")

	// A Backfill with no ledger wired keeps the rows empty, not nil-panicked.
	bare := NewBackfill(NewConnectionManager(NewRendezvous(NewNetworkView(), "self", nil), NewNetworkView()),
		NewNoteStore(8), NewNoteStore(8), contact("self"), NewDeliveryQueueFunc(func(Note) error { return nil }))
	defer func() { _ = bare.Stop() }()
	assert.Empty(t, bare.Pending().SubscriptionWants)
}

func TestBackfill_RequestHistoryProfileRequiresNewContent(t *testing.T) {
	newProfileBackfill := func(notes []Note) (*Backfill, *fakeRequestHistory) {
		view := NewNetworkView()
		view.SetTransportUsable(TransportWSS, true)
		outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
		conn := &fakeConn{queryNotes: notes}
		mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
		mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})
		store := NewNoteStore(8)
		b := NewBackfill(mgr, store, store, contact("self"), NewDeliveryQueueFunc(func(Note) error { return nil }))
		history := &fakeRequestHistory{}
		b.SetRequestHistory(history)
		return b, history
	}

	b, history := newProfileBackfill([]Note{{ID: "new-post", Author: contact("alice"), Timestamp: time.Unix(100, 0)}})
	b.RequestProfile("alice", time.Time{})
	b.wg.Wait()
	rows := history.snapshot()
	require.Len(t, rows, 1)
	assert.Equal(t, RequestKindProfile, rows[0].Kind)
	assert.Equal(t, "alice", rows[0].ID)
	assert.False(t, rows[0].RequestedAt.IsZero())
	assert.False(t, rows[0].SatisfiedAt.IsZero())

	empty, emptyHistory := newProfileBackfill(nil)
	empty.RequestProfile("nobody", time.Time{})
	empty.wg.Wait()
	assert.Empty(t, emptyHistory.snapshot(), "finishing a walk without new content is not satisfaction")
}

func TestBackfill_RequestHistoryExcludesCancellationAndTimeout(t *testing.T) {
	store := NewNoteStore(8)
	b, history := historyBackfill(store)
	b.RequestByID("cancelled")
	b.CancelOnDemandID("cancelled")
	b.RequestByID("timed-out")
	b.now = func() time.Time { return time.Now().Add(2 * b.PendingTTL) }
	b.prunePending()

	assert.Empty(t, history.snapshot())
	assert.Empty(t, b.pendingIDs)
}

func TestBackfill_PendingHistoryReadIsBoundedAndLiveRowsSurviveFailure(t *testing.T) {
	store := NewNoteStore(8)
	b, history := historyBackfill(store)
	b.pendingIDs["still-pending"] = time.Unix(100, 0)
	history.rows = []CompletedRequest{{
		ID: "done", Kind: RequestKindID,
		RequestedAt: time.Unix(100, 0), SatisfiedAt: time.Unix(200, 0),
	}}

	pending := b.PendingContext(context.Background())
	require.Len(t, pending.OnDemandIDs, 1)
	require.Len(t, pending.History, 1)
	assert.Equal(t, "done", pending.History[0].ID)
	assert.Equal(t, history.lastLimit, RequestHistoryRetention)

	history.listFn = func(context.Context, int) ([]CompletedRequest, error) {
		return nil, assert.AnError
	}
	pending = b.PendingContext(context.Background())
	assert.Empty(t, pending.History)
	require.Len(t, pending.OnDemandIDs, 1, "history I/O must not erase live pending state")
}

func TestNetState_SnapshotReadsHistoryThroughPendingDataSource(t *testing.T) {
	b, history := historyBackfill(NewNoteStore(8))
	history.rows = []CompletedRequest{{
		ID: "article", Kind: RequestKindSavedArticle,
		RequestedAt: time.Unix(100, 0).UTC(), SatisfiedAt: time.Unix(200, 0).UTC(),
	}}
	state := NewNetState(nil, nil)
	state.SetBackfill(b)

	snapshot := state.Snapshot(context.Background())
	require.Len(t, snapshot.Reading.Pending.History, 1)
	assert.Equal(t, history.rows[0], snapshot.Reading.Pending.History[0])
}
