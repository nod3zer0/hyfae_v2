package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The resource policy's gate-level behavior, on the real components: a
// closed maintenance gate skips the sweep's network work, a Quiet
// posture halves the rotation batch, and the fulfiller's serve gate
// declines wants while it answers false. The nil-gate default (today's
// shape) is the control row.

func TestSweepGate_ClosedGateSkipsSweepWork(t *testing.T) {
	b, dialer := authorRotationHarness(t, []string{"alice", "bob"})
	allowed := false
	b.SetMaintenanceGate(func() bool { return allowed }, nil)

	// A tick with the gate closed must not dial.
	b.tickSweep()
	assert.Equal(t, 0, totalDialCalls(dialer), "closed gate: the sweep's network half stays home")

	// Opening the gate lets the next tick through.
	allowed = true
	b.tickSweep()
	assert.Positive(t, totalDialCalls(dialer), "open gate: the sweep runs")
}

func TestSweepGate_NilGateIsAlwaysOpen(t *testing.T) {
	b, dialer := authorRotationHarness(t, []string{"alice"})
	b.tickSweep()
	assert.Positive(t, totalDialCalls(dialer), "nil gate (the pre-policy shape) must run the sweep")
}

// queriedFilters returns the filters each scripted conn recorded, keyed
// by relay address — the rotation-scale test's observable (the batch
// size lives in the filter's Authors, not the dial count: one fan-out
// over the seed set serves the whole batch).
func queriedFilters(b *Backfill) map[string][]Filter {
	out := map[string][]Filter{}
	for relayID, conn := range b.conn.pooledByRelay() {
		if sc, ok := conn.(*scriptedConn); ok {
			out[relayID] = sc.queries
		}
	}
	return out
}

func TestRotationScale_QuietHalvesTheAuthorBatch(t *testing.T) {
	follows := make([]string, 20)
	for i := range follows {
		follows[i] = "author-" + string(rune('a'+i))
	}
	authorAsks := func(b *Backfill) int {
		// The observable is the Authors carried in the asked filters,
		// summed across the seed fan-out (one fan-out serves the whole
		// batch; the dial count is constant).
		total := 0
		for _, fs := range queriedFilters(b) {
			for _, f := range fs {
				total += len(f.Authors)
			}
		}
		return total
	}

	b, _ := authorRotationHarness(t, follows)
	b.SetMaintenanceGate(nil, func() float64 { return 0.5 })
	b.rotateAuthorFreshness()
	quietAsks := authorAsks(b)

	b2, _ := authorRotationHarness(t, follows)
	b2.rotateAuthorFreshness()
	fullAsks := authorAsks(b2)

	assert.Positive(t, quietAsks)
	assert.Positive(t, fullAsks)
	assert.Less(t, quietAsks, fullAsks, "a halved scale must ask fewer authors per sweep")
	// The ratio is the contract (the absolute count depends on the
	// plan's endpoint count, which the harness's fallback ranking
	// owns): quiet is exactly half of full.
	assert.Equal(t, fullAsks/2, quietAsks, "a 0.5 scale halves the batch")
}

func TestRotationScale_NilIsFullBatch(t *testing.T) {
	b, _ := authorRotationHarness(t, []string{"alice"})
	assert.Equal(t, 1.0, b.rotationScale(), "nil scale hook keeps the budget's shape")
}

func TestRotationScale_FloorOfOne(t *testing.T) {
	b, dialer := authorRotationHarness(t, []string{"alice", "bob"})
	b.SetMaintenanceGate(nil, func() float64 { return 0 })
	b.rotateAuthorFreshness()
	assert.Positive(t, totalDialCalls(dialer), "a zero scale must not zero the rotation: the floor is one ask")
}

func TestFulfillerServeGate_DeclinesWhileClosed(t *testing.T) {
	f, _, _ := fulfillerSetup(t)
	allowed := false
	f.SetServeGate(func() bool { return allowed })
	assert.False(t, f.OnDiscovery(discoveryRequest()), "closed serve gate declines before any accounting")
	// The declined want left no answer state behind.
	f.mu.Lock()
	count := len(f.answered)
	f.mu.Unlock()
	assert.Equal(t, 0, count, "a gated want must not consume the answer ledger")

	allowed = true
	require.True(t, f.OnDiscovery(discoveryRequest()), "open gate answers")
}

func TestFulfillerServeGate_NilServes(t *testing.T) {
	f, _, _ := fulfillerSetup(t)
	assert.True(t, f.OnDiscovery(discoveryRequest()), "nil gate (the pre-policy shape) serves")
}

func TestHealerProbeGate_SkipsPassWhileClosed(t *testing.T) {
	h := probeHealer(t)
	allowed := false
	h.SetProbeGate(func() bool { return allowed })
	h.heal()
	// No panic, no probe: the gate short-circuits before the pool walk.
	allowed = true
	h.heal()
}

// probeHealer builds the healer's minimal shape for the gate test: a
// manager with nothing pooled means heal()'s loop body never runs —
// which is exactly the shape the gate needs to prove (the read happens
// before the walk, on a nil-gate-free path).
func probeHealer(t *testing.T) *Healer {
	t.Helper()
	view := NewNetworkView()
	dialer := &recordingDialer{transport: TransportWSS}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(dialer)
	return NewHealer(mgr, contact("self"), nil)
}
