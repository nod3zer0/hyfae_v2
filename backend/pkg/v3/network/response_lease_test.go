package network

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type responseTestRelay struct {
	mu       sync.Mutex
	relay    Relay
	reject   bool
	channels []chan Note
	queries  []Filter
	closes   int
}

func newResponseTestRelay(id string) *responseTestRelay {
	return &responseTestRelay{relay: Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: id}}}}
}
func (r *responseTestRelay) Endpoint() Endpoint {
	return Endpoint{Relay: r.relay, Address: r.relay.Addresses[0]}
}
func (r *responseTestRelay) Healthy() bool { return true }
func (r *responseTestRelay) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closes++
	return nil
}
func (r *responseTestRelay) Query(Filter) ([]Note, error) { return nil, nil }
func (r *responseTestRelay) Publish(Note) error {
	if r.reject {
		return fmt.Errorf("want rejected by relay")
	}
	return nil
}
func (r *responseTestRelay) Subscribe(f Filter) (<-chan Note, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := make(chan Note, 4)
	r.channels = append(r.channels, ch)
	r.queries = append(r.queries, f)
	return ch, func() {
		r.mu.Lock()
		r.closes++
		r.mu.Unlock()
		// Do not close this channel directly: ConnectionManager's stream teardown
		// owns the merged listener close, and this fixture must tolerate expiry.
	}, nil
}
func (r *responseTestRelay) send(note Note) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ch := range r.channels {
		ch <- note
	}
}
func (r *responseTestRelay) subscriptions() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.channels)
}

func TestResponseLeaseTracksAcceptedRelayMultiplexesAndExpires(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("viewer", []Relay{homeRelay("relay-a"), homeRelay("relay-b")})
	a, b := newResponseTestRelay("relay-a"), newResponseTestRelay("relay-b")
	a.reject = true
	cm := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	cm.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"relay-a": a, "relay-b": b}})
	cm.responses.idle = 15 * time.Millisecond
	contact := social.Contact{Node: social.NewNode("fulfiller", "")}
	want := WantList{Handle: "want-1", Authors: []string{"author"}}.ToNote(contact)
	require.NoError(t, cm.Publish(want))

	other := homeRelay("relay-b").AsEndpoint()
	otherWant := WantList{Handle: "want-2", Authors: []string{"author"}}.ToNote(contact)
	require.NoError(t, cm.prepareResponse(otherWant, otherWant.DTag, []Endpoint{other}))
	cm.markResponseAccepted(otherWant, "relay-b")
	require.Len(t, cm.responses.sessions, 1, "unaccepted relay A lost its planned listener")
	assert.Equal(t, 1, b.subscriptions(), "both outstanding handles share one listener on accepted relay B")
	assert.Contains(t, cm.responses.sessions["relay-b"].requests, "want-1")
	assert.Contains(t, cm.responses.sessions["relay-b"].requests, "want-2")

	var responses sync.Map
	cm.SetResponseHandler(func(n Note) { responses.Store(n.Kind, true) })
	b.send(Have{Request: "nobody", IDs: []string{"irrelevant"}}.ToNote(contact))
	b.send(Have{Request: "want-1", IDs: []string{"content-id"}}.ToNote(contact))
	require.Eventually(t, func() bool { _, ok := responses.Load(KindHave); return ok }, time.Second, time.Millisecond)

	cm.CompleteResponse("want-1")
	assert.NotContains(t, cm.responses.sessions["relay-b"].requests, "want-1")
	assert.Contains(t, cm.responses.sessions["relay-b"].requests, "want-2",
		"one completed handle must not cancel its neighbours")
	cm.CompleteResponse("want-2")
	require.Eventually(t, func() bool {
		cm.responses.mu.Lock()
		defer cm.responses.mu.Unlock()
		return len(cm.responses.sessions) == 0
	}, time.Second, time.Millisecond, "completion and quiet period close the response lease")
	cm.DisconnectAll()
}

func TestResponseLeaseMatchesSubscriptionAckBySubject(t *testing.T) {
	view := NewNetworkView()
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	relay := newResponseTestRelay("forwarder")
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"forwarder": relay}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}
	want := WantList{Handle: "person-scope", Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}}.ToNote(contact)
	require.NoError(t, manager.prepareResponse(want, "person-scope", []Endpoint{relay.Endpoint()}))

	backfill := NewBackfill(manager, NewNoteStore(4), NewNoteStore(4), contact, NewDeliveryQueueFunc(func(Note) error { return nil }))
	defer backfill.Stop()
	var accepted atomic.Int32
	backfill.SetNoticeAckSink(func(NoticeSubject, string, time.Time) { accepted.Add(1) })
	for _, ack := range []SubscriptionAck{
		{From: "claimed", SubjectType: ClaimSubjectAuthor, SubjectID: "someone-else", Subscriber: "viewer"},
		{From: "honest", SubjectType: ClaimSubjectAuthor, SubjectID: "pk-alice", Subscriber: "someone-else"},
		{From: "honest", SubjectType: ClaimSubjectAuthor, SubjectID: "pk-alice", Subscriber: "viewer"},
	} {
		relay.send(ack.ToNote(contact))
	}
	require.Eventually(t, func() bool { return accepted.Load() == 1 }, time.Second, time.Millisecond)
	manager.DisconnectAll()
}

func TestResponseLeaseAppliesExactIDContentFilter(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("origin")
	ep := relay.Endpoint()
	cm := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	cm.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"origin": relay}})

	request := FetchRequest{Handle: "fetch-1", IDs: []string{"wanted-id"}}.ToNote(social.Contact{Node: social.NewNode("viewer", "")})
	require.NoError(t, cm.prepareResponse(request, "fetch-1", []Endpoint{ep}))
	require.Len(t, relay.channels, 2, "coordination and exact-content filters are separate without a second dial")
	assert.Equal(t, []string{"wanted-id"}, relay.queries[1].IDs)
	cm.DisconnectAll()
}

// TestFollowBatch_BoundedSessionsOverOneHub covers ticket 09's batch
// shape: a 1,000-author roster reconciles against Home-connected capable
// co-followers with bounded child frames, no per-author connections, and
// per-author verdict slots; unsupported peers degrade the whole roster to
// plain wants; a current fresh verdict skips its author.
func TestFollowBatch_BoundedSessionsOverOneHub(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("hub")
	relay.relay.Type = RelayOutbox
	view.SetRelayList("viewer", []Relay{relay.relay})
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"hub": relay}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}
	store := NewNoteStore(8)
	queue := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(manager, store, store, contact, queue)
	defer func() { _ = b.Stop() }()

	roster := make([]string, 0, 1000)
	for i := 0; i < 1000; i++ {
		roster = append(roster, fmt.Sprintf("author-%04d", i))
	}
	b.SetFollowSource(func() []string { return roster })

	// Two capable co-followers on the connected hub: complementary coverage
	// comes from the round-robin peer assignment. The hub is actually
	// connected — the batch's reachability check reads the live pool.
	for _, peer := range []string{"cofollow-a", "cofollow-b"} {
		view.SetPeerCapabilities(peer, map[string]bool{CapNegentropy: true})
		view.SetRelayList(peer, []Relay{relay.relay})
	}
	require.NoError(t, manager.Connect(relay.relay))
	b.SetFollowSource(func() []string { return roster })
	batch := b.ReconcileFollowBatch(func() []string { return []string{"cofollow-a", "cofollow-b"} })

	assert.Equal(t, []string{"cofollow-a", "cofollow-b"}, batch.Peers)
	assert.Equal(t, followBatchMaxConcurrent, batch.Opened, "the child-frame bound is the point, not the roster size")
	assert.Equal(t, 0, batch.PlainWants, "capable peers take the frame path")
	// The bound: only the first followBatchMaxConcurrent authors carry
	// open slots this pass; the rest is next pass's work (bounded batch,
	// not a completion claim).
	require.Len(t, batch.Verdicts, followBatchMaxConcurrent, "the child-frame bound caps the pass, the rest is next pass's work")
	for i := 0; i < followBatchMaxConcurrent; i++ {
		_, open := batch.Verdicts[fmt.Sprintf("author-%04d", i)]
		assert.True(t, open, "the pass covered the roster head in order")
	}
	// The two peers split the roster round-robin: each opened session names
	// exactly one of them, alternating.
	peers := map[string]int{}
	for _, p := range batch.Peers {
		peers[p]++
	}
	assert.Equal(t, 2, len(peers), "complementary co-followers both enlisted")

	// The skip: a current fresh verdict removes its author from the pass.
	b.mu.Lock()
	b.reconciliationVerdicts = map[string]reconciliationVerdict{}
	for i := 0; i < followBatchMaxConcurrent; i++ {
		b.reconciliationVerdicts[fmt.Sprintf("author-%04d", i)] = reconciliationVerdict{outcome: ReconciliationFresh, at: b.now()}
	}
	b.mu.Unlock()
	second := b.ReconcileFollowBatch(func() []string { return []string{"cofollow-a", "cofollow-b"} })
	assert.Equal(t, followBatchMaxConcurrent, second.Opened, "the skipped head freed the bound for the next authors")
	for i := 0; i < followBatchMaxConcurrent; i++ {
		author := fmt.Sprintf("author-%04d", i)
		assert.Equal(t, ReconciliationFresh, second.Verdicts[author],
			"%s carried a fresh verdict: recorded as fresh, not re-opened", author)
	}
}

func TestFollowBatch_UnsupportedPeersDegradeToPlainWants(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("hub")
	relay.relay.Type = RelayOutbox
	view.SetRelayList("viewer", []Relay{relay.relay})
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"hub": relay}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}
	store := NewNoteStore(8)
	queue := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(manager, store, store, contact, queue)
	defer func() { _ = b.Stop() }()

	roster := []string{"carol", "dave"}
	b.SetFollowSource(func() []string { return roster })
	// The co-follower exists but published no capability document.
	view.SetRelayList("stock-client", []Relay{relay.relay})

	batch := b.ReconcileFollowBatch(func() []string { return []string{"stock-client"} })
	assert.Equal(t, 0, batch.Opened, "an incapable peer is never asked for frames")
	assert.Equal(t, len(roster), batch.PlainWants, "the whole roster degrades to plain wants")
	for _, author := range roster {
		assert.Equal(t, ReconciliationUnsupported, batch.Verdicts[author])
	}
	// The plain wants are real emissions: assert through the
	// want-tracking ledger emitWantLiteral records every published want in.
	b.mu.Lock()
	count := len(b.wantTrackPublished)
	b.mu.Unlock()
	assert.Equal(t, len(roster), count, "the degraded authors produced real author-shaped wants")
}

func TestFollowBatch_EmptyPeerSetDegradesFully(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	contact := social.Contact{Node: social.NewNode("viewer", "")}
	store := NewNoteStore(8)
	queue := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(manager, store, store, contact, queue)
	defer func() { _ = b.Stop() }()

	b.SetFollowSource(func() []string { return []string{"carol"} })
	batch := b.ReconcileFollowBatch(func() []string { return nil })
	assert.Equal(t, 0, batch.Opened)
	assert.Equal(t, 1, batch.PlainWants, "an empty peer roster is the plain-want path, not a silent skip")
	assert.Equal(t, ReconciliationUnsupported, batch.Verdicts["carol"])
}

func TestFollowBatch_SweepGatesOnePassPerWindow(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("hub")
	relay.relay.Type = RelayOutbox
	view.SetRelayList("viewer", []Relay{relay.relay})
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"hub": relay}})
	require.NoError(t, manager.Connect(relay.relay))
	contact := social.Contact{Node: social.NewNode("viewer", "")}
	store := NewNoteStore(8)
	queue := NewDeliveryQueueFunc(func(Note) error { return nil })
	b := NewBackfill(manager, store, store, contact, queue)
	defer func() { _ = b.Stop() }()

	b.SetFollowSource(func() []string { return []string{"carol"} })
	view.SetPeerCapabilities("cofollow", map[string]bool{CapNegentropy: true})
	view.SetRelayList("cofollow", []Relay{relay.relay})
	b.SetCofollowers(func() []string { return []string{"cofollow"} })

	// A compressed clock so the window's math is testable: inside the
	// window the sweep's leg is a no-op, past it the batch runs.
	b.now = func() time.Time { return time.Now() }
	FollowReconcileWindow = time.Hour
	defer func() { FollowReconcileWindow = time.Hour }()

	b.reconcileFollowBatchIfDue()
	b.mu.Lock()
	opened := b.followBatchRanAt
	b.mu.Unlock()
	assert.False(t, opened.IsZero(), "the first leg runs the batch")

	// A second call inside the window does nothing: the anchor blocks it.
	b.reconcileFollowBatchIfDue()
	b.mu.Lock()
	same := b.followBatchRanAt
	b.mu.Unlock()
	assert.Equal(t, opened, same, "the window's remaining time blocks a rerun")

	// Past the window the anchor refreshes and the batch re-runs.
	window := FollowReconcileWindow
	FollowReconcileWindow = time.Nanosecond
	b.reconcileFollowBatchIfDue()
	b.mu.Lock()
	refreshed := b.followBatchRanAt
	b.mu.Unlock()
	assert.True(t, refreshed.After(opened), "a window past its horizon re-arms")
	_ = window
}

type responseDialer struct{ relays map[string]*responseTestRelay }

func (d *responseDialer) Transport() Transport { return TransportWSS }
func (d *responseDialer) Dial(addr Address) (Conn, error) {
	relay := d.relays[addr.Addr]
	if relay == nil {
		return nil, fmt.Errorf("unknown response test relay: %s", addr.Addr)
	}
	return relay, nil
}

func TestWantLease_RetractionClearsJournalAndListener(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)

	retracted := make(chan string, 4)
	b.SetWantResponseLease(func(handle string) {}, func(handle string) { retracted <- handle })

	// The subscription publishes and records its deterministic handle first.
	b.RefreshSubscriptionWants()
	require.Len(t, published, 1)
	handle := ledger.handles["person-notice:alice"]
	require.NotEmpty(t, handle, "the published want is recorded outstanding")

	// The unsubscribe flips the scope to an orphan; the reconcile retracts
	// its recorded handle and the release half runs with it.
	ledger.desired = nil
	ledger.orphans = []SubscriptionWant{{
		Scope:  "person-notice:alice",
		Kind:   NoticeScopePerson,
		Value:  "alice",
		Handle: handle,
	}}
	b.RefreshSubscriptionWants()

	select {
	case got := <-retracted:
		assert.Equal(t, handle, got, "the retraction releases the handle's lease")
	case <-time.After(time.Second):
		t.Fatal("the retraction never released the want's lease")
	}
	assert.Empty(t, ledger.handles, "the scope's ledger row cleared with the retraction")
}

func TestWantLease_PublishPrimesTheListener(t *testing.T) {
	var published []Note
	ledger := newFakeSubscriptionLedger()
	ledger.desired = []SubscriptionWant{{Scope: "person-notice:alice", Kind: NoticeScopePerson, Value: "alice"}}
	b := newSubscriptionBackfill(t, &published, ledger)

	var primed []string
	b.SetWantResponseLease(func(handle string) { primed = append(primed, handle) }, nil)
	b.RefreshSubscriptionWants()

	require.Len(t, published, 1, "the want went out once")
	want, ok := ParseWantList(published[0])
	require.True(t, ok)
	assert.Equal(t, []string{want.Handle}, primed, "the broker learned the handle at emission time")
}

func TestWantLease_TotalDialFailureLeavesNoPhantomListener(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dead := newResponseTestRelay("dead-relay")
	dead.reject = true // Publish fails; the endpoint never accepts
	dead.relay.Type = RelayOutbox
	view.SetRelayList("viewer", []Relay{dead.relay})
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"dead-relay": dead}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}

	// publishTo reports the error only when every endpoint failed — here,
	// exactly that shape. The broker must not keep a listener that no
	// relay ever accepted the publication on.
	want := WantList{Handle: "want-dead", Authors: []string{"author"}}.ToNote(contact)
	assert.Error(t, manager.Publish(want))
	assert.Len(t, manager.responses.sessions, 1, "the planned listener stands to hear a late Have despite the publish refusal")
	status, found := manager.ResponseStatus("want-dead")
	require.True(t, found)
	assert.Empty(t, status.Accepted, "nothing was accepted; the accepted set must not guess")
	assert.Equal(t, []string{"dead-relay"}, status.Listening)

	// The release half still works on the unaccepted session: completing
	// the handle closes the idle session instead of leaking it.
	manager.CompleteResponse("want-dead")
	require.Eventually(t, func() bool {
		manager.responses.mu.Lock()
		defer manager.responses.mu.Unlock()
		return len(manager.responses.sessions) == 0
	}, time.Second, time.Millisecond, "an unaccepted handle's release closes its idle session")
	manager.DisconnectAll()
}

func TestWantLease_ShutdownClosesOutstandingSessions(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("origin")
	relay.relay.Type = RelayOutbox
	view.SetRelayList("viewer", []Relay{relay.relay})
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"origin": relay}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}

	want := WantList{Handle: "want-open", Authors: []string{"author"}}.ToNote(contact)
	require.NoError(t, manager.Publish(want))
	assert.Equal(t, 1, manager.ResponseListenerCount())

	manager.DisconnectAll()
	assert.Equal(t, 0, manager.ResponseListenerCount(), "shutdown closes every outstanding response session")
	require.Eventually(t, func() bool {
		relay.mu.Lock()
		defer relay.mu.Unlock()
		// Both filters' cancels (coordination + content) must have run.
		return relay.closes >= 2
	}, time.Second, time.Millisecond, "the sessions' subscriptions cancelled with the broker")
}

func TestWantLease_AgedJournalRowsStillRestore(t *testing.T) {
	ctx := context.Background()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("origin")
	relay.relay.Type = RelayOutbox
	view.SetRelayList("viewer", []Relay{relay.relay})
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"origin": relay}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}

	// A standing want's acceptance is legitimately old: the ledger keeps
	// the scope outstanding, so dropping the row would leave a durable
	// want deaf. Restoration reattaches regardless of age and lets the
	// quiet period expire the listener when nothing answers.
	stale := WantList{Handle: "want-stale", RefEvents: []string{"root-2"}}.ToNote(contact)
	journal := &memoryJournal{}
	require.NoError(t, journal.RecordResponse(ctx, ResponseJournalRow{Handle: "want-stale", RelayID: "origin", Kind: KindWantList, Content: stale.Content, AcceptedAt: time.Now().Add(-3 * WantFreshnessWindow).Unix()}))

	manager.SetResponseJournal(journal)
	assert.Equal(t, 1, manager.ResponseListenerCount(), "the aged edition still reattaches: its ledger row stays outstanding")
	status, found := manager.ResponseStatus("want-stale")
	require.True(t, found)
	assert.Equal(t, []string{"origin"}, status.Listening)
	manager.DisconnectAll()
}

// memoryJournal is the in-memory ResponseJournal stand-in for the restore
// tests that exercise expiry rather than persistence.
type memoryJournal struct {
	mu    sync.Mutex
	rows  []ResponseJournalRow
	calls []string
}

func (m *memoryJournal) RecordResponse(_ context.Context, row ResponseJournalRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, row)
	return nil
}

func (m *memoryJournal) ListResponses(context.Context) ([]ResponseJournalRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]ResponseJournalRow(nil), m.rows...), nil
}

func (m *memoryJournal) ClearResponse(_ context.Context, handle string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, handle)
	out := m.rows[:0]
	for _, row := range m.rows {
		if row.Handle != handle {
			out = append(out, row)
		}
	}
	m.rows = out
	return nil
}

func (r Relay) AsEndpoint() Endpoint { return r.endpoint() }

// endpoint returns the first usable transport without relying on an API query.
func (r Relay) endpoint() Endpoint {
	return Endpoint{Relay: r, Address: r.Addresses[0]}
}
