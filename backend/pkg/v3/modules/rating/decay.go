package rating

// decay.go concentrates ticket 08's forgetting discipline for the
// rating module: the module clock every write stamps and every
// recompute decays against, and the two decayed-aggregate helpers the
// trust recomputing sites share.
//
// The full pattern (sources.md §2; the wot package's Decayed):
//   - a ratings-table row committed at t contributes its unit of
//     testimony scaled by 2^(-(now-t)/half-life);
//   - a self-vector cell recompute therefore sums PER-ROW decayed
//     units (never the pooled average — pooling erases ages);
//   - the written cell stamps now (applyTrust does), so reads continue
//     decaying from the stamp — provably identical to re-decaying
//     every row, as the wot decay tests pin.

import (
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// Now is the rating module's clock: every self-vector stamp (via
// applyTrust), every recompute's decay horizon, and — through
// Provision's SetNow wiring — the live engine's read-time decay all
// read it. Exported so tests (ticket 08: forgetting without wall-clock
// waits) and the hyfsim can substitute an advancing clock. Rebind it
// before constructing or re-provisioning the engines whose timeline it
// should be; nothing here synchronizes a reassignment against a
// running module — same caveat TrustShareDebounce documents.
var Now = time.Now

// decayedQualityEvidence pools one (rater, author, tag) compass history
// into mechanism-B evidence, each rating decayed from its own commit
// time. A directional quality contributes only its asserted side, scaled
// by distance from neutral: r += (2q−1)·f_i above 0.5 and
// w += (1−2q)·f_i below it. Exactly neutral quality is an abstention,
// not a unit whose base-rate prior is arbitrarily split into r and w.
func decayedQualityEvidence(points []repository.QualityPoint, now time.Time) wot.Evidence {
	ev := wot.Evidence{}
	for _, p := range points {
		ev = ev.Add(wot.Decayed(wot.FromLean(p.Quality, 1), time.Unix(p.CreatedAt, 0), now))
	}
	return ev
}

// pairEvidenceAt is one mechanism-A (prediction, truth) pair aged to
// now: mass m scaled by the half-life factor counting from when the
// pair's newer half was committed (endorsement and verdict become a
// Bernoulli trial only once both exist).
func pairEvidenceAt(p repository.EndorserAlignment, now time.Time) (mass, matched float64) {
	// A neutral prediction or truth has no side to agree or disagree
	// with. It is not a mismatched trial, and must not manufacture w.
	if p.EndorserAgreement == 0 || p.SelfQuality == 0.5 {
		return 0, 0
	}
	m := implicitPairMass
	if p.EndorserSource == repository.RatingSourceCompass {
		m = implicitCompassPairMass
	}
	at := p.EndorserCreatedAt
	if p.SelfCreatedAt > at {
		at = p.SelfCreatedAt
	}
	f := m * wot.DecayFactor(time.Unix(at, 0), now)
	if p.EndorserAgreement*(2*p.SelfQuality-1) > 0 { // same-side-of-neutral check
		return f, f
	}
	return f, 0
}
