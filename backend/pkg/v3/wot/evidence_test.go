package wot

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── Ticket 02 acceptance: evidence representation, pinned by hand ────────────
//
// Every expectation below is hand-computed from the adopted parameters
// (sources.md §2 / ADR 0039): prior weight W = 2 forced by the book
// (Beta(1,1) ↔ vacuous opinion at a = ½, pp.27-28), base rate a = ½,
// mapping b = r/(r+w+W), d = w/(r+w+W), u = W/(r+w+W) (Def 3.3, Eq 3.11,
// p.28), projected probability P = b + a·u (Eq 3.2, p.24), and one
// evidence unit per rating of quality q (r += q, w += 1−q).

// One rating of 0.8: r = 0.8, w = 0.2, mass 1 — so u = 2/3, P = 0.6.
func TestEvidence_QualityCarriesConfidenceNotCertaintyAtNeutral(t *testing.T) {
	neutral := FromLean(0.5, 1)
	assert.Equal(t, Evidence{}, neutral, "0.5 says no positive or negative judgment")
	_, _, uncertainty := neutral.Opinion()
	assert.InDelta(t, 1.0, uncertainty, eps, "neutral must stay maximally uncertain")

	assert.Equal(t, Evidence{R: 0.5}, FromLean(0.75, 1))
	assert.Equal(t, Evidence{W: 0.5}, FromLean(0.25, 1))
	assert.Equal(t, Evidence{R: 2}, FromLean(1, 2))
	assert.Equal(t, Evidence{W: 2}, FromLean(0, 2))

	conflicted := FromLean(1, 1).Add(FromLean(0, 1))
	assert.Equal(t, Evidence{R: 1, W: 1}, conflicted, "strong contrary judgments must not cancel into neutral")
}

func TestEvidence_OneRatingKeepsMostlyUncertainty(t *testing.T) {
	ev := FromLean(0.8, 1)
	assert.InDelta(t, 0.6, ev.R, eps)
	assert.InDelta(t, 0.0, ev.W, eps)

	b, d, u := ev.Opinion()
	assert.InDelta(t, 0.6/2.6, b, eps)
	assert.InDelta(t, 0.0, d, eps)
	assert.InDelta(t, 2.0/2.6, u, eps)
	assert.InDelta(t, 8.0/13, ev.P(), eps, "P = b + a·u under the unchanged prior")
}

// Forty ratings of 0.8: same lean, but u collapses to 2/42 and P
// approaches the lean — the sentence ticket 02 buys: the lean no longer
// pretends to be certain after one sample, and no longer pretends to be
// uncertain after forty.
func TestEvidence_FortyRatingsConvergeToTheLean(t *testing.T) {
	ev := FromLean(0.8, 40)
	b, d, u := ev.Opinion()
	assert.InDelta(t, 24.0/26, b, eps)
	assert.InDelta(t, 0.0, d, eps)
	assert.InDelta(t, 2.0/26, u, eps, "forty ratings of directional confidence 0.6 carry mass 24")
	assert.InDelta(t, 25.0/26, ev.P(), eps)

	// These judgments are all on the positive side. Decay must preserve
	// that direction, not preserve the raw quality control's numeric value.
	assert.InDelta(t, 1.0, ev.R/ev.Mass(), eps)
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
	fused := FromLean(0.8, 25).Add(FromLean(0.6, 15))
	whole := FromLean((0.8*25+0.6*15)/40, 40)
	assert.InDelta(t, whole.R, fused.R, eps)
	assert.InDelta(t, whole.W, fused.W, eps)
	assert.InDelta(t, whole.P(), fused.P(), eps)
}

// A manual override is pseudo-evidence at strength E = 4 (ADR 0039):
// trust t writes r = t·E, w = (1−t)·E.
func TestEvidence_ManualOverrideKeepsDirectionalConfidence(t *testing.T) {
	ev := FromLean(0.75, OverrideMass)
	assert.InDelta(t, 2.0, ev.R, eps)
	assert.InDelta(t, 0.0, ev.W, eps)
	assert.InDelta(t, 2.0, ev.Mass(), eps)
	assert.InDelta(t, (2.0+1)/(2.0+2), ev.P(), eps)
}

// Forgetting acts on mass (Eq 16.5-16.6, p.293): scaling the counts
// regresses the opinion toward the base rate — the lean is preserved,
// certainty is not.
func TestEvidence_ScaleRegressesTowardBaseRate(t *testing.T) {
	ev := FromLean(0.8, 40)
	decayed := ev.Scale(0.5)
	assert.InDelta(t, 1.0, decayed.R/decayed.Mass(), eps, "positive direction survives decay")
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
	got := Discount(leanEv(0.8), leanEv(0.7))
	assert.InDelta(t, 21.0/11.0, got.R, eps)
	assert.InDelta(t, 7.0/11.0, got.W, eps)

	// No trust in the reporter → nothing contributes.
	got = Discount(Evidence{}, leanEv(0.7))
	assert.InDelta(t, 0.0, got.Mass(), eps)

	// Discounting never inflates a count: r′ ≤ r and w′ ≤ w for any
	// finite trust and report (u′ ≥ bT·u).
	for _, trust := range []Evidence{leanEv(0.3), leanEv(0.6), leanEv(0.9), {R: 40, W: 2}} {
		for _, report := range []Evidence{leanEv(0.2), leanEv(0.5), leanEv(0.9), {W: 100}} {
			got = Discount(trust, report)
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
	assert.InDelta(t, 8.0/13, p, eps)
	assert.InDelta(t, 10.0/13, u, eps)

	// Trust ⟨0.6/2.6, 0, 2/2.6⟩ discounts bob's report ⟨0.6, 0.2, 0.2⟩
	// to b′ = 9/65, d′ = 3/65, u′ = 53/65; dave fuses alone →
	// P = 71/130, u = 53/65.
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.7)}})
	e.RecalculateScores()
	p, u, found = e.GetOpinion("go", "dave")
	require.True(t, found)
	assert.InDelta(t, 71.0/130, p, eps)
	assert.InDelta(t, 53.0/65, u, eps)

	_, _, found = e.GetOpinion("go", "nobody")
	assert.False(t, found, "an unknown node has no opinion at all")
}

// FromQualitySummary preserves the ratings table's dedup invariant: the
// summary IS the sum — recomputing it (after a re-rating replaced the
// row) cannot double-count a post.
func TestEvidence_SummaryRecomputeIsIdempotent(t *testing.T) {
	first := FromLean(0.8, 3)
	// Author re-rated every one of the 3 posts at 0.2 instead.
	after := FromLean(0.2, 3)
	assert.InDelta(t, 1.8, first.Mass(), eps)
	assert.InDelta(t, 1.8, after.Mass(), eps)
	assert.InDelta(t, (1.8+1)/3.8, first.P(), eps)
	assert.InDelta(t, 1.0/3.8, after.P(), eps)
}

