package network

import (
	"runtime"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConvergence_StopEndsLoopGoroutine guards against a real leak caught
// while wiring Convergence into ticket 17's cmd/hyfae_ffi composition
// root: nothing there originally retained the *Convergence returned by
// construction, so nothing could ever call Stop, leaking Loop's goroutine
// on every engine init.
func TestConvergence_StopEndsLoopGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		view := NewNetworkView()
		view.SetTransportUsable(TransportWSS, true)
		conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
		conn.RegisterDialer(&WSSDialer{})
		c := NewConvergence(conn, view, "self", nil)
		require.NoError(t, c.Start())
		require.NoError(t, c.Stop())
	}

	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before+5 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.LessOrEqual(t, runtime.NumGoroutine(), before+5,
		"goroutine count should settle back down after 5 Start/Stop cycles")
}

// newConvergenceSetup wires a ConnectionManager (with a stub WSS dialer that
// hands out a fresh fakeConn per relay) and a Convergence over it.
func newConvergenceSetup(t *testing.T, follows *social.FollowGraph, self string) (*Convergence, *ConnectionManager, *NetworkView) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	mgr := NewConnectionManager(NewRendezvous(view, self, nil), view)
	mgr.RegisterDialer(&stubDialer{transport: TransportWSS})

	conv := NewConvergence(mgr, view, self, follows)
	return conv, mgr, view
}

// stubDialer hands out a distinct fakeConn per address so ConnectedRelayIDs
// reflects one entry per relay.
type stubDialer struct {
	transport Transport
}

func (d *stubDialer) Transport() Transport { return d.transport }
func (d *stubDialer) Dial(addr Address) (Conn, error) {
	return &fakeConn{ep: Endpoint{Address: addr}}, nil
}

// selectiveFailDialer fails to dial any address present (and true) in
// failAddr, succeeding otherwise.
type selectiveFailDialer struct {
	transport Transport
	failAddr  map[string]bool
}

func (d *selectiveFailDialer) Transport() Transport { return d.transport }
func (d *selectiveFailDialer) Dial(addr Address) (Conn, error) {
	if d.failAddr[addr.Addr] {
		return nil, assertErr("dial refused")
	}
	return &fakeConn{ep: Endpoint{Address: addr}}, nil
}

func TestConvergence_FreshInstallFallsBackToBootstrapRelays(t *testing.T) {
	conv, mgr, _ := newConvergenceSetup(t, social.NewFollowGraph(), "self")

	conv.converge()

	connected := mgr.ConnectedRelayIDs()
	require.Len(t, connected, len(DefaultBootstrapRelays))
	for _, r := range DefaultBootstrapRelays {
		assert.Contains(t, connected, r.ID)
	}
}

func TestConvergence_ConvergesTowardCoverageOfFollowedOutboxes(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	follows.Follow("self", "bob")

	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-shared", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-shared", RelayOutbox)})

	conv.converge()

	connected := mgr.ConnectedRelayIDs()
	assert.Contains(t, connected, "r-shared")
	for _, r := range DefaultBootstrapRelays {
		assert.NotContains(t, connected, r.ID, "should have moved off bootstrap once coverage is known")
	}
}

func TestConvergence_IsOngoingAndShiftsWhenANewFollowIsAdded(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})

	conv.converge()
	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-alice")
	assert.NotContains(t, mgr.ConnectedRelayIDs(), "r-carol")

	// A newly followed person publishes elsewhere: the next convergence pass
	// must pick that relay up too, without needing a restart.
	follows.Follow("self", "carol")
	view.SetRelayList("carol", []Relay{relayA("r-carol", RelayOutbox)})

	conv.converge()
	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-carol")
}

func TestConvergence_DisconnectsARelayNoLongerInTheTargetSet(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})
	conv.converge()
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-alice")

	// alice migrates to a new outbox relay.
	view.SetRelayList("alice", []Relay{relayA("r-alice-v2", RelayOutbox)})
	conv.converge()

	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-alice-v2")
	assert.NotContains(t, mgr.ConnectedRelayIDs(), "r-alice", "stale relay no longer in the target set should be disconnected")
}

func TestConvergence_KeepsTheStaleRelayConnectedWhenItsReplacementFailsToDial(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)

	failing := map[string]bool{}
	dialer := &selectiveFailDialer{transport: TransportWSS, failAddr: failing}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	conv := NewConvergence(mgr, view, "self", follows)
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})
	conv.converge()
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-alice")

	// alice migrates to a relay that is currently unreachable.
	failing["wss://r-alice-v2"] = true
	view.SetRelayList("alice", []Relay{relayA("r-alice-v2", RelayOutbox)})
	conv.converge()

	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-alice",
		"the old relay must stay connected until the replacement dial actually succeeds")
	assert.NotContains(t, mgr.ConnectedRelayIDs(), "r-alice-v2")
}

func TestConvergence_NeverDisconnectsARelayWithALiveSubscription(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})
	conv.converge()
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-alice")

	// A standing subscription depends on r-alice even though coverage is
	// about to move elsewhere.
	view.RecordSubCount("r-alice", 1)
	view.SetRelayList("alice", []Relay{relayA("r-alice-v2", RelayOutbox)})
	conv.converge()

	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-alice",
		"a relay carrying a live subscription must not be torn down by convergence")
	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-alice-v2", "the new relay is still connected alongside it")
}

func TestConvergence_SetCoverageWeightIsRaceSafeWithARunningLoop(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	conv, _, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})

	tick := make(chan time.Time)
	conv.tick = tick
	require.NoError(t, conv.Start())
	defer conv.Stop()

	stop := make(chan struct{})
	go func() {
		defer close(stop)
		for i := 0; i < 50; i++ {
			conv.SetCoverageWeight(func(pk string) float64 { return 1 })
		}
	}()

	for i := 0; i < 20; i++ {
		select {
		case tick <- time.Now():
		case <-stop:
		}
	}
	<-stop
}

func TestConvergence_PinnedRelayCoexistsAndIsNeverAutoDisconnected(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})
	view.PinRelay(relayA("r-manual", RelayTemp))

	conv.converge()

	connected := mgr.ConnectedRelayIDs()
	assert.Contains(t, connected, "r-alice", "automatic coverage relay still connects")
	assert.Contains(t, connected, "r-manual", "manually pinned relay coexists")

	// Coverage moves entirely away from r-alice; the pinned relay must survive.
	view.SetRelayList("alice", []Relay{relayA("r-alice-v2", RelayOutbox)})
	conv.converge()

	connected = mgr.ConnectedRelayIDs()
	assert.Contains(t, connected, "r-manual", "pinned relay is never auto-disconnected")
}

// TestConvergence_DiscoveredRelaysUnionWithCoverage proves ticket 10's
// composition contract at the layer that owns it: coverage selection is
// byte-for-byte what it would be with no topic signals present, and the
// discovered relays are added on top — the union, never the replacement.
// Two convergence passes over the same view, differing only in whether
// the topic module's discovered set has anything in it.
func TestConvergence_DiscoveredRelaysUnionWithCoverage(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	conv, mgr, view := newConvergenceSetup(t, follows, "self")

	// Alice's outbox — what coverage alone would converge on.
	view.SetRelayList("alice", []Relay{{ID: "wss://alice.example",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://alice.example"}}, Type: RelayOutbox}})

	conv.converge()
	before := mgr.ConnectedRelayIDs()
	require.Contains(t, before, "wss://alice.example")

	// A trusted peer's topic signal adopts a relay the coverage set never
	// contained — the topic module writes this exact view call.
	view.SetDiscoveredRelays("mycology", []Relay{{
		ID:        "wss://discovered.example",
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://discovered.example"}},
		Type:      RelayTemp,
	}})

	conv.converge()
	after := mgr.ConnectedRelayIDs()

	// The union: everything from before is still connected, plus the
	// discovered relay — a discovered relay must never displace one that
	// coverage selected.
	for _, id := range before {
		assert.Contains(t, after, id, "coverage selection must be unchanged by topic signals")
	}
	assert.Contains(t, after, "wss://discovered.example")
}

// TestConvergence_KickRunsAnOutOfBandPass proves the wiped-verdict hook
// (relay-robustness ticket 06) gets its convergence inside the kick's
// own moment, not the next 5-minute tick: a Loop-running Convergence
// with a freshly-discovered coverage relay connects it after Kick
// without any tick firing, and a second Kick while one is already
// pending coalesces rather than blocks.
func TestConvergence_KickRunsAnOutOfBandPass(t *testing.T) {
	conv, mgr, view := newConvergenceSetup(t, social.NewFollowGraph(), "self")
	require.NoError(t, conv.Start())
	defer func() { require.NoError(t, conv.Stop()) }()

	// Bootstrap state: the loop's own initial pass (which runs on its
	// own goroutine) has landed.
	assert.Eventually(t, func() bool { return len(mgr.ConnectedRelayIDs()) > 0 },
		2*time.Second, 10*time.Millisecond, "loop's initial pass must connect the bootstrap set")

	// A user pin lands after Start — the loop's next tick is minutes
	// away, so only a kick can pick it up now. (A pin, not a discovered
	// coverage relay: every pass includes the pinned set, while coverage
	// selection has its own discovery cadence.)
	newRelay := Relay{ID: "wss://coverage.example", Addresses: []Address{{Addr: "wss://coverage.example", Transport: TransportWSS}}}
	view.PinRelay(newRelay)

	conv.Kick()
	assert.Eventually(t, func() bool {
		for _, id := range mgr.ConnectedRelayIDs() {
			if id == newRelay.ID {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond, "kick must converge onto the new coverage relay without a tick")

	// A second kick while the pass runs coalesces instead of blocking.
	conv.Kick()
	conv.Kick()
}

// TestConvergence_OnConvergedFiresWhenTargetSetGrows covers the ADR 0036
// replan trigger: a standing subscription plans its endpoints at subscribe
// time, so the tick on which coverage selects a NEW relay is the only moment
// it can learn about it — the follow set may already have been settled for
// hours (ticket 03's third gap: outbox knowledge arriving after the last
// follow-set change fired no replan at all).
func TestConvergence_OnConvergedFiresWhenTargetSetGrows(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	conv, mgr, view := newConvergenceSetup(t, follows, "self")
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})

	fires := 0
	unregister := conv.OnConverged(func() { fires++ })

	conv.converge()
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-alice")
	assert.Zero(t, fires, "the first pass records a baseline; a service that just started gained nothing")

	conv.converge()
	assert.Zero(t, fires, "a tick that selects the same relays must not churn the listeners")

	// A newly followed author publishes elsewhere: the target set grows.
	follows.Follow("self", "bob")
	view.SetRelayList("bob", []Relay{relayA("r-bob", RelayOutbox)})
	conv.converge()
	assert.Equal(t, 1, fires, "gaining a relay is exactly what a standing subscription must hear about")

	// Shrinking is not gaining: nothing to plan onto.
	view.SetRelayList("bob", []Relay{relayA("r-alice", RelayOutbox)})
	conv.converge()
	assert.Equal(t, 1, fires, "a relay leaving the target set is not a relay to replan onto")

	unregister()
	follows.Follow("self", "carol")
	view.SetRelayList("carol", []Relay{relayA("r-carol", RelayOutbox)})
	conv.converge()
	assert.Equal(t, 1, fires, "the unregister func must actually detach the listener")
}

// TestConvergence_OnConvergedFiresOnlyOnceTheNewRelayIsReachable pins the
// other half of the contract: a pass that could not dial its whole target set
// bails before pruning, and it must not spend the growth either — otherwise
// the pump would be told about a relay it cannot reach and never hear again.
func TestConvergence_OnConvergedFiresOnlyOnceTheNewRelayIsReachable(t *testing.T) {
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")

	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	failing := map[string]bool{"wss://r-alice-v2": true}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&selectiveFailDialer{transport: TransportWSS, failAddr: failing})

	conv := NewConvergence(mgr, view, "self", follows)
	view.SetRelayList("alice", []Relay{relayA("r-alice", RelayOutbox)})

	fires := 0
	conv.OnConverged(func() { fires++ })
	conv.converge() // baseline
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-alice")

	view.SetRelayList("alice", []Relay{relayA("r-alice-v2", RelayOutbox)})
	conv.converge()
	assert.Zero(t, fires, "an undialable relay is not yet a relay a replan could use")

	delete(failing, "wss://r-alice-v2")
	conv.converge()
	assert.Equal(t, 1, fires, "the pending growth lands on the tick that reaches the relay")

	conv.converge()
	assert.Equal(t, 1, fires, "and it is consumed, not repeated on every later tick")
}

// ─── failover (relays-as-trackers ticket 03) ──────────────────────────────────

// failoverConvergenceSetup wires a Convergence with the failover service
// attached, over a dialer whose failure set the test edits between passes —
// the "the plan was healthy, then part of it died" shape the fallback runs
// in. The plan is self's pinned r-home plus followed alice's outbox r-cov
// (two relays, so partial and whole-plan failures are distinguishable), and
// bob's list names r-friend as the learned route the ladder can fall back
// to.
func failoverConvergenceSetup(t *testing.T) (*Convergence, *ConnectionManager, *NetworkView, *Failover, *selectiveFailDialer, *int) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dialer := &selectiveFailDialer{transport: TransportWSS, failAddr: map[string]bool{}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)

	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	view.SetRelayList("alice", []Relay{relayA("r-cov", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-friend", RelayOutbox)})
	view.PinRelay(relayA("r-home", RelayOutbox))

	conv := NewConvergence(mgr, view, "self", follows)
	f := NewFailover(mgr, view, "self")
	conv.SetFailover(f)
	f.SetKick(conv.Kick)

	gained := 0
	conv.OnConverged(func() { gained++ })
	return conv, mgr, view, f, dialer, &gained
}

func TestConvergence_WholePlanFailureRunsFallbackLadder(t *testing.T) {
	conv, mgr, view, _, dialer, gained := failoverConvergenceSetup(t)

	// Pass 1: the whole plan is healthy. This is the baseline the growth
	// signal measures against.
	conv.converge()
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-home")
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-cov")

	// Pass 2: every relay in the plan dies. A real dead relay's pooled
	// connection dies with it — the stream closes and the pool evicts —
	// so the test evicts both before the pass, the way the fabric's
	// hub-stop does, and marks the addresses failed for the re-dial.
	_ = mgr.Disconnect("r-home")
	_ = mgr.Disconnect("r-cov")
	dialer.failAddr["wss://r-home"] = true
	dialer.failAddr["wss://r-cov"] = true
	conv.converge()

	// The ladder's first learned route — bob's list — is what answered,
	// and it is marked temporary: a fallback is this outage's crutch,
	// never an adoption.
	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-friend")
	assert.True(t, view.IsTemporary("r-friend"))
	assert.Equal(t, 1, *gained, "the fallback's connection is growth the pump replans on")

	// Bootstrap stayed out of it: a learned route existed and answered,
	// so the seed list was never dialed for this outage.
	for _, r := range DefaultBootstrapRelays {
		assert.NotContains(t, mgr.ConnectedRelayIDs(), r.ID,
			"bootstrap is the last rung, not the first")
	}
}

func TestConvergence_PartialFailureKeepsHealthyPlan(t *testing.T) {
	conv, mgr, view, _, dialer, gained := failoverConvergenceSetup(t)

	// Same two-pass shape: healthy first, then the pin's relay dies while
	// the followed outbox's relay stays healthy.
	conv.converge()
	require.Contains(t, mgr.ConnectedRelayIDs(), "r-home")

	_ = mgr.Disconnect("r-home")
	dialer.failAddr["wss://r-home"] = true
	conv.converge()

	// A partial failure never reaches the fallback: some target
	// connected, the healthy remainder carries the session, and nothing
	// was marked temporary.
	assert.False(t, view.IsTemporary("r-friend"),
		"the fallback ladder is for a whole-plan failure, not a partial one")
	assert.Equal(t, 0, *gained, "no fallback means no growth signal")
	assert.Contains(t, mgr.ConnectedRelayIDs(), "r-cov",
		"the healthy relay keeps the session while its plan-mate is down")
}

func TestConvergence_ProfileMovesTheCoverageBudget(t *testing.T) {
	conv, _, _, f, _, _ := failoverConvergenceSetup(t)

	assert.Equal(t, BudgetForegroundRelays, conv.relayBudget(),
		"the foreground budget is the coverage plane's own number")
	f.SetProfile(ProfileBackground)
	assert.Equal(t, BudgetBackgroundRelays, conv.relayBudget(),
		"the background posture shrinks what the next pass rebuilds to")
}
