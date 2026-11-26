package wot

// The explain read's acceptance: the decomposition the trust-breakdown
// sheet paints must be the same arithmetic the rankers read — per-sender
// rows summing to the fused total on the same day, the computeTag gate
// applied row by row, decay folded through the same day-floored clock,
// and honourable absence when there is nothing to show.
//
// Fixture helpers (clockedEngine, days) come from wot_decay_test.go.

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExplainScore_TotalEqualsGetScore(t *testing.T) {
	e, _ := clockedEngine(DefaultConfig())
	e.SetSelf("myco", "target", Evidence{R: 2, W: 1})
	e.SetSelf("myco", "alice", Evidence{R: 4, W: 0})
	e.SetSelf("myco", "bob", Evidence{R: 1, W: 1})
	e.RecalculateScores()
	require.True(t, ingestPeer(e, "alice", "myco", map[string]Evidence{"target": Evidence{R: 6, W: 0}}))
	require.True(t, ingestPeer(e, "bob", "myco", map[string]Evidence{"target": Evidence{R: 1, W: 3}}))
	e.RecalculateScores()

	ex, ok := e.ExplainScore("myco", "target")
	require.True(t, ok)

	p, found := e.GetScore("myco", "target")
	require.True(t, found)
	assert.InDelta(t, p, ex.FusedP, 1e-12, "the sheet's total must be the ranker's score")

	_, u, uFound := e.GetOpinion("myco", "target")
	require.True(t, uFound)
	assert.InDelta(t, u, ex.FusedU, 1e-12)

	require.Len(t, ex.Peers, 2)
	discA := Discount(Evidence{R: 4, W: 0}, Evidence{R: 6, W: 0})
	discB := Discount(Evidence{R: 1, W: 1}, Evidence{R: 1, W: 3})
	expectedFused := Evidence{R: 2, W: 1}.Add(discA).Add(discB)
	assert.InDelta(t, expectedFused.R, ex.Fused.R, 1e-12)
	assert.InDelta(t, expectedFused.W, ex.Fused.W, 1e-12)

	// Rows carry the same values the pipeline computed from.
	bySender := map[string]ExplainRow{}
	for _, row := range ex.Peers {
		bySender[row.SenderID] = row
	}
	alice := bySender["alice"]
	assert.InDelta(t, discA.R, alice.Discounted.R, 1e-12)
	assert.InDelta(t, discA.W, alice.Discounted.W, 1e-12)
	assert.InDelta(t, Evidence{R: 4}.P(), alice.TrustP, 1e-12)
	assert.Equal(t, Evidence{R: 6}, alice.Reported)
	bob := bySender["bob"]
	assert.InDelta(t, discB.R, bob.Discounted.R, 1e-12)
	assert.InDelta(t, Evidence{R: 1, W: 1}.P(), bob.TrustP, 1e-12)

	// Ordering: alice's discounted mass dominates bob's.
	assert.Equal(t, "alice", ex.Peers[0].SenderID)
	assert.Equal(t, "bob", ex.Peers[1].SenderID)
}

func TestExplainScore_UntrustedSenderHasNoVoice(t *testing.T) {
	e, _ := clockedEngine(DefaultConfig())
	e.SetSelf("myco", "alice", Evidence{R: 4, W: 0})
	// carol is trusted only under "paper" — enough for the ingest gate,
	// nothing for the "myco" discount weight.
	e.SetSelf("paper", "carol", Evidence{R: 4, W: 0})
	e.RecalculateScores()
	require.True(t, ingestPeer(e, "alice", "myco", map[string]Evidence{"target": Evidence{R: 6, W: 0}}))
	require.True(t, ingestPeer(e, "carol", "myco", map[string]Evidence{"target": Evidence{R: 6, W: 0}}))
	e.RecalculateScores()

	ex, ok := e.ExplainScore("myco", "target")
	require.True(t, ok)
	require.Len(t, ex.Peers, 1)
	assert.Equal(t, "alice", ex.Peers[0].SenderID,
		"a sender the owner trusts under no such tag contributes nothing, however trusted elsewhere")

	// Withdraw the last knife: no own cell, no trusted sender — the
	// position is absent, not zero.
	e.RemoveSelf("myco", "alice")
	e.RecalculateScores()
	_, ok = e.ExplainScore("myco", "target")
	assert.False(t, ok)
}

func TestExplainScore_SelfOnlyAndPeersOnly(t *testing.T) {
	// Self only: no peer traffic at all — Peers is empty, the fused total
	// is exactly the own cell.
	e, _ := clockedEngine(DefaultConfig())
	e.SetSelf("myco", "target", Evidence{R: 2, W: 1})
	ex, ok := e.ExplainScore("myco", "target")
	require.True(t, ok)
	assert.Equal(t, Evidence{R: 2, W: 1}, ex.Own)
	assert.Empty(t, ex.Peers)
	assert.Equal(t, Evidence{R: 2, W: 1}, ex.Fused)
	assert.InDelta(t, Evidence{R: 2, W: 1}.P(), ex.FusedP, 1e-12)

	// Peers only: the own cell never existed — Mass 0 is the honest
	// absence the sheet must show, and the fused total is the one
	// discounted row alone.
	e2, _ := clockedEngine(DefaultConfig())
	e2.SetSelf("myco", "alice", Evidence{R: 4, W: 0})
	e2.RecalculateScores()
	require.True(t, ingestPeer(e2, "alice", "myco", map[string]Evidence{"target": Evidence{R: 6, W: 0}}))
	e2.RecalculateScores()
	ex2, ok := e2.ExplainScore("myco", "target")
	require.True(t, ok)
	assert.Zero(t, ex2.Own.Mass())
	require.Len(t, ex2.Peers, 1)
	assert.Equal(t, ex2.Peers[0].Discounted, ex2.Fused)
}

func TestExplainScore_AbsentHonest(t *testing.T) {
	e, _ := clockedEngine(DefaultConfig())
	_, ok := e.ExplainScore("myco", "nobody")
	assert.False(t, ok)
	// A sender's report with no owner trust anywhere and no own cell:
	// still absent — the ingest gate is not a position.
	e.SetSelf("paper", "alice", Evidence{R: 4})
	e.RecalculateScores()
	require.True(t, ingestPeer(e, "alice", "paper", map[string]Evidence{"nobody": Evidence{R: 6}}))
	e.RecalculateScores()
	_, ok = e.ExplainScore("myco", "nobody")
	assert.False(t, ok)
}

func TestExplainScore_DecayFlowsThroughTheSplit(t *testing.T) {
	e, clk := clockedEngine(DefaultConfig())
	e.SetSelf("myco", "target", Evidence{R: 2, W: 0})
	e.SetSelf("myco", "alice", Evidence{R: 2, W: 0})
	e.RecalculateScores()
	require.True(t, ingestPeer(e, "alice", "myco", map[string]Evidence{"target": Evidence{R: 6, W: 0}}))
	e.RecalculateScores()

	// One whole half-life on: the own cell halves, the discount weight
	// halves, the peer cell's stamp halves its mass too — and the split's
	// total still equals GetScore — day-floored decay makes
	// same-instants exact.
	*clk = days(180)
	ex, ok := e.ExplainScore("myco", "target")
	require.True(t, ok)
	assert.InDelta(t, 1.0, ex.Own.R, 1e-12, "180 days in, the own 2-mass cell reads half")
	expectedTrust := Evidence{R: 1, W: 0}
	assert.InDelta(t, expectedTrust.P(), ex.Peers[0].TrustP, 1e-12)
	// The wire cell ages from its own stamp now (trust-share-slices): the
	// report the split shows is the decayed {3,0}, not the raw {6,0}.
	expectedDisc := Discount(expectedTrust, Evidence{R: 3, W: 0})
	assert.InDelta(t, expectedDisc.R, ex.Peers[0].Discounted.R, 1e-12)

	// Without a recheck the materialised cache still carries yesterday's
	// frozen discounts: GetScore reads the stale glass while the split
	// counts today's weights — the documented day-rollover drift, pinned
	// to both hand-computed totals so a future "fix this" can see which
	// number is which kind of stale and which is current.
	pFrozen, found := e.GetScore("myco", "target")
	require.True(t, found)
	assert.InDelta(t, 3.2/4.2, pFrozen, 1e-12, "cache: own decayed + yesterday's discount (frozen at t0)")
	assert.InDelta(t, 2.5/3.5, ex.FusedP, 1e-12,
		"split: own, discount weight, and peer cell all decayed to now")
	assert.NotEqual(t, ex.FusedP, pFrozen)

	// The convergence read: any RecalculateScores (an ingest, an own
	// write, or the module's deliberate recalc before explaining) re-seals
	// the cache at the same decay instant the split already uses, and the
	// two reads agree again — exactly.
	e.RecalculateScores()
	ex, ok = e.ExplainScore("myco", "target")
	require.True(t, ok)
	pNow, found := e.GetScore("myco", "target")
	require.True(t, found)
	assert.InDelta(t, pNow, ex.FusedP, 1e-12, "after any recalc the sheet's total is the ranker's score")
}

func TestExplainScore_RowOrderTiesBySenderID(t *testing.T) {
	e, _ := clockedEngine(DefaultConfig())
	e.SetSelf("myco", "zed", Evidence{R: 4, W: 0})
	e.SetSelf("myco", "bee", Evidence{R: 4, W: 0})
	e.RecalculateScores()
	for _, name := range []string{"zed", "bee"} {
		require.True(t, ingestPeer(e, name, "myco", map[string]Evidence{"target": Evidence{R: 6, W: 0}}))
	}
	e.RecalculateScores()
	ex, ok := e.ExplainScore("myco", "target")
	require.True(t, ok)
	require.Len(t, ex.Peers, 2)
	assert.Equal(t, "bee", ex.Peers[0].SenderID, "tied masses order by sender ID")
	assert.Equal(t, "zed", ex.Peers[1].SenderID)
}
