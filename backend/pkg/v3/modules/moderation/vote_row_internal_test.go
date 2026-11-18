// In-package unit pin for ticket 09's vote ≡ flag rule: a vote and a
// flag from the same person enter the (post, value) row through the
// identical Discount(trust, unit) rule — same composed opinion, same
// unit, direction the only difference. The engine here is empty, so the
// composed opinion is absent for everyone and the follow-graph benefit
// of the doubt is the weight both paths share; the flag-side and
// vote-side branches must return exactly the same evidence.
package moderation

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func TestVoteRowEvidenceEqualsLabelContribution(t *testing.T) {
	m := &Moderation{self: "alice"}
	engine := wot.NewWoTEngine(wot.DefaultConfig())
	excl := flaggerExclusions(nil)
	graph := map[string]int{"carol": 1, "dave": 2}

	label := repository.PostLabel{PostID: "p", LabelerPubkey: "carol", Namespace: NamespaceUGC, Value: "spam"}
	flagEv := m.labelEvidenceFor(excl, engine, graph, label, "", nil).ev
	vote := repository.FlagVote{PostID: "p", LabelerPubkey: "bob", Namespace: NamespaceUGC, Value: "spam", VoterPubkey: "carol", Agree: true}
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
