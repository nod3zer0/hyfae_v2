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

func (c *slowQueryConn) Healthy() bool { return true }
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

// recordingRebalancer records every RebalanceReads call, so a test can
// assert Healer calls it exactly when reroute itself decides to act (ticket
// 20: the same congestion-plus-alternative decision, not a second one).
type recordingRebalancer struct {
	calls []struct{ congested, alternative Relay }
}

func (r *recordingRebalancer) RebalanceReads(congested, alternative Relay) {
	r.calls = append(r.calls, struct{ congested, alternative Relay }{congested, alternative})
}

// TestHealer_RerouteCallsReadRebalancerWithAlternative proves reroute tells
// the read-rebalancer about every congested relay it finds an alternative
// for — independent of emission being configured, since redirecting a read
// subscription needs no signed announcement (ticket 20).
func TestHealer_RerouteCallsReadRebalancerWithAlternative(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("self", []Relay{relayA("r-crowded", RelayTemp)})
	view.RecordLatency("r-alt", 10)
	view.registry["r-alt"] = relayA("r-alt", RelayTemp)

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	rebalancer := &recordingRebalancer{}

	// No queue, no pubkey: emission is disabled throughout, so any call
	// recorded below proves rebalancing fires independently of it.
	h := NewHealer(conn, contact(""), nil)
	h.view = view
	h.conn = conn
	h.SetReadRebalancer(rebalancer)

	h.reroute(Relay{ID: "r-crowded", Type: RelayTemp})

	require.Len(t, rebalancer.calls, 1, "a congested relay with a known alternative must trigger exactly one rebalance call")
	assert.Equal(t, "r-crowded", rebalancer.calls[0].congested.ID)
	assert.Equal(t, "r-alt", rebalancer.calls[0].alternative.ID)
}

// TestHealer_RerouteSkipsReadRebalancerWithoutAlternative proves the other
// half: no alternative means no call at all — reroute's existing
// BestAlternative gate is the only gate, ticket 20 adds no second one.
func TestHealer_RerouteSkipsReadRebalancerWithoutAlternative(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// Every known relay is congested, so BestAlternative finds nothing.
	view.registry["r-crowded"] = relayA("r-crowded", RelayTemp)
	view.SetCongested("r-crowded", true)

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	rebalancer := &recordingRebalancer{}

	h := NewHealer(conn, contact(""), nil)
	h.view = view
	h.conn = conn
	h.SetReadRebalancer(rebalancer)

	h.reroute(Relay{ID: "r-crowded", Type: RelayTemp})

	assert.Empty(t, rebalancer.calls, "no alternative means reroute must not call the rebalancer at all")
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

// gateProbeConn reports reaching Query on the shared probes channel
// and then parks until the shared release channel closes — the shape
// of a relay whose WSS query is hung.
type gateProbeConn struct {
	probes  chan<- struct{}
	release <-chan struct{}
}

func (c *gateProbeConn) Endpoint() Endpoint { return Endpoint{} }

func (c *gateProbeConn) Healthy() bool { return true }
func (c *gateProbeConn) Query(_ Filter) ([]Note, error) {
	c.probes <- struct{}{}
	<-c.release
	return nil, nil
}
func (c *gateProbeConn) Publish(Note) error { return nil }
func (c *gateProbeConn) Subscribe(Filter) (<-chan Note, func(), error) {
	return nil, nil, assertErr("unused")
}
func (c *gateProbeConn) Close() error { return nil }

// gateProbeDialer hands every dial a gateProbeConn sharing the probes
// and release channels.
type gateProbeDialer struct {
	probes  chan<- struct{}
	release <-chan struct{}
}

func (d *gateProbeDialer) Transport() Transport { return TransportWSS }
func (d *gateProbeDialer) Dial(Address) (Conn, error) {
	return &gateProbeConn{probes: d.probes, release: d.release}, nil
}

// TestHealer_HealAbandonsRemainingProbesAfterDone pins the done-aware
// heal: a Stop signal landing mid-pass bounds the wait to the ONE
// probe already in flight instead of draining every remaining relay.
// Without the done check before each probe, the FFI root's
// shutdownLocked (which holds its locks across the Healer's Stop)
// could stall N x 10s on a pass of hung relays. The Stop-waits-for-
// Loop contract itself is TestHealer_StopWaitsForLoopGoroutine's;
// this test pins the bound.
//
// h.done is closed directly rather than via Stop: Stop waits on
// loopDone, which only Loop closes, and the point here is the pass's
// own behavior once the done signal is observable.
func TestHealer_HealAbandonsRemainingProbesAfterDone(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("self", []Relay{
		relayA("r-a", RelayOutbox),
		relayA("r-b", RelayOutbox),
	})
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	probes := make(chan struct{}, 2)
	release := make(chan struct{})
	conn.RegisterDialer(&gateProbeDialer{probes: probes, release: release})

	h := NewHealer(conn, contact("self"), nil)

	require.NoError(t, conn.Connect(relayA("r-a", RelayOutbox)))
	require.NoError(t, conn.Connect(relayA("r-b", RelayOutbox)))

	healed := make(chan struct{})
	go func() {
		h.heal()
		close(healed)
	}()

	// Whichever relay the map iterates first, its probe parks — the
	// second cannot start while the first is parked, so exactly one
	// probe signal arriving means the pass is mid-probe.
	<-probes

	// The stop signal lands while that probe is in flight, then the
	// hung relay finally answers.
	close(h.done)
	close(release)

	select {
	case <-healed:
	case <-time.After(2 * time.Second):
		t.Fatal("heal did not return after the done signal and the in-flight probe released")
	}
	// The pass abandoned the remaining relay: the one probe signal
	// consumed above was the only one. A second Query entered before
	// heal returned would have posted its signal into the buffer
	// synchronously (capacity 2), so the buffer being empty after
	// heal's return is deterministic: never two probes. Done-awareness
	// is what bounds shutdown time.
	select {
	case <-probes:
		t.Fatal("heal probed a second relay after the done signal was closed")
	default:
	}
}
