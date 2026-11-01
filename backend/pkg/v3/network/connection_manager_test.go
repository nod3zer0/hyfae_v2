package network

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── fakes ───────────────────────────────────────────────────────────────────

type fakeConn struct {
	ep         Endpoint
	mu         sync.Mutex // guards published against concurrent async delivery
	published  []Note
	publishErr error
	closeCount int

	// read-path scripting
	queryNotes []Note    // notes returned by Query
	queryErr   error     // error returned by Query
	subCh      chan Note // stream returned by Subscribe (created on demand)
	subErr     error     // error returned by Subscribe
	queries    []Filter  // every filter Query served, in order
}

func (c *fakeConn) Endpoint() Endpoint { return c.ep }

// Close counts under mu: a fake conn can stand for the connection several
// concurrent dials raced for, and `dial` closes every loser.
func (c *fakeConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeCount++
	return nil
}
func (c *fakeConn) Publish(note Note) error {
	if c.publishErr != nil {
		return c.publishErr
	}
	c.mu.Lock()
	c.published = append(c.published, note)
	c.mu.Unlock()
	return nil
}

// publishedSnapshot returns a copy of the notes published so far, safe to read
// while a background goroutine may still be publishing.
func (c *fakeConn) publishedSnapshot() []Note {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Note(nil), c.published...)
}

// queries records the filter of every Query this conn served, so a test can
// assert where a read was AIMED and not only what came back — the difference
// between "the hint was stored" and "the hint changed the query"
// (relays-as-trackers ticket 02). Recorded under mu: Query runs concurrently
// across a plan's endpoints (fanOutEndpoints), like Subscribe.
func (c *fakeConn) Query(f Filter) ([]Note, error) {
	c.mu.Lock()
	c.queries = append(c.queries, f)
	c.mu.Unlock()
	return c.queryNotes, c.queryErr
}

// queriesSnapshot is queries taken under mu, for an assertion that may run
// while a background sweep is still querying.
func (c *fakeConn) queriesSnapshot() []Filter {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Filter(nil), c.queries...)
}

// Subscribe's lazy channel is created under mu: one fakeConn stands in for the
// connection every endpoint of a plan reaches, and Subscribe runs concurrently
// across those endpoints (fanOutEndpoints), so an unsynchronised first-write
// would let two of them build separate channels and quietly strand one leg's
// notes.
func (c *fakeConn) Subscribe(_ Filter) (<-chan Note, func(), error) {
	if c.subErr != nil {
		return nil, nil, c.subErr
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.subCh == nil {
		c.subCh = make(chan Note, 8)
	}
	return c.subCh, func() {}, nil
}

type fakeDialer struct {
	transport Transport
	conn      *fakeConn
	dialErr   error
	dialCount atomic.Int32
}

func (d *fakeDialer) Transport() Transport { return d.transport }
func (d *fakeDialer) Dial(_ Address) (Conn, error) {
	d.dialCount.Add(1)
	if d.dialErr != nil {
		return nil, d.dialErr
	}
	return d.conn, nil
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// outboxRelay creates a relay of type RelayOutbox and registers it as owner's
// relay list in view. Returns the created Relay.
func outboxRelay(view *NetworkView, owner, relayID, addr string) Relay {
	r := Relay{
		ID:        relayID,
		Addresses: []Address{{Transport: TransportWSS, Addr: addr}},
		Type:      RelayOutbox,
	}
	view.SetRelayList(owner, []Relay{r})
	return r
}

// inboxRelay registers relayID as an inbox relay for pubkey.
func inboxRelay(view *NetworkView, pubkey, relayID, addr string) Relay {
	r := Relay{
		ID:        relayID,
		Addresses: []Address{{Transport: TransportWSS, Addr: addr}},
		Type:      RelayInbox,
	}
	view.SetRelayList(pubkey, []Relay{r})
	return r
}

// newSetup wires up a ConnectionManager with one WSS dialer and one outbox relay
// for self. It returns the manager, the fake dialer, and the fake conn.
func newSetup(t *testing.T) (*ConnectionManager, *fakeDialer, *fakeConn) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	conn := &fakeConn{}
	dialer := &fakeDialer{transport: TransportWSS, conn: conn}

	outboxRelay(view, "self", "relay-1", "wss://r1.test")

	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	conn.ep = Endpoint{
		Relay:   Relay{ID: "relay-1"},
		Address: Address{Transport: TransportWSS, Addr: "wss://r1.test"},
	}
	return mgr, dialer, conn
}

func makeNote() Note {
	return Note{ID: "note-1", Content: "hello"}
}

// ─── Publish ─────────────────────────────────────────────────────────────────

func TestPublish_SucceedsOnSingleRelay(t *testing.T) {
	mgr, _, conn := newSetup(t)

	err := mgr.Publish(makeNote())
	require.NoError(t, err)
	assert.Len(t, conn.published, 1)
	assert.Equal(t, "note-1", conn.published[0].ID)
}

func TestPublish_FansOutToMultipleRelays(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	conn1 := &fakeConn{ep: Endpoint{Relay: Relay{ID: "r1"}}}
	conn2 := &fakeConn{ep: Endpoint{Relay: Relay{ID: "r2"}}}

	callCount := 0
	var dialedAddrs []string
	d := &fakeDialer{transport: TransportWSS}
	// override with a closure-based dialer
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&multiConnDialer{
		transport: TransportWSS,
		conns:     []*fakeConn{conn1, conn2},
		onDial: func(addr string) {
			callCount++
			dialedAddrs = append(dialedAddrs, addr)
		},
	})
	_ = d

	// owner's outbox: r1; alice's inbox: r2
	view.SetRelayList("self", []Relay{
		{ID: "r1", Addresses: []Address{{TransportWSS, "wss://r1.test"}}, Type: RelayOutbox},
	})
	view.SetRelayList("alice", []Relay{
		{ID: "r2", Addresses: []Address{{TransportWSS, "wss://r2.test"}}, Type: RelayInbox},
	})

	note := Note{ID: "note-1", Mentions: []string{"alice"}}
	err := mgr.Publish(note)
	require.NoError(t, err)
	assert.Equal(t, 2, callCount, "should dial both relays")
	assert.Len(t, conn1.published, 1)
	assert.Len(t, conn2.published, 1)
	_ = dialedAddrs
}

func TestPublish_SkipsFailedDialContinuesToNext(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	goodConn := &fakeConn{}
	call := 0
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&multiConnDialer{
		transport: TransportWSS,
		conns:     []*fakeConn{nil, goodConn}, // first dial returns error
		dialErrs:  []error{errors.New("refused"), nil},
	})

	view.SetRelayList("self", []Relay{
		{ID: "r1", Addresses: []Address{{TransportWSS, "wss://r1.test"}}, Type: RelayOutbox},
	})
	view.SetRelayList("alice", []Relay{
		{ID: "r2", Addresses: []Address{{TransportWSS, "wss://r2.test"}}, Type: RelayInbox},
	})
	_ = call

	note := Note{ID: "note-1", Mentions: []string{"alice"}}
	err := mgr.Publish(note)
	require.NoError(t, err)
	assert.Len(t, goodConn.published, 1, "note should be sent on the relay that did not fail")
}

func TestPublish_FailsWhenAllRelaysFail(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{
		transport: TransportWSS,
		dialErr:   errors.New("all dead"),
	})

	err := mgr.Publish(makeNote())
	require.Error(t, err)
	assert.ErrorContains(t, err, "all dead")
}

func TestPublish_FailsWhenPublishErrorOnAllRelays(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	conn := &fakeConn{publishErr: errors.New("write timeout")}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	err := mgr.Publish(makeNote())
	require.Error(t, err)
	assert.ErrorContains(t, err, "write timeout")
}

func TestPublish_NoEndpointsFallsBackToBootstrapRelays(t *testing.T) {
	// Owner has no relay list, no pins, no followers → Rendezvous
	// returns an empty plan. Lvp-finishing ticket 02 changed the
	// contract: an empty publish plan falls back to DefaultBootstrapRelays
	// (the same treatment Subscribe got in ticket 35) — a day-zero
	// friend request or DM must leave the node somewhere, not be
	// stored-but-never-sent.
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	err := mgr.Publish(makeNote())
	assert.NoError(t, err, "the fallback plan carries the send")
	assert.Len(t, conn.publishedSnapshot(), len(DefaultBootstrapRelays),
		"the note left the node via every bootstrap relay")
}

// The user's off-verdict overrides the fallback too: a disabled bootstrap
// relay is not a fallback target (lvp-finishing ticket 02).
func TestPublish_FallbackSkipsUserDisabledRelays(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	for _, r := range DefaultBootstrapRelays {
		view.SetUserDisabled(r.ID, true)
	}

	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	err := mgr.Publish(makeNote())
	assert.NoError(t, err, "nothing left to send to is not an error")
	assert.Empty(t, conn.publishedSnapshot(), "a fully disabled fallback set sends nothing")
}

// ─── Subscribe ───────────────────────────────────────────────────────────────

// The bootstrap fallback's own home: a Subscribe whose plan selects nothing
// (a kinds-only filter over an empty view — exactly what the FFI's push
// ingestion pump subscribes with) must fall back to DefaultBootstrapRelays
// rather than standing up a stream that never delivers. Scoping matters:
// the same empty plan through Query stays an honest empty result, which
// TestQuery_HistoricalModeRoutesThroughHints's recent-mode half already
// asserts — the fallback is Subscribe-only by design.
func TestSubscribe_EmptyPlanFallsBackToBootstrapRelays(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	var dialed []string
	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&multiConnDialer{
		transport: TransportWSS,
		conns:     []*fakeConn{conn},
		onDial:    func(addr string) { dialed = append(dialed, addr) },
	})

	// A kinds-only filter names no authors/tags, so the plan is empty.
	sub, err := mgr.Subscribe(Filter{Kinds: []int{8818}})
	require.NoError(t, err)
	defer sub.Cancel()

	assert.NotEmpty(t, dialed, "an empty plan should have dialed the bootstrap relays")
	for _, addr := range dialed {
		found := false
		for _, r := range DefaultBootstrapRelays {
			for _, a := range r.Addresses {
				if a.Addr == addr {
					found = true
				}
			}
		}
		assert.True(t, found, "dialed %q, which is not a bootstrap relay address", addr)
	}
}

// A manually pinned relay joins the empty-plan fallback: the user's explicit
// "subscribe to this one" must reach the standing pump even though the
// kinds-only filter selects nothing (ticket 35).
func TestSubscribe_EmptyPlanIncludesPinnedRelays(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.PinRelay(Relay{
		ID:        "pinned-r",
		Addresses: []Address{{Addr: "wss://pinned.example", Transport: TransportWSS}},
	})

	var dialed []string
	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&multiConnDialer{
		transport: TransportWSS,
		conns:     []*fakeConn{conn},
		onDial:    func(addr string) { dialed = append(dialed, addr) },
	})

	sub, err := mgr.Subscribe(Filter{Kinds: []int{8818}})
	require.NoError(t, err)
	defer sub.Cancel()

	require.Contains(t, dialed, "wss://pinned.example", "the pinned relay must be dialed alongside the bootstrap fallback")
}

// The fallback must be strictly additive: a filter the planner CAN serve
// never dials a bootstrap relay. Without this, the fallback would silently
// widen every standing subscription to the day-zero seed set.
func TestSubscribe_PlannedRelaysDoNotIncludeBootstrapFallback(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "author-r", "wss://author.test")

	var dialed []string
	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&multiConnDialer{
		transport: TransportWSS,
		conns:     []*fakeConn{conn},
		onDial:    func(addr string) { dialed = append(dialed, addr) },
	})

	// Authors populate the plan via alice's outbox.
	sub, err := mgr.Subscribe(Filter{Kinds: []int{1}, Authors: []string{"alice"}})
	require.NoError(t, err)
	defer sub.Cancel()

	require.NotEmpty(t, dialed)
	assert.Equal(t, []string{"wss://author.test"}, dialed, "only the planned relay should be dialed, never a bootstrap fallback")
}

// ─── Connection pooling ───────────────────────────────────────────────────────

func TestDial_ReusesPooledConnection(t *testing.T) {
	mgr, dialer, _ := newSetup(t)

	// Trigger two publishes to the same relay.
	_ = mgr.Publish(makeNote())
	_ = mgr.Publish(makeNote())

	assert.Equal(t, int32(1), dialer.dialCount.Load(), "dialer should be called only once — second publish reuses pooled conn")
}

func TestDial_NoDialerForTransportReturnsError(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	// No dialer registered.
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	err := mgr.Publish(makeNote())
	require.Error(t, err)
	assert.ErrorContains(t, err, "no dialer registered")
}

// ─── NetworkView recording ────────────────────────────────────────────────────

func TestPublish_RecordsDialOutcomeOnSuccess(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	_ = mgr.Publish(makeNote())
	h := view.Health("r1")
	assert.True(t, h.Alive, "successful dial should mark relay alive")
}

func TestPublish_MarksRelayUnhealthyOnPublishError(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	conn := &fakeConn{publishErr: errors.New("timeout")}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	_ = mgr.Publish(makeNote())
	h := view.Health("r1")
	assert.False(t, h.Alive, "relay should be marked unhealthy after publish error")
}

// ─── Connect / Disconnect ──────────────────────────────────────────────────────

func TestConnect_DialsAndPoolsTheRelay(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := Relay{ID: "r1", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r1.test"}}}

	dialer := &fakeDialer{transport: TransportWSS, conn: &fakeConn{}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	require.NoError(t, mgr.Connect(relay))
	assert.Equal(t, int32(1), dialer.dialCount.Load())
	assert.Contains(t, mgr.ConnectedRelayIDs(), "r1")

	// Calling Connect again reuses the pooled connection.
	require.NoError(t, mgr.Connect(relay))
	assert.Equal(t, int32(1), dialer.dialCount.Load(), "second Connect should reuse the pooled conn")
}

func TestConnect_NoUsableTransportReturnsError(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, false)
	relay := Relay{ID: "r1", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r1.test"}}}

	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	err := mgr.Connect(relay)
	require.Error(t, err)
}

func TestDisconnect_ClosesAndRemovesThePooledConnection(t *testing.T) {
	mgr, _, conn := newSetup(t)
	require.NoError(t, mgr.Connect(Relay{
		ID:        "relay-1",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r1.test"}},
	}))
	assert.Contains(t, mgr.ConnectedRelayIDs(), "relay-1")

	require.NoError(t, mgr.Disconnect("relay-1"))
	assert.NotContains(t, mgr.ConnectedRelayIDs(), "relay-1")
	assert.Equal(t, 1, conn.closeCount)
}

func TestDisconnect_OnUnpooledRelayIsANoOp(t *testing.T) {
	mgr, _, _ := newSetup(t)
	assert.NoError(t, mgr.Disconnect("never-connected"))
}

func TestDisconnectAll_ClosesAndRemovesEveryPooledConnection(t *testing.T) {
	mgr, _, conn := newSetup(t)
	require.NoError(t, mgr.Connect(Relay{
		ID:        "relay-1",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r1.test"}},
	}))
	require.NoError(t, mgr.Connect(Relay{
		ID:        "relay-2",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r2.test"}},
	}))
	require.Len(t, mgr.ConnectedRelayIDs(), 2)

	mgr.DisconnectAll()

	assert.Empty(t, mgr.ConnectedRelayIDs())
	assert.Equal(t, 2, conn.closeCount)
}

func TestDisconnectAll_OnAnEmptyManagerIsANoOp(t *testing.T) {
	mgr, _, _ := newSetup(t)
	mgr.DisconnectAll()
	assert.Empty(t, mgr.ConnectedRelayIDs())
}

// ─── dial concurrency ──────────────────────────────────────────────────────────

// blockingDialer blocks in Dial until release is closed, so a test can prove
// one slow dial does not stall unrelated ConnectionManager operations.
type blockingDialer struct {
	transport Transport
	release   chan struct{}
	dialed    chan struct{} // closed once Dial has been entered
}

func (d *blockingDialer) Transport() Transport { return d.transport }
func (d *blockingDialer) Dial(addr Address) (Conn, error) {
	close(d.dialed)
	<-d.release
	return &fakeConn{ep: Endpoint{Address: addr}}, nil
}

func TestDial_SlowDialToOneRelayDoesNotBlockAnotherRelaysOperations(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	slow := &blockingDialer{transport: TransportWSS, release: make(chan struct{}), dialed: make(chan struct{})}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(slow)

	slowRelay := Relay{ID: "slow", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://slow.test"}}}

	connectDone := make(chan error, 1)
	go func() { connectDone <- mgr.Connect(slowRelay) }()

	select {
	case <-slow.dialed:
	case <-time.After(2 * time.Second):
		t.Fatal("slow dial never started")
	}

	// While the slow dial is in flight, Connect to an already-pooled relay
	// must not block on it.
	mgr2, dialer2, _ := newSetup(t)
	fastDone := make(chan error, 1)
	go func() {
		fastDone <- mgr2.Connect(Relay{ID: "relay-1", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r1.test"}}})
	}()
	select {
	case err := <-fastDone:
		require.NoError(t, err)
	case <-time.After(1 * time.Second):
		t.Fatal("an unrelated ConnectionManager's Connect blocked on another manager's slow dial")
	}
	_ = dialer2

	close(slow.release)
	select {
	case err := <-connectDone:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("slow dial never completed after release")
	}
}

func TestDial_ConcurrentDialsToTheSameRelayCollapseToOnePooledConnection(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	// A real conn, not the zero value: this test exists to make dials to one relay
	// race, and the loser of that race is closed (`dial` closes the connection it
	// did not pool) — which segfaults on a nil *fakeConn receiver and took the
	// whole package down whenever the race actually went the interesting way.
	dialer := &fakeDialer{transport: TransportWSS, conn: &fakeConn{}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	relay := Relay{ID: "r1", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r1.test"}}}

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = mgr.Connect(relay)
		}()
	}
	wg.Wait()

	assert.Len(t, mgr.ConnectedRelayIDs(), 1, "concurrent dials to the same relay must pool to a single connection")
}

// ─── Transport-aware fulfillment (resolveEndpointsOn / FulfillOn) ─────────────

// multiTransportRelay registers a relay reachable over both WSS and yggdrasil.
func multiTransportRelay(view *NetworkView, id string) {
	view.SetRelayList("owner", []Relay{{
		ID: id,
		Addresses: []Address{
			{Transport: TransportWSS, Addr: "wss://" + id},
			{Transport: TransportYggdrasil, Addr: "ygg://" + id},
		},
		Type: RelayOutbox,
	}})
}

func TestResolveEndpointsOn_PicksPreferredTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportYggdrasil, true)
	multiTransportRelay(view, "multi")
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	ygg := mgr.resolveEndpointsOn([]string{"multi"}, []Transport{TransportYggdrasil})
	require.Len(t, ygg, 1)
	assert.Equal(t, TransportYggdrasil, ygg[0].Address.Transport, "the preferred transport's address is chosen")

	wss := mgr.resolveEndpointsOn([]string{"multi"}, []Transport{TransportWSS})
	require.Len(t, wss, 1)
	assert.Equal(t, TransportWSS, wss[0].Address.Transport)
}

func TestResolveEndpointsOn_SkipsRelayWithoutPreferredTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportYggdrasil, true)
	outboxRelay(view, "owner", "wssonly", "wss://wssonly") // WSS-only relay
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	eps := mgr.resolveEndpointsOn([]string{"wssonly"}, []Transport{TransportYggdrasil})
	assert.Empty(t, eps, "a relay with no address on the preferred transport is dropped — the reject signal")
}

func TestResolveEndpointsOn_SkipsUnusableTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// yggdrasil is explicitly down, so we cannot dial it locally.
	view.SetTransportUsable(TransportYggdrasil, false)
	multiTransportRelay(view, "multi")
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	eps := mgr.resolveEndpointsOn([]string{"multi"}, []Transport{TransportYggdrasil})
	assert.Empty(t, eps, "a transport we cannot use locally is skipped even if the relay advertises it")
}

func TestFulfillOn_DeliversOverPreferredTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportYggdrasil, true)
	multiTransportRelay(view, "multi")

	wssDialer := &recordingDialer{transport: TransportWSS}
	yggDialer := &recordingDialer{transport: TransportYggdrasil}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(wssDialer)
	mgr.RegisterDialer(yggDialer)

	err := mgr.FulfillOn([]Note{{ID: "n1"}}, []string{"multi"}, []Transport{TransportYggdrasil})
	require.NoError(t, err)

	assert.Len(t, yggDialer.published("ygg://multi"), 1, "delivered over the preferred yggdrasil address")
	assert.Empty(t, wssDialer.published("wss://multi"), "the non-preferred transport is not used")
}

// ─── multiConnDialer (test helper) ────────────────────────────────────────────

// multiConnDialer is a Dialer that returns successive conns from its list,
// optionally simulating dial errors per slot.
//
// mu is not ceremony: Dial runs concurrently across a plan's endpoints
// (fanOutEndpoints), so the slot counter and the onDial callback both need
// serialising. Without it a test recording its addresses through onDial loses
// appends to the race — which is how TestSubscribe_EmptyPlanIncludesPinnedRelays
// failed intermittently, reporting a fallback set with the pinned relay missing
// rather than a slot out of order.
type multiConnDialer struct {
	transport Transport
	conns     []*fakeConn
	dialErrs  []error
	onDial    func(addr string)
	idx       int
	mu        sync.Mutex
}

func (m *multiConnDialer) Transport() Transport { return m.transport }
func (m *multiConnDialer) Dial(addr Address) (Conn, error) {
	m.mu.Lock()
	if m.onDial != nil {
		m.onDial(addr.Addr)
	}
	i := m.idx
	m.idx++
	m.mu.Unlock()

	if i < len(m.dialErrs) && m.dialErrs[i] != nil {
		return nil, m.dialErrs[i]
	}
	if i < len(m.conns) && m.conns[i] != nil {
		return m.conns[i], nil
	}
	return &fakeConn{}, nil
}

// TestForgetIdle_DropsOnlyUnwantedIdleConns pins the outrank order
// ForgetIdle applies: the pooled connection dies only when nothing rides
// it, nothing pins it, and it is not a bootstrap fallback — the same order
// relay.handleRemove applies at removal time, which cmd/hyfae_ffi's
// superseded-pump cleanup now re-applies after a mid-dial teardown.
func TestForgetIdle_DropsOnlyUnwantedIdleConns(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&stubDialer{transport: TransportWSS})

	pool := func(id string) {
		require.NoError(t, mgr.Connect(Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: "wss://" + id}}}))
	}
	pool("idle")
	pool("pinned")
	pool("subbed")
	seed := DefaultBootstrapRelays[0]
	pool(seed.ID)

	view.PinRelay(Relay{ID: "pinned", Addresses: []Address{{Transport: TransportWSS, Addr: "wss://pinned"}}})
	mgr.incSub("subbed")

	for _, id := range []string{"idle", "pinned", "subbed", seed.ID, "never-pooled"} {
		mgr.ForgetIdle(id)
	}

	connected := mgr.ConnectedRelayIDs()
	assert.NotContains(t, connected, "idle", "an idle unpinned dial from a superseded stand is exactly the ghost the cleanup forgets")
	assert.Contains(t, connected, "pinned", "a pin outranks the cleanup")
	assert.Contains(t, connected, "subbed", "a live subscription outranks the cleanup")
	assert.Contains(t, connected, seed.ID, "the fallback fleet stays warm for queries")

	// The outrank is checked at decision time, not remembered: once the
	// last subscription is gone, the relay is as forgettable as any idle.
	mgr.decSub("subbed")
	mgr.ForgetIdle("subbed")
	assert.NotContains(t, mgr.ConnectedRelayIDs(), "subbed")
}
