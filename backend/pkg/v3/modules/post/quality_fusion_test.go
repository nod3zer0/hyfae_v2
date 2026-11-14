package post

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// quality_fusion_test.go pins subjective-logic ticket 15's fold: the
// viewer's confidence in each rater weights that rater's quality mass,
// self-ratings never count as external validation, unknown raters are
// unqualified (not distrusted), and thin evidence is honest about
// being thin (P=0.5 unqualified, compressed P when qualified, never a
// fake extreme). The feed-order consequences of the compression are
// pinned in feed_builder_test.go's updated scale tests.

func rowsOf(qualities ...float64) []repository.QualityRating {
	out := make([]repository.QualityRating, len(qualities))
	for i := range qualities {
		out[i] = repository.QualityRating{RaterPubkey: raterKey(i), Quality: qualities[i]}
		out[i].AuthorPubkey = "post-author"
	}
	return out
}

func raterKey(i int) string {
	return string(rune('a'+i%26)) + "-rater-key"
}

// engineWith returns a viewer engine whose self vector vouches for the
// named peers overall (lean 1.0, mass 18 — full trust, high certainty,
// c≈0.9), with RecalculateScores run so the opinions are readable.
func engineWith(peers ...string) *wot.WoTEngine {
	eng := wot.NewWoTEngine(wot.Config{})
	for _, peer := range peers {
		eng.SetSelf("", peer, wot.FromLean(1.0, 18.0))
	}
	eng.RecalculateScores()
	return eng
}

// TestProjectQuality_TrustedRaterOutweighsUnknowns: one vouched 0.9
// rating beats five unknown 0.1 ratings — the old crowd mean (0.33)
// would rank the post below-floor; the projection (evidence from the
// only rater the viewer can vouch for) ranks it well above 0.5.
func TestProjectQuality_TrustedRaterOutweighsUnknowns(t *testing.T) {
	rows := append(rowsOf(0.1, 0.1, 0.1, 0.1, 0.1), repository.QualityRating{
		RaterPubkey: "trusted", AuthorPubkey: "post-author", Quality: 0.9,
	})
	proj := projectQuality(rows, engineWith("trusted"), nil, "post-author")

	if !proj.Qualified {
		t.Fatal("a vouched rater qualifies the projection")
	}
	if proj.P <= 0.55 {
		t.Fatalf("projection P = %.3f, want the trusted 0.9 rating to lift it well above neutral (five unknown 0.1s contribute nothing)", proj.P)
	}
	if proj.Raters != 1 {
		t.Fatalf("contributors = %d, want exactly the one vouched rater", proj.Raters)
	}
}

// TestProjectQuality_SelfRatingNeverValidates: the author's own rating
// is excluded entirely — not neutral, not downweighted: a preference
// is not evidence of external quality.
func TestProjectQuality_SelfRatingNeverValidates(t *testing.T) {
	rows := []repository.QualityRating{
		{RaterPubkey: "post-author", AuthorPubkey: "post-author", Quality: 0.99},
	}
	// Even fully trusted as a peer, the self-row is excluded.
	proj := projectQuality(rows, engineWith("post-author"), nil, "post-author")
	if proj.Qualified {
		t.Fatal("a self-rating qualified the external-quality projection")
	}
	if proj.P != 0.5 {
		t.Fatalf("unqualified P = %v, want the honest neutral 0.5", proj.P)
	}
}

// TestProjectQuality_NilEngineIsCrowdBehavior: with no trust store
// there is no viewer projection at all — qualified=false, so the feed
// keeps the crowd mean (named in the builder, not silently swapped).
func TestProjectQuality_NilEngineIsCrowdBehavior(t *testing.T) {
	proj := projectQuality(rowsOf(0.9, 0.9), nil, nil, "post-author")
	if proj.Qualified {
		t.Fatal("nil engine qualified a projection — nothing can be vouched for without a trust graph")
	}
}

// TestProjectQuality_UnknownRatersAreUnqualifiedNotDistrusted: unknown
// raters' 0.1s do not become evidence (unqualified), but they also do
// not drag the projection down — the caller keeps the crowd's whole
// behavior, the "existing benefit-of-the-doubt" rule.
func TestProjectQuality_UnknownRatersAreUnqualifiedNotDistrusted(t *testing.T) {
	proj := projectQuality(rowsOf(0.1, 0.1), engineWith(), nil, "post-author")
	if proj.Qualified {
		t.Fatal("unknown raters qualified a projection")
	}
	if proj.P != 0.5 {
		t.Fatalf("unqualified P = %v, want neutral 0.5 (unknown is unqualified, never distrusted)", proj.P)
	}
}

// TestProjectQuality_PriorCompressesThinEvidence: one trusted 0.9
// rater projects to ~0.63, not ~0.9 — evidence must accumulate (the
// prior's 2 neutral units), so a single voice cannot swing a post to
// the extremes. Ten trusted raters approach the crowd mean.
func TestProjectQuality_PriorCompressesThinEvidence(t *testing.T) {
	eng := engineWith(raterKey(0), raterKey(1), raterKey(2), raterKey(3),
		raterKey(4), raterKey(5), raterKey(6), raterKey(7), raterKey(8), raterKey(9))

	one := projectQuality(rowsOf(0.9), eng, nil, "post-author")
	if one.P > 0.68 || one.P < 0.58 {
		t.Fatalf("one trusted 0.9 rater projects P = %.3f, want the prior-compressed ~0.63", one.P)
	}
	ten := projectQuality(rowsOf(0.9, 0.9, 0.9, 0.9, 0.9, 0.9, 0.9, 0.9, 0.9, 0.9), eng, nil, "post-author")
	if ten.P <= one.P || ten.P < 0.75 {
		t.Fatalf("ten trusted raters project P = %.3f, want accumulation toward the crowd mean (single = %.3f)", ten.P, one.P)
	}
}

// TestProjectQuality_AbstentionIsNeutralNotNegative: 0.5-quality
// ratings are abstentions (FromLean's own rule): they carry no mass,
// so an abstaining crowd is qualified-but-empty and the crowd's 0.5s
// never become evidence of mediocrity.
func TestProjectQuality_AbstentionIsNeutralNotNegative(t *testing.T) {
	eng := engineWith(raterKey(0), raterKey(1), raterKey(2))
	proj := projectQuality(rowsOf(0.5, 0.5, 0.5), eng, nil, "post-author")
	if !proj.Qualified {
		t.Fatal("trusted raters' rows are qualified even when abstaining")
	}
	if proj.Mass != 0 {
		t.Fatalf("abstention carried mass %v, want zero (0.5 is not a judgment)", proj.Mass)
	}
	if proj.P != 0.5 {
		t.Fatalf("all-abstention P = %v, want exactly neutral 0.5", proj.P)
	}
}

// TestProjectQuality_NeutralQualityIsAbstentionNotNegative: a 0.5
// quality is not a negative rating — a trusted rater's abstention must
// produce the same P as no evidence at all (0.5), never below it.
func TestProjectQuality_StrongestTagSelectsConfidence(t *testing.T) {
	eng := wot.NewWoTEngine(wot.Config{})
	// Vouched under "golang" (high certainty) but absent under "mycology":
	// the rater's confidence for a post tagged golang comes from the
	// golang opinion, and for a mycology post falls back to overall
	// (absent → unqualified).
	eng.SetSelf("golang", "trusted", wot.FromLean(1.0, 18.0))
	eng.SetSelf("", "trusted", wot.FromLean(0.5, 1.0)) // weak overall: near-abstention
	eng.RecalculateScores()

	rows := []repository.QualityRating{
		{RaterPubkey: "trusted", AuthorPubkey: "post-author", Quality: 0.9},
	}
	goProj := projectQuality(rows, eng, []string{"golang", "other"}, "post-author")
	if !goProj.Qualified {
		t.Fatal("the rater is vouched under the post's strongest tag — qualified")
	}
	myProj := projectQuality(rows, eng, []string{"mycology"}, "post-author")
	if myProj.Qualified {
		t.Fatal("the rater is unknown under mycology and near-abstention overall — unqualified")
	}
}
