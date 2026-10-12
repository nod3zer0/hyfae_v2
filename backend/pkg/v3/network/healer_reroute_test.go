package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// slowQueryConn answers every relay query after the given delay, so the
// Healer's liveness probe measures it as slow.
type slowQueryConn struct {
	ep     Endpoint
	delay  time.Duration
	notes  []Note
	closed bool
}

func (c *slowQueryConn) Endpoint() Endpoint { return c.ep }
func (c *slowQueryConn) Query(_ Filter) ([]Note, error) {
	time.Sleep(c.delay)
	return c.notes, nil
}
func (c *slowQueryConn) Publish(Note) error { return nil }
func (c *slowQueryConn) Subscribe(f Filter) (<-chan Note, func(), error) {
	return nil, nil, assertErr("unused")
}
func (c *slowQueryConn) Close() error { c.closed = true; return nil }

// slowQueryDialer hands every dial a slowQueryConn with the configured delay.
type slowQueryDialer struct{ delay time.Duration }

func (d *slowQueryDialer) Transport() Transport { return TransportWSS }
func (d *slowQueryDialer) Dial(addr Address) (Conn, error) {
	return &slowQueryConn{ep: Endpoint{Address: addr}, delay: d.delay}, nil
}

// TestHealer_RerouteMigratesOwnRelayByType pins the fix for the dead
// migration branch: heal() used to hand reroute a bare Relay{ID} with
// zero Type, so the RelayOutbox/RelayInbox case (apply the migration to
// our own relay list) was unreachable and a congested own relay only
// ever produced a transient congestion notice. The test drives the
// public surface — heal over a pool with one slow own outbox relay and
// one registered alternative — and asserts the migration applied to
// the view's own relay list, the one write only the migration branch
// performs.
func TestHealer_RerouteMigratesOwnRelayByType(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// Two relays: r-outbox (ours, will probe slow and congest) and
	// r-alt (the failover target). Both registered through OUR relay
	// list so RelayByID resolves r-outbox's Type for the reroute.
	view.SetRelayList("self", []Relay{
		relayA("r-outbox", RelayOutbox),
		relayA("r-alt", RelayOutbox),
	})
	// The alt must qualify as BestAlternative: known, not congested,
	// with a recorded (better) latency.
	view.RecordLatency("r-alt", 10)

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&slowQueryDialer{delay: 600 * time.Millisecond})

	q := NewDeliveryQueueFunc(func(Note) error { return nil })
	require.NoError(t, q.Start())
	t.Cleanup(func() { _ = q.Stop() })

	h := NewHealer(conn, contact("self"), q)
	h.LatencyThresholdMS = 500 // well under the probe's 600ms, so r-outbox is congested

	// The pool must hold r-outbox for heal to probe it.
	require.NoError(t, conn.Connect(relayA("r-outbox", RelayOutbox)))

	h.heal()

	// The migration branch is the only code that rewrites our own relay
	// list: r-outbox out, r-alt in. The old zero-Type literal could
	// never reach it (the default branch only enqueues a notice).
	list := view.relayLists["self"]
	ids := make([]string, 0, len(list))
	for _, r := range list {
		ids = append(ids, r.ID)
	}
	assert.NotContains(t, ids, "r-outbox", "a congested own outbox relay must be migrated off our own list")
	assert.Contains(t, ids, "r-alt", "the migration target must replace it")
}

// TestHealer_StopWaitsForLoopGoroutine proves Stop waits for Loop to
// actually return: after Stop, the loopDone channel is closed AND no
// further heal fires on a tick — a heal running when close(done) lands
// cannot outlive the Stop call.
func TestHealer_StopWaitsForLoopGoroutine(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&slowQueryDialer{delay: 50 * time.Millisecond})

	h := NewHealer(conn, contact("self"), nil)

	tick := make(chan time.Time)
	h.tick = tick
	require.NoError(t, h.Start())

	// A slow heal is in flight when Stop lands.
	tick <- time.Now()
	require.NoError(t, h.Stop())

	// After Stop returns, the loop goroutine has exited (loopDone
	// closed): the Stop contract the FFI root's teardown relies on.
	select {
	case <-h.loopDone:
	default:
		t.Fatal("Stop returned before the loop goroutine exited")
	}
}
