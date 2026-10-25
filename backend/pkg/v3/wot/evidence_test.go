package wot

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── Ticket 02 acceptance: evidence representation, pinned by hand ────────────
//
// Every expectation below is hand-computed from the adopted parameters
// (sources.md §2 / ADR 0038): prior weight W = 2 forced by the book
// (Beta(1,1) ↔ vacuous opinion at a = ½, pp.27-28), base rate a = ½,
// mapping b = r/(r+w+W), d = w/(r+w+W), u = W/(r+w+W) (Def 3.3, Eq 3.11,
// p.28), projected probability P = b + a·u (Eq 3.2, p.24), and one
// evidence unit per rating of quality q (r += q, w += 1−q).

// One rating of 0.8: r = 0.8, w = 0.2, mass 1 — so u = 2/3, P = 0.6.
func TestEvidence_OneRatingKeepsMostlyUncertainty(t *testing.T) {
	ev := FromQualitySummary(0.8, 1)
	assert.InDelta(t, 0.8, ev.R, eps)
	assert.InDelta(t, 0.2, ev.W, eps)

	b, d, u := ev.Opinion()
	assert.InDelta(t, 0.8/3, b, eps)
	assert.InDelta(t, 0.2/3, d, eps)
	assert.InDelta(t, 2.0/3, u, eps, "one rating: u = W/(1+W) = 2/3")
	assert.InDelta(t, 0.6, ev.P(), eps, "P = (0.8 + a·W)/(1+W) = 1.8/3")
}

// Forty ratings of 0.8: same lean, but u collapses to 2/42 and P
// approaches the lean — the sentence ticket 02 buys: the lean no longer
// pretends to be certain after one sample, and no longer pretends to be
// uncertain after forty.
func TestEvidence_FortyRatingsConvergeToTheLean(t *testing.T) {
	ev := FromQualitySummary(0.8, 40)
	b, d, u := ev.Opinion()
	assert.InDelta(t, 32.0/42, b, eps)
	assert.InDelta(t, 8.0/42, d, eps)
	assert.InDelta(t, 2.0/42, u, eps, "forty ratings: u = W/(40+W) ≈ 0.048")
	assert.InDelta(t, 33.0/42, ev.P(), eps)

	// Both histories share the same lean r/(r+w) = 0.8 — what differs is
	// how sure we are of it, which only u carries.
	assert.InDelta(t, 0.8, ev.R/ev.Mass(), eps)
}

// The vacuous case: P = a = ½ exactly — and a genuinely balanced history
// reads the same ½. Only u tells "we know nothing" apart from "we know
// it's a coin flip", which is why the star can never again confuse the
// two. This is the explicit acceptance sentence of ticket 02.
func TestEvidence_VacuousEqualsBaseRateOnlyViaU(t *testing.T) {
	vacuous := Evidence{}
	balanced := Evidence{R: 10, W: 10}

	assert.InDelta(t, BaseRate, vacuous.P(), eps, "no evidence reads exactly a = 0.5")
	assert.InDelta(t, BaseRate, balanced.P(), eps, "balanced history reads the same 0.5")

	_, _, uVacuous := vacuous.Opinion()
	_, _, uBalanced := balanced.Opinion()
	assert.InDelta(t, 1.0, uVacuous, eps)
	assert.InDelta(t, 2.0/22, uBalanced, eps)
	assert.Greater(t, uVacuous, uBalanced, "u is the only thing that distinguishes them")
}

// Cumulative fusion is count addition (Theorem 12.2, p.227): fusing two
// independent testimonies adds their counts, identical to one combined
// history.
func TestEvidence_AddIsTheoremTwelveTwo(t *testing.T) {
	fused := FromQualitySummary(0.8, 25).Add(FromQualitySummary(0.6, 15))
	whole := FromQualitySummary((0.8*25+0.6*15)/40, 40)
	assert.InDelta(t, whole.R, fused.R, eps)
	assert.InDelta(t, whole.W, fused.W, eps)
	assert.InDelta(t, whole.P(), fused.P(), eps)
}

// A manual override is pseudo-evidence at strength E = 4 (ADR 0038):
// trust t writes r = t·E, w = (1−t)·E.
func TestEvidence_OverrideMassIsTwoPriors(t *testing.T) {
	ev := FromLean(0.75, OverrideMass)
	assert.InDelta(t, 3.0, ev.R, eps)
	assert.InDelta(t, 1.0, ev.W, eps)
	assert.InDelta(t, OverrideMass, ev.Mass(), eps)
	assert.InDelta(t, (3.0+1)/(4.0+2), ev.P(), eps)
}

// Forgetting acts on mass (Eq 16.5-16.6, p.293): scaling the counts
// regresses the opinion toward the base rate — the lean is preserved,
// certainty is not.
func TestEvidence_ScaleRegressesTowardBaseRate(t *testing.T) {
	ev := FromLean(0.8, 40)
	decayed := ev.Scale(0.5)
	assert.InDelta(t, 0.8, decayed.R/decayed.Mass(), eps, "lean survives decay")
	assert.Greater(t, decayed.Mass(), 0.0)
	assert.Less(t, decayed.Mass(), ev.Mass())
	_, _, u := decayed.Opinion()
	_, _, uBefore := ev.Opinion()
	assert.Greater(t, u, uBefore, "decay converts belief into uncertainty")
	assert.Greater(t, ev.P(), decayed.P(), "P regresses toward ½")
	assert.Greater(t, decayed.P(), BaseRate)
}

// discount is Def 14.6 (uncertainty-favouring trust discounting, p.256)
// in evidence space; the shape pin: trust ⟨0.7, 0.1, 0.2⟩ discounts
// report ⟨0.6, 0.2, 0.2⟩ to ⟨0.42, 0.14, 0.44⟩ → counts (r′, w′) =
// (2·0.42/0.44, 2·0.14/0.44) = (21/11, 7/11) under the shared W = 2.
func TestDiscount_Def14_6Shape(t *testing.T) {
	got := discount(leanEv(0.8), leanEv(0.7))
	assert.InDelta(t, 21.0/11.0, got.R, eps)
	assert.InDelta(t, 7.0/11.0, got.W, eps)

	// No trust in the reporter → nothing contributes.
	got = discount(Evidence{}, leanEv(0.7))
	assert.InDelta(t, 0.0, got.Mass(), eps)

	// Discounting never inflates a count: r′ ≤ r and w′ ≤ w for any
	// finite trust and report (u′ ≥ bT·u).
	for _, trust := range []Evidence{leanEv(0.3), leanEv(0.6), leanEv(0.9), {R: 40, W: 2}} {
		for _, report := range []Evidence{leanEv(0.2), leanEv(0.5), leanEv(0.9), {W: 100}} {
			got = discount(trust, report)
			assert.LessOrEqual(t, got.R, report.R+eps)
			assert.LessOrEqual(t, got.W, report.W+eps)
		}
	}
}

// The read side exposes u next to every P — and a peer-only position
// carries its real discounted uncertainty (ticket 03 fuses).
func TestEngine_GetOpinionReadSide(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", FromLean(0.8, 1))
	e.RecalculateScores()

	p, u, found := e.GetOpinion("go", "bob")
	require.True(t, found)
	assert.InDelta(t, 0.6, p, eps)
	assert.InDelta(t, 2.0/3, u, eps)

	// Trust ⟨0.8/3, 0.2/3, 2/3⟩ discounts bob's report ⟨0.6, 0.2, 0.2⟩
	// to b′ = 0.16, d′ = 0.16/3, u′ = 2.36/3; dave fuses alone →
	// P = b′+½u′, u = u′. (Ticket 02's interim reported u = 1 here.)
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.7)}})
	e.RecalculateScores()
	p, u, found = e.GetOpinion("go", "dave")
	require.True(t, found)
	assert.InDelta(t, 0.16+(2.36/3)/2, p, eps)
	assert.InDelta(t, 2.36/3, u, eps)

	_, _, found = e.GetOpinion("go", "nobody")
	assert.False(t, found, "an unknown node has no opinion at all")
}

// FromQualitySummary preserves the ratings table's dedup invariant: the
// summary IS the sum — recomputing it (after a re-rating replaced the
// row) cannot double-count a post.
func TestEvidence_SummaryRecomputeIsIdempotent(t *testing.T) {
	first := FromQualitySummary(0.8, 3)
	// Author re-rated every one of the 3 posts at 0.2 instead.
	after := FromQualitySummary(0.2, 3)
	assert.InDelta(t, 3.0, first.Mass(), eps)
	assert.InDelta(t, 3.0, after.Mass(), eps)
	assert.InDelta(t, (2.4+1)/5, first.P(), eps)
	assert.InDelta(t, (0.6+1)/5, after.P(), eps)
}

// Backfill parity, by hand: three compass ratings of the same author in
// one tag — qualities 1.0, 0.5, 0.0 — mean r = 1.5, w = 1.5, exactly
// what replaying the rows one by one produces, so a corpus backfill and
// a live accrual land on the same position.
func TestEvidence_RatingReplayMatchesSummary(t *testing.T) {
	qualities := []float64{1.0, 0.5, 0.0}
	sum, n := 0.0, 0
	replayed := Evidence{}
	for _, q := range qualities {
		sum += q
		n++
		replayed = replayed.Add(FromLean(q, 1))
	}
	summarised := FromQualitySummary(sum/float64(n), n)
	require.InDelta(t, summarised.R, replayed.R, eps)
	require.InDelta(t, summarised.W, replayed.W, eps)
}
