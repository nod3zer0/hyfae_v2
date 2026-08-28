package network

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── fakes ───────────────────────────────────────────────────────────────────

type fakeConn struct {
	ep         Endpoint
	published  []Note
	publishErr error
	closeCount int

	// read-path scripting
	queryNotes []Note     // notes returned by Query
	queryErr   error      // error returned by Query
	subCh      chan Note  // stream returned by Subscribe (created on demand)
	subErr     error      // error returned by Subscribe
}

func (c *fakeConn) Endpoint() Endpoint    { return c.ep }
func (c *fakeConn) Close() error          { c.closeCount++; return nil }
func (c *fakeConn) Publish(note Note) error {
	if c.publishErr != nil {
		return c.publishErr
	}
	c.published = append(c.published, note)
	return nil
}

func (c *fakeConn) Query(_ Filter) ([]Note, error) {
	return c.queryNotes, c.queryErr
}

func (c *fakeConn) Subscribe(_ Filter) (<-chan Note, func(), error) {
	if c.subErr != nil {
		return nil, nil, c.subErr
	}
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

func TestPublish_NoEndpointsReturnsNil(t *testing.T) {
	// Owner has no relay list → Rendezvous returns empty endpoints.
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	err := mgr.Publish(makeNote())
	assert.NoError(t, err, "nothing to send to is not an error")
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

// ─── multiConnDialer (test helper) ────────────────────────────────────────────

// multiConnDialer is a Dialer that returns successive conns from its list,
// optionally simulating dial errors per slot.
type multiConnDialer struct {
	transport Transport
	conns     []*fakeConn
	dialErrs  []error
	onDial    func(addr string)
	idx       int
}

func (m *multiConnDialer) Transport() Transport { return m.transport }
func (m *multiConnDialer) Dial(addr Address) (Conn, error) {
	if m.onDial != nil {
		m.onDial(addr.Addr)
	}
	i := m.idx
	m.idx++
	if i < len(m.dialErrs) && m.dialErrs[i] != nil {
		return nil, m.dialErrs[i]
	}
	if i < len(m.conns) && m.conns[i] != nil {
		return m.conns[i], nil
	}
	return &fakeConn{}, nil
}
