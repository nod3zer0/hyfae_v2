package network

import (
	"errors"
	"slices"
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

func (c *fakeConn) Healthy() bool { return true }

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
	// conn is Conn, not *fakeConn, so a test can hand it a type that embeds
	// fakeConn and overrides a method (controlledConn's Publish, in
	// delivery_queue_test.go) and have the override actually take effect on
	// every endpoint this dialer answers for — including ticket 18's
	// bootstrap-fallback endpoints, which a *fakeConn-typed field would
	// otherwise silently route to the embedded struct's own default method.
	conn      Conn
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
	assert.EqualError(t, err, "publish: no usable relay endpoints", "an empty plan must not report a successful publish")
	assert.Empty(t, conn.publishedSnapshot(), "a fully disabled fallback set sends nothing")
}

// ─── Ticket 18: total-unreachability fallback ───────────────────────────────

// addressAwareDialer maps each dialed address to its own Conn, keyed by
// address rather than call order — ticket 18's fallback tests care about
// which SPECIFIC relay answers which way, not the order dials happen to
// fan out in.
type addressAwareDialer struct {
	transport Transport
	mu        sync.Mutex
	byAddr    map[string]Conn
	dialed    []string
}

func (d *addressAwareDialer) Transport() Transport { return d.transport }
func (d *addressAwareDialer) Dial(addr Address) (Conn, error) {
	d.mu.Lock()
	d.dialed = append(d.dialed, addr.Addr)
	d.mu.Unlock()
	if c, ok := d.byAddr[addr.Addr]; ok {
		return c, nil
	}
	return &fakeConn{}, nil
}

func (d *addressAwareDialer) dialedAddrs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.dialed...)
}

// fakeRefresher records whether ticket 18's recovery hook fired.
type fakeRefresher struct {
	mu     sync.Mutex
	called int
}

func (f *fakeRefresher) RelayListChanged() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.called++
}

func (f *fakeRefresher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.called
}

// TestPublish_TotalUnreachabilityFallsBackToBootstrap is the ticket's
// headline case: a NON-empty plan (unlike the day-zero empty-plan fallback
// above) where the only relay in it is unreachable. Unlike an empty plan,
// this used to just fail outright.
func TestPublish_TotalUnreachabilityFallsBackToBootstrap(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	failing := &fakeConn{publishErr: errors.New("relay gone")}
	succeeding := &fakeConn{}
	dialer := &addressAwareDialer{
		transport: TransportWSS,
		byAddr: map[string]Conn{
			"wss://r1.test": failing,
			DefaultBootstrapRelays[0].Addresses[0].Addr: succeeding,
		},
	}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	refresher := &fakeRefresher{}
	mgr.SetRelayListRefresher(refresher)

	err := mgr.Publish(makeNote())
	require.NoError(t, err, "a populated-but-unreachable plan should recover via bootstrap fallback")
	assert.Len(t, succeeding.publishedSnapshot(), 1, "the bootstrap relay should have carried the note")
	assert.Empty(t, failing.publishedSnapshot(), "the unreachable relay never got a successful publish")
	assert.Equal(t, 1, refresher.callCount(), "a successful fallback should trigger recovery exactly once")
}

// TestPublish_TotalUnreachabilityDoesNotPersistFallbackState confirms the
// fallback is per-operation only: the node's own relay-list state (what
// Rendezvous reads for the NEXT publish) must be unchanged by a fallback
// that happened to work this time, so a transient outage cannot flap the
// node onto bootstrap relays as its new normal.
func TestPublish_TotalUnreachabilityDoesNotPersistFallbackState(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")

	before := view.OutboxRelays("self")

	dialer := &addressAwareDialer{
		transport: TransportWSS,
		byAddr: map[string]Conn{
			"wss://r1.test": &fakeConn{publishErr: errors.New("relay gone")},
		},
	}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	require.NoError(t, mgr.Publish(makeNote()))

	after := view.OutboxRelays("self")
	assert.Equal(t, before, after, "self's advertised outbox must be unchanged by a fallback publish")
}

// TestPublish_TrustedFriendRelayIsASecondFallbackSource confirms a trusted
// friend's advertised relay is tried alongside the static bootstrap list —
// not instead of it — when the node's own plan is fully unreachable.
func TestPublish_TrustedFriendRelayIsASecondFallbackSource(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "self", "r1", "wss://r1.test")
	view.SetRelayList("friend1", []Relay{
		{ID: "friend-relay", Addresses: []Address{{TransportWSS, "wss://friend.test"}}, Type: RelayOutbox},
	})
	view.SetFollowed([]string{"friend1"})

	friendConn := &fakeConn{}
	// Every bootstrap seed also fails here, so the ONLY way this publish
	// can succeed is via the trusted friend's relay — proving it is
	// actually consulted, not just present in the candidate list.
	byAddr := map[string]Conn{
		"wss://r1.test":     &fakeConn{publishErr: errors.New("relay gone")},
		"wss://friend.test": friendConn,
	}
	for _, r := range DefaultBootstrapRelays {
		byAddr[r.Addresses[0].Addr] = &fakeConn{publishErr: errors.New("seed gone too")}
	}
	dialer := &addressAwareDialer{transport: TransportWSS, byAddr: byAddr}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	err := mgr.Publish(makeNote())
	require.NoError(t, err, "the trusted friend's relay should have carried the note")
	assert.Len(t, friendConn.publishedSnapshot(), 1)
}

// TestPublish_PartialSuccessNeverTriesFallback confirms the fallback is
// only a total-unreachability recovery, not a general retry: a plan where
// at least one relay already succeeded must never touch bootstrap relays,
// transient single-relay failures are not what ticket 18 is for.
func TestPublish_PartialSuccessNeverTriesFallback(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("self", []Relay{
		{ID: "r1", Addresses: []Address{{TransportWSS, "wss://r1.test"}}, Type: RelayOutbox},
		{ID: "r2", Addresses: []Address{{TransportWSS, "wss://r2.test"}}, Type: RelayOutbox},
	})

	dialer := &addressAwareDialer{
		transport: TransportWSS,
		byAddr: map[string]Conn{
			"wss://r1.test": &fakeConn{publishErr: errors.New("r1 down")},
			"wss://r2.test": &fakeConn{}, // succeeds
		},
	}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	require.NoError(t, mgr.Publish(makeNote()))

	for _, addr := range dialer.dialedAddrs() {
		for _, seed := range DefaultBootstrapRelays {
			assert.NotEqual(t, seed.Addresses[0].Addr, addr,
				"a plan with a surviving relay must never dial a bootstrap fallback seed")
		}
	}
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
	assert.NotZero(t, h.LastAlive, "a publish is proof of a successful relay response")
	assert.NotZero(t, h.LastPublish, "publish acceptance proves write usability")
	assert.Empty(t, h.LastErr)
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
	// The close runs on its own goroutine (a half-dead socket's close
	// handshake can block, and Disconnect must not wait on it), so the
	// close count is eventual.
	assert.Eventually(t, func() bool { return conn.closeCount == 1 },
		time.Second, 5*time.Millisecond)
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
	assert.Eventually(t, func() bool { return conn.closeCount == 2 },
		time.Second, 5*time.Millisecond)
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

// multiTransportRelay registers a relay reachable over both WSS and direct-peer.
func multiTransportRelay(view *NetworkView, id string) {
	view.SetRelayList("owner", []Relay{{
		ID: id,
		Addresses: []Address{
			{Transport: TransportWSS, Addr: "wss://" + id},
			{Transport: TransportP2P, Addr: "p2p://" + id},
		},
		Type: RelayOutbox,
	}})
}

func TestResolveEndpointsOn_PicksPreferredTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportP2P, true)
	multiTransportRelay(view, "multi")
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	direct := mgr.resolveEndpointsOn([]string{"multi"}, []Transport{TransportP2P})
	require.Len(t, direct, 1)
	assert.Equal(t, TransportP2P, direct[0].Address.Transport, "the preferred transport's address is chosen")

	wss := mgr.resolveEndpointsOn([]string{"multi"}, []Transport{TransportWSS})
	require.Len(t, wss, 1)
	assert.Equal(t, TransportWSS, wss[0].Address.Transport)
}

func TestResolveEndpointsOn_AddresslessKnownRelayFallsBackToWSS(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// The relay module can learn an ID before its addresses arrive. That
	// registry row must not shadow the bare-WSS fallback used for unknown
	// relay IDs; otherwise media signals are silently unpublished.
	view.SetRelayList("owner", []Relay{{ID: "wss://r-empty"}})
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	eps := mgr.resolveEndpointsOn([]string{"wss://r-empty"}, nil)
	require.Len(t, eps, 1)
	assert.Equal(t, "wss://r-empty", eps[0].Address.Addr)
	assert.Equal(t, TransportWSS, eps[0].Address.Transport)
}

func TestResolveEndpointsOn_SkipsRelayWithoutPreferredTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportP2P, true)
	outboxRelay(view, "owner", "wssonly", "wss://wssonly") // WSS-only relay
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	eps := mgr.resolveEndpointsOn([]string{"wssonly"}, []Transport{TransportP2P})
	assert.Empty(t, eps, "a relay with no address on the preferred transport is dropped — the reject signal")
}

func TestResolveEndpointsOn_SkipsUnusableTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// direct-peer is explicitly down, so we cannot dial it locally.
	view.SetTransportUsable(TransportP2P, false)
	multiTransportRelay(view, "multi")
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	eps := mgr.resolveEndpointsOn([]string{"multi"}, []Transport{TransportP2P})
	assert.Empty(t, eps, "a transport we cannot use locally is skipped even if the relay advertises it")
}

func TestFulfillOn_DeliversOverPreferredTransport(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetTransportUsable(TransportP2P, true)
	multiTransportRelay(view, "multi")

	wssDialer := &recordingDialer{transport: TransportWSS}
	directDialer := &recordingDialer{transport: TransportP2P}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(wssDialer)
	mgr.RegisterDialer(directDialer)

	err := mgr.FulfillOn([]Note{{ID: "n1"}}, []string{"multi"}, []Transport{TransportP2P})
	require.NoError(t, err)

	assert.Len(t, directDialer.published("p2p://multi"), 1, "delivered over the preferred direct-peer address")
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

func TestReleaseHomeAnchorInvalidatesInFlightReplacement(t *testing.T) {
	const target = "wss://uncommitted-home.example"
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	mgr.RegisterDialer(&multiConnDialer{
		transport: TransportWSS,
		onDial: func(string) {
			once.Do(func() { close(entered) })
			<-release
		},
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- mgr.SetHomeAnchors([]Relay{{
			ID: target, Addresses: []Address{{Transport: TransportWSS, Addr: target}},
		}})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Home replacement never entered its dial")
	}
	// The new anchor is still uncommitted, so c.home has no lease to release.
	// Removal must nevertheless supersede the in-flight plan.
	mgr.ReleaseHomeAnchor(target)
	close(release)
	if err := <-errCh; err == nil {
		t.Fatal("uncommitted Home replacement survived removal")
	}
	for _, relay := range mgr.homeRelays() {
		if relay.ID == target {
			t.Fatalf("removed Home anchor was reinstalled: %v", relay)
		}
	}
	if ids := mgr.ConnectedRelayIDs(); slices.Contains(ids, target) {
		t.Fatalf("canceled Home replacement left its dialed relay pooled: %v", ids)
	}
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

// Cancel's decSub is deliberately synchronous: standPump can drain its reader
// and immediately ForgetIdle without mistaking a cancelled stream for live.
func TestSubscribe_CancelDropsSubCountSynchronously(t *testing.T) {
	const target = "wss://sync-cancel.example"
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&stubDialer{transport: TransportWSS})
	view.PinRelay(Relay{ID: target, Addresses: []Address{{Transport: TransportWSS, Addr: target}}})

	sub, err := mgr.Subscribe(Filter{Kinds: []int{1}})
	require.NoError(t, err)
	require.Equal(t, 1, view.Health(target).SubCount)

	sub.Cancel()
	// Do not drain Notes first: the ordering under test is precisely that the
	// count is already down while the asynchronous channel close may still wait.
	require.Equal(t, 0, view.Health(target).SubCount)
	view.UnpinRelay(target)
	mgr.ForgetIdle(target)
	assert.NotContains(t, mgr.ConnectedRelayIDs(), target)
}

func TestPublishRejected_ClassifiesRelayRejections(t *testing.T) {
	cases := []struct {
		err  string
		want bool
	}{
		{"network: wss publish: msg: rejected: your IP has been temporarily blocked", true},
		{"network: wss publish: msg: rate-limited: you are noting too much", true},
		{"network: wss publish: msg: blocked: not authorized", true},
		{"network: wss publish: msg: auth-required: registration required", true},
		{"network: wss publish: msg: pow: difficulty 30 not met", true},
		{"network: wss publish: dial tcp: connection refused", false},
		{"network: wss publish: context deadline exceeded", false},
		{"network: cannot publish a note with no signed Raw form", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := publishRejected(errors.New(tc.err)); got != tc.want {
			t.Errorf("publishRejected(%q) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
