// In-package unit pin for ticket 09's vote ≡ flag rule: a vote and a
// flag from the same person enter the (post, value) row through the
// identical Discount(trust, unit) rule — same composed opinion, same
// unit, direction the only difference. The engine here is empty, so the
// composed opinion is absent for everyone and the follow-graph benefit
// of the doubt is the weight both paths share; the flag-side and
// vote-side branches must return exactly the same evidence.
package moderation

import (
	"math"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func TestVoteRowEvidenceEqualsLabelContribution(t *testing.T) {
	m := &Moderation{self: "alice"}
	engine := wot.NewWoTEngine(wot.DefaultConfig())
	excl := flaggerExclusions(nil)
	graph := map[string]int{"carol": 1, "dave": 2}

	label := repository.PostLabel{PostID: "p", LabelerPubkey: "carol", Namespace: labels.NamespaceUGC, Value: "spam"}
	flagEv := m.labelEvidenceFor(excl, engine, graph, label, "", nil).ev
	vote := repository.FlagVote{PostID: "p", LabelerPubkey: "bob", Namespace: labels.NamespaceUGC, Value: "spam", VoterPubkey: "carol", Agree: true}
	agreeEv := m.voteRowEvidence(excl, engine, graph, vote, nil).ev
	if flagEv != agreeEv {
		t.Fatalf("agree vote evidence %+v != flag evidence %+v — vote must equal flag at the same trust", agreeEv, flagEv)
	}

	disagreeVote := vote
	disagreeVote.Agree = false
	disagreeEv := m.voteRowEvidence(excl, engine, graph, disagreeVote, nil).ev
	if disagreeEv.R != 0 || disagreeEv.W != flagEv.R {
		t.Fatalf("disagree vote evidence %+v, want the flag's mass carried as W (%+v)", disagreeEv, flagEv)
	}

	// A stranger outside the graph: both paths land exactly nothing.
	strangerLabel := label
	strangerLabel.LabelerPubkey = "stranger"
	strangerFlag := m.labelEvidenceFor(excl, engine, graph, strangerLabel, "", nil).ev
	strangerVote := vote
	strangerVote.VoterPubkey = "stranger"
	if got := m.voteRowEvidence(excl, engine, graph, strangerVote, nil).ev; got != (wot.Evidence{}) || strangerFlag != (wot.Evidence{}) {
		t.Fatalf("out-of-graph testimony must weigh zero on both paths: flag %+v vote %+v", strangerFlag, got)
	}
}

// TestStaleAssertionEvidenceDecays pins ticket 13's decay at the
// evidence seam: a 400-day-old assertion (flag or vote alike) carries
// 0.5^(400/180) of a fresh one's mass, a same-day assertion is exactly
// full strength, and a zero timestamp never fabricates an epoch claim.
func TestStaleAssertionEvidenceDecays(t *testing.T) {
	fixed := time.Unix(1800000000, 0)
	m := &Moderation{self: "alice", now: func() time.Time { return fixed }}
	engine := wot.NewWoTEngine(wot.DefaultConfig())
	excl := flaggerExclusions(nil)
	graph := map[string]int{"carol": 1}

	fresh := repository.PostLabel{
		PostID: "p", LabelerPubkey: "carol", Namespace: labels.NamespaceUGC,
		Value: "spam", CreatedAt: fixed.Unix(),
	}
	stale := fresh
	stale.CreatedAt = fixed.Add(-400 * 24 * time.Hour).Unix()
	aged := fresh
	aged.CreatedAt = fixed.Add(-1 * 24 * time.Hour).Unix()

	freshEv := m.labelEvidenceFor(excl, engine, graph, fresh, "", nil).ev
	staleEv := m.labelEvidenceFor(excl, engine, graph, stale, "", nil).ev
	agedEv := m.labelEvidenceFor(excl, engine, graph, aged, "", nil).ev

	if freshEv.R != benefitOfDoubtMass {
		t.Fatalf("same-day flag evidence = %+v, want the full BoD unit (decay spares same-day assertions)", freshEv)
	}
	factor := math.Pow(0.5, 400.0/180.0)
	if math.Abs(staleEv.R-benefitOfDoubtMass*factor) > 1e-12 {
		t.Fatalf("400-day-old flag evidence = %v, want %.6f — the assertion fades on the 180-day half-life", staleEv.R, benefitOfDoubtMass*factor)
	}
	agedFactor := math.Pow(0.5, 1.0/180.0)
	if math.Abs(agedEv.R-benefitOfDoubtMass*agedFactor) > 1e-12 {
		t.Fatalf("one-day-old flag evidence = %v, want %.9f (the decay is per whole day)", agedEv.R, benefitOfDoubtMass*agedFactor)
	}

	// Zero timestamps: a store that cannot supply the time reads factor
	// 1, never a fabricated epoch claim.
	undated := fresh
	undated.CreatedAt = 0
	if undatedEv := m.labelEvidenceFor(excl, engine, graph, undated, "", nil).ev; undatedEv.R != benefitOfDoubtMass {
		t.Fatalf("undated flag evidence = %+v, want full strength", undatedEv)
	}

	// Vote ≡ flag aged: a 400-day-old agree vote decays exactly like the
	// flag it would have been.
	vote := repository.FlagVote{
		PostID: "p", LabelerPubkey: "bob", Namespace: labels.NamespaceUGC,
		Value: "spam", VoterPubkey: "carol", Agree: true,
		CreatedAt: stale.CreatedAt,
	}
	if got := m.voteRowEvidence(excl, engine, graph, vote, nil).ev; math.Abs(got.R-staleEv.R) > 1e-12 {
		t.Fatalf("aged vote evidence %v != aged flag evidence %v — vote must equal flag at the same age", got, staleEv)
	}
}
