package community

// Ticket 10's bridge arithmetic, pinned on the same numbers ticket
// 09's disagreement_unit_test.go pins its originals on — the two
// implementations are mirrors (community must not import rating), and
// mirrored arithmetic earns mirrored pins so a drift on either side
// fails loudly instead of silently forking the vocabulary.

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func approxEqBridge(a, b float64) bool {
	d := a - b
	return d < 1e-12 && d > -1e-12
}

func TestBridgeIndependence_MirrorsTicket09Pins(t *testing.T) {
	cases := []struct {
		n, c int
		want float64
	}{
		{0, 0, 1},     // no history: independent (decision 10 floor)
		{4, 0, 1},     // below the five-co-rating floor
		{5, 0, 2.0 / 7.0},   // clones at the floor
		{9, 0, 2.0 / 11.0},  // never disagree: ~one voice
		{9, 9, 2.0 / 11.0},  // adversarial mirror: dependent too
		{8, 4, 1},     // coin-flip disagreement: fully independent
		{10, 0, 1.0 / 6.0},  // the clone-chorus discount's own pin
	}
	for _, tc := range cases {
		if got := bridgeIndependence(tc.n, tc.c); !approxEqBridge(got, tc.want) {
			t.Errorf("bridgeIndependence(%d, %d) = %v, want %v", tc.n, tc.c, got, tc.want)
		}
	}
}

func TestBridgeDisRate_IsTheLaplaceSmoothedConflictRate(t *testing.T) {
	cases := []struct {
		n, c int
		want float64
	}{
		{0, 0, 0.5},
		{5, 5, 6.0 / 7.0},
		{9, 9, 10.0 / 11.0},
	}
	for _, tc := range cases {
		if got := bridgeDisRate(tc.n, tc.c); !approxEqBridge(got, tc.want) {
			t.Errorf("bridgeDisRate(%d, %d) = %v, want %v", tc.n, tc.c, got, tc.want)
		}
	}
}

// TestDiscountedSum_CloneChorusCountsLikeOneVoice pins the tally-side
// dependence discount itself: five 0.3-weight clones over a 10-post
// agreement streak (independence 1/6) fuse to 0.3 + 4·0.05 = 0.5,
// where undiscounted they would read 1.5.
func TestDiscountedSum_CloneChorusCountsLikeOneVoice(t *testing.T) {
	voters := []string{"v1", "v2", "v3", "v4", "v5"}
	legs := map[string]map[string]repository.CoRatingStat{}
	for _, a := range voters {
		legs[a] = map[string]repository.CoRatingStat{}
		for _, b := range voters {
			if a != b {
				legs[a][b] = repository.CoRatingStat{Partner: b, CoRated: 10, Conflicts: 0}
			}
		}
	}
	var ballots []ballot
	for _, v := range voters {
		ballots = append(ballots, ballot{voter: v, weight: 0.3})
	}
	if got := discountedSum(ballots, legs); !approxEqBridge(got, 0.5) {
		t.Fatalf("five clones at 0.3 fused to %v, want 0.5 (one voice + four sixths)", got)
	}
	// Without legs the same ballots are independent voices: 1.5.
	if got := discountedSum(ballots, nil); !approxEqBridge(got, 1.5) {
		t.Fatalf("no legs fused to %v, want 1.5 (silence is independence, the pre-ticket tally)", got)
	}
}

func TestCrossCampSupporters_And_DissentersOf_ShareOneVocabulary(t *testing.T) {
	supporters := []ballot{
		{voter: "ally", weight: 0.3},
		{voter: "dissenter", weight: 0.3},
		{voter: "stranger", weight: 0}, // no weight, no bridge end
	}
	legs := map[string]map[string]repository.CoRatingStat{
		"ally":      {"dissenter": {Partner: "dissenter", CoRated: 6, Conflicts: 5}},
		"dissenter": {},
		// The author habitually disagrees with the dissenter too —
		// the (author, rater) leg, display flavor only.
		"author": {"dissenter": {Partner: "dissenter", CoRated: 6, Conflicts: 5}},
	}
	if !crossCampSupporters(supporters, legs) {
		t.Fatal("a 5-of-6 dissent pair among supporters must qualify as cross-camp")
	}
	if crossCampSupporters(supporters[:1], legs) {
		t.Fatal("one supporter is never a pair")
	}
	// The same pair below the rate floor is just two friends agreeing.
	legs["ally"]["dissenter"] = repository.CoRatingStat{Partner: "dissenter", CoRated: 6, Conflicts: 1}
	if crossCampSupporters(supporters, legs) {
		t.Fatal("a pair that rarely dissents (rate 2/8) must not qualify as cross-camp")
	}
	// And the author feedback reads the (author, dissenter) leg
	// independently of the supporters' mutual one.
	legs["ally"]["dissenter"] = repository.CoRatingStat{Partner: "dissenter", CoRated: 6, Conflicts: 5}
	got := dissentersOf("author", supporters, legs)
	if len(got) != 1 || got[0] != "dissenter" {
		t.Fatalf("dissentersOf(author) = %v, want exactly [dissenter]", got)
	}
	if got := dissentersOf("ally", supporters, legs); len(got) != 1 || got[0] != "dissenter" {
		t.Fatalf("dissentersOf(ally) = %v, want exactly [dissenter]", got)
	}
	// A weightless stranger is skipped even with legs on file.
	legs["author"]["stranger"] = repository.CoRatingStat{Partner: "stranger", CoRated: 9, Conflicts: 9}
	if got := dissentersOf("author", supporters, legs); len(got) != 1 {
		t.Fatalf("dissentersOf with a weightless dissenter = %v, want only the weighted one", got)
	}
}
