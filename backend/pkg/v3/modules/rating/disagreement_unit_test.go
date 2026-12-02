package rating

// Ticket 09's arithmetic pins: the independence weight (normalized
// sign-conflict rate), the sequential trust-ordered fusion, and the
// state readout. Whole numbers throughout — the Laplace-smoothed rate
// and every fused mass here pencil out exactly.

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestDis_IndependenceWeightIsTheNormalizedConflictRate(t *testing.T) {
	for _, tc := range []struct {
		coRated, conflicts int
		want               float64
	}{
		{9, 0, 2.0 / 11}, // clones: rate 1/11, dependence 9/11 -> a sliver
		{9, 9, 2.0 / 11}, // adversarial mirrors are just as dependent
		{8, 4, 1},        // coin-flip rate 5/10 = 1/2 -> fully independent
		{5, 0, 2.0 / 7},  // exactly at the floor the correction bites
		{4, 0, 1},        // below the floor: independence (today's behavior)
		{0, 0, 1},        // never co-rated: independent
	} {
		if got := independenceWeight(tc.coRated, tc.conflicts); !approxEqUnit(got, tc.want) {
			t.Errorf("independenceWeight(%d rated, %d conflicts) = %v, want %v",
				tc.coRated, tc.conflicts, got, tc.want)
		}
	}
}

// TestFusedFriendStatements_DependenceDiscountPendsTheGoldenValues is the
// ticket's headline pin: two trusted voices who never disagree co-rating
// move the belief like ~one voice, not like two. All masses pencil:
// T = 7/10 (the 0.8-lean override at mass 4), clone weight 2/11.
func TestFusedFriendStatements_DependenceDiscountPendsTheGoldenValues(t *testing.T) {
	speakers := []FriendAgreement{
		{FollowedPubkey: "anchor", Agreement: 1, Trust: 0.7},
		{FollowedPubkey: "other", Agreement: 1, Trust: 0.7},
	}
	// anchor comes first (equal trust, pubkey order); other is its clone:
	// 9 co-ratings, 0 conflicts -> mass 7/10 + (7/10)(2/11) = 91/110.
	pairStats := map[string]map[string]repository.CoRatingStat{
		"other": {"anchor": {Partner: "anchor", CoRated: 9, Conflicts: 0}},
	}
	fused := fusedFriendStatements(speakers, pairStats)
	b, d, u := fused.Opinion()
	if got, want := b, 91.0/311.0; !approxEqUnit(got, want) {
		t.Errorf("clone pair belief = %v, want %v (91/311; single voice is 7/27 = 0.2593, two independent 7/17 = 0.4118)", got, want)
	}
	if d != 0 || !approxEqUnit(u, 2.0/(91.0/110.0+2)) {
		t.Errorf("clone pair (d, u) = (%v, %v), want (0, 2/(91/110+2))", d, u)
	}

	// The same pair with no co-rating history counts twice.
	fused = fusedFriendStatements(speakers, nil)
	b, _, _ = fused.Opinion()
	if got, want := b, 7.0/17.0; !approxEqUnit(got, want) {
		t.Errorf("independent pair belief = %v, want %v (7/17, two full voices)", got, want)
	}

	// A balanced disagreement is ratio-1: split, not consensus.
	opposed := []FriendAgreement{
		{FollowedPubkey: "anchor", Agreement: 1, Trust: 0.7},
		{FollowedPubkey: "other", Agreement: -1, Trust: 0.7},
	}
	b, d, u = fusedFriendStatements(opposed, nil).Opinion()
	if !approxEqUnit(b, 7.0/34.0) || !approxEqUnit(d, 7.0/34.0) || !approxEqUnit(u, 10.0/17.0) {
		t.Errorf("balanced pair (b, d, u) = (%v, %v, %v), want (7/34, 7/34, 10/17)", b, d, u)
	}
}

func TestFriendSplitStateSeparatesConflictFromSilence(t *testing.T) {
	// Nobody spoke: pure prior, thin — "nobody has spoken yet".
	if got := friendSplitState(0, 0, 1); got != FriendSplitThin {
		t.Errorf("prior = %q, want thin", got)
	}
	// One whisper-quiet voice (mass just past the trust floor) still
	// moves u past the thin floor enough to read as consensus...
	if got := friendSplitState(0.16, 0, 0.84); got != FriendSplitConsensus {
		t.Errorf("one weak voice = %q, want consensus", got)
	}
	// ...but u past 0.9 reads thin however the horns sit.
	if got := friendSplitState(0.05, 0.04, 0.91); got != FriendSplitThin {
		t.Errorf("barely-anything = %q, want thin", got)
	}
	// Balanced pair: split. 3-to-1 pile-on: consensus.
	if got := friendSplitState(7.0/34.0, 7.0/34.0, 10.0/17.0); got != FriendSplitSplit {
		t.Errorf("balanced pair = %q, want split", got)
	}
	if got := friendSplitState(0.3, 0.1, 0.6); got != FriendSplitConsensus {
		t.Errorf("3-to-1 = %q, want consensus", got)
	}
	// Exactly at the half-balance boundary it still reads split.
	if got := friendSplitState(0.2, 0.1, 0.7); got != FriendSplitSplit {
		t.Errorf("exactly half-balance = %q, want split", got)
	}
}

// TestUsualDissentersApproving_IsDisplayFlavorOnly pins the (self, ·)
// legs' whole job: name the usual dissenters on self's side, nothing
// more — the fusion above never sees self's stats.
func TestUsualDissentersApproving_IsDisplayFlavorOnly(t *testing.T) {
	speakers := []FriendAgreement{
		{FollowedPubkey: "dissenter", Agreement: 1},
		{FollowedPubkey: "opposer", Agreement: -1},
		{FollowedPubkey: "thin-history", Agreement: 1},
	}
	selfStats := map[string]repository.CoRatingStat{
		"dissenter":    {Partner: "dissenter", CoRated: 9, Conflicts: 7},    // rate 8/11 >= 1/2
		"opposer":      {Partner: "opposer", CoRated: 9, Conflicts: 7},      // dissenter, but on the other side
		"thin-history": {Partner: "thin-history", CoRated: 4, Conflicts: 4}, // below floor: no claim
	}
	got := usualDissentersApproving(speakers, selfStats, 1, true)
	if len(got) != 1 || got[0] != "dissenter" {
		t.Errorf("usual dissenters approving = %v, want [dissenter] (side matters; below-floor says nothing)", got)
	}
	if got := usualDissentersApproving(speakers, selfStats, 1, false); got != nil {
		t.Errorf("self not rated = %v, want nil (no own side to compare against)", got)
	}
}

func approxEqUnit(got, want float64) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d < 1e-12
}
