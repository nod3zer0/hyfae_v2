package post

import (
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// qualityProjection is one post's viewer-specific quality summary
// (subjective-logic ticket 15): the confidence-weighted fusion of the
// rater rows the viewer's own WoT engine can vouch for, kept strictly
// separate from the crowd mean (RatingSummary.AvgQuality) — two named
// answers to two different questions, never silently interchanged.
type qualityProjection struct {
	// P is the fused projection with base rate 0.5: b + 0.5·u. With
	// no qualified evidence it is exactly 0.5 — neutral by
	// construction, never "bad" — and Qualified says which it is.
	P float64
	// Qualified is whether any rater row survived with non-zero
	// confidence mass: the QualityFound marker the ticket demands, so
	// "P=0.5" is never mistaken for "measured mediocre" nor hidden as
	// "nothing known" without saying so.
	Qualified bool
	// Mass is the total fused evidence (R+W) behind the projection:
	// how much actually-vouched judgment went in, distinct from
	// NumRaters (raw rows, including self- and unknown-rater rows).
	Mass float64
	// Raters is the count of rows that contributed: raw crowd count
	// minus self-ratings minus zero-confidence raters.
	Raters int
}

// qualityPriorMass is the base-rate prior the fusion adds: 2 units of
// neutral opinion, so a single rater cannot swing P to its extreme
// (one top-quality rating from a fully-confident trusted rater lands
// well above 0.5 but far from 1.0 — evidence must accumulate).
const qualityPriorMass = 2.0

// projectQuality folds the per-rater rows into the viewer-specific
// projection (subjective-logic ticket 15, the whole ticket):
//
//	(R, W) = Σᵢ cᵢ · FromLean(qᵢ, 1)   with cᵢ = 1 − uᵢ,tag
//	b = R/(R+W+2), d = W/(R+W+2), u = 2/(R+W+2), P = b + 0.5·u
//
// Rules the research note pins, enforced here:
//
//   - Self-ratings never contribute external quality (rater == post
//     author): a rating the post's author gave their own work is a
//     preference, not validation — excluded, not counted neutral.
//   - The rater's confidence is the viewer's WoT uncertainty for that
//     rater under the post's STRONGEST matching tag (the same
//     any-of-selection authorTrust applies to scores), falling back
//     to the overall opinion; an absent rater has c=0, which is "no
//     demonstrated option-relevant credibility", never "bad rater".
//   - One post, one row per rater (the repository's
//     latest-valid-revision key) — no double accreditation, and a
//     wide tag set never double-counts a rater: the confidence is
//     selected once, by the strongest tag.
//   - m=1 per rater: FromLean's lean maps the directional judgment,
//     unit mass keeps every surviving rater's vote the same size
//     before confidence scales it.
//
// A nil engine (no trust store configured) is the pre-ticket crowd
// behavior, not a zero-confidence projection: without a viewer engine
// there is no viewer projection to compute, and the caller keeps the
// crowd mean — named, not silent.
func projectQuality(rows []repository.QualityRating, engine *wot.WoTEngine, tagSet []string, postAuthor string) qualityProjection {
	var r, w float64
	contributors := 0
	for _, row := range rows {
		if row.RaterPubkey == postAuthor {
			continue // self-assessment is a preference, never external quality
		}
		c := raterConfidence(engine, tagSet, row.RaterPubkey)
		if c <= 0 {
			continue // unknown is unqualified, not distrusted
		}
		evidence := wot.FromLean(row.Quality, 1)
		r += c * evidence.R
		w += c * evidence.W
		contributors++
	}
	if contributors == 0 {
		return qualityProjection{P: 0.5, Qualified: false}
	}
	total := r + w + qualityPriorMass
	return qualityProjection{
		P:         r/total + 0.5*(qualityPriorMass/total),
		Qualified: true,
		Mass:      r + w,
		Raters:    contributors,
	}
}

// raterConfidence is the viewer's confidence in one rater under the
// post's tag set: the strongest matching tag's 1−u (the same
// any-of-selection authorTrust applies to scores), falling back to
// the overall opinion when no tag knows the rater. Absent raters get
// 0 — unknown is not distrusted, it is unqualified. A nil engine
// qualifies nobody, which is why a nil engine's caller keeps the
// crowd mean instead of this projection.
func raterConfidence(engine *wot.WoTEngine, tagSet []string, rater string) float64 {
	if engine == nil {
		return 0
	}
	bestP, bestU := -1.0, 0.0
	found := false
	for _, tag := range tagSet {
		if p, u, ok := engine.GetOpinion(tag, rater); ok && (!found || p > bestP) {
			bestP, bestU, found = p, u, true
		}
	}
	if found {
		return 1 - bestU
	}
	if _, u, ok := engine.GetOpinion("", rater); ok {
		return 1 - u
	}
	return 0
}
