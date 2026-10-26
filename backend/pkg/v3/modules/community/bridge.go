package community

// Subjective-logic ticket 10's bridge: the check-vote tally learns to
// ask "would a person who disagrees with the people who liked this
// also like it?" — the mf_core_scorer question X's production
// Community Notes answers by matrix factorization over millions of
// anonymous raters, and a friend graph answers by the
// mutual-disagreement rate over co-rated posts (ticket 01's
// extraction, ticket 12's thesis paragraph).
//
// Everything here consumes ticket 09's legs table through the shared
// repository.CoRatedStats seam — no new statistic, no new event kind,
// no wire change, the tally's (rater, rater) legs and the author
// feedback's (author, rater) legs reading the same rows. The two
// formulas are MIRRORED from modules/rating/disagreement.go (their
// home), not shared — checkThreshold's own rule, copied for the same
// reason: no feature module imports another's package, and the two
// surfaces must stay free to drift apart once real use disagrees with
// the shared vocabulary.

import (
	"context"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	// bridgeCoRatingFloor mirrors rating's disCoRatingFloor (decision
	// 10): a pair with fewer co-rated posts counts independent — the
	// correction only bites where data exists, mirroring Community
	// Notes' five-rating bridge floor.
	bridgeCoRatingFloor = 5
	// bridgeDisFloor mirrors rating's dissenterRateFloor: "habitual
	// dissenter" means the smoothed disagreement rate reaches one half
	// — they take opposite sides at least as often as a coin flip. One
	// vocabulary across the badge, the tier, and the author feedback
	// (decision 11), so the UI never has to explain two dissenters.
	bridgeDisFloor = 0.5
)

// bridgeDisRate is the Laplace-smoothed mutual sign-conflict rate of a
// pair — disagreement.go's disRate, one line, mirrored.
func bridgeDisRate(coRated, conflicts int) float64 {
	return float64(conflicts+1) / float64(coRated+2)
}

// bridgeIndependence is disagreement.go's independenceWeight, mirrored:
// below the co-rating floor a pair is independent (decision 10);
// past it the weight falls toward EITHER extreme of the disagreement
// rate — an echo chamber (rate → 0) and an adversarial mirror
// (rate → 1) both read dependent, only the coin flip reads fully
// independent. (c = 0, n = floor−1) → 1; (n = 9, c = 0) → 1 − 9/11.
func bridgeIndependence(coRated, conflicts int) float64 {
	if coRated < bridgeCoRatingFloor {
		return 1
	}
	dependence := 2*bridgeDisRate(coRated, conflicts) - 1
	if dependence < 0 {
		dependence = -dependence
	}
	return 1 - dependence
}

// ballot is one vote with its carrier weight resolved for this viewer.
type ballot struct {
	voter  string
	weight float64
}

// legsReader is the slice of the rating repository the bridge reads —
// one method, kept local so the Provision wiring stays visible and the
// storeless test shape can leave it nil.
type legsReader interface {
	CoRatedStats(ctx context.Context, rater string) ([]repository.CoRatingStat, error)
}

// bridgeLegs gathers this viewer's co-rating legs for the voters of one
// post's checks: per-voter partner maps, fetched once each. A nil legs
// reader — the storeless test shape, or a store without ratings — is
// honest silence, not evidence: the independence weight reads 1
// everywhere (the pre-ticket tally) and no cross-camp pair can form (a
// divide must be SEEN to count), so such a viewer simply never sees the
// prominent tier for another's check.
func bridgeLegs(ctx context.Context, legs legsReader, voters []string) map[string]map[string]repository.CoRatingStat {
	out := make(map[string]map[string]repository.CoRatingStat, len(voters))
	if legs == nil {
		return out
	}
	for _, v := range voters {
		if _, done := out[v]; done {
			continue
		}
		byPartner := map[string]repository.CoRatingStat{}
		if rows, err := legs.CoRatedStats(ctx, v); err == nil {
			for _, st := range rows {
				byPartner[st.Partner] = st
			}
		}
		out[v] = byPartner
	}
	return out
}

// pairStat finds the pair's co-rating row under either rater's map —
// the legs table is symmetric, stored under the canonical pair order,
// so either map can carry it; a stat reported under both is the same
// numbers twice.
func pairStat(legs map[string]map[string]repository.CoRatingStat, a, b string) (repository.CoRatingStat, bool) {
	if st, ok := legs[a][b]; ok {
		return st, true
	}
	st, ok := legs[b][a]
	return st, ok
}

// pairWeight is the independence weight between two voters from the
// gathered legs — disagreement.go's pairWeight, mirrored: an absent
// pair means no observed co-rating, which reads independent (a stranger
// pair is not YOUR echo's evidence).
func pairWeight(legs map[string]map[string]repository.CoRatingStat, a, b string) float64 {
	if st, ok := pairStat(legs, a, b); ok {
		return bridgeIndependence(st.CoRated, st.Conflicts)
	}
	return 1
}

// discountedSum fuses one side's ballots the way ticket 09 fuses
// friend statements (its fusedFriendStatements shape, mirrored to
// scalar weights): heaviest first, each further voice counting only the
// fraction no already-counted voice disputes the independence of. A
// clone chorus — however many voices, however heavy — sums to about
// one voice; genuinely independent supporters add up like voices.
func discountedSum(ballots []ballot, legs map[string]map[string]repository.CoRatingStat) float64 {
	ordered := sortBallots(ballots)
	var sum float64
	counted := make([]ballot, 0, len(ordered))
	for _, b := range ordered {
		if b.weight <= 0 {
			continue
		}
		w := b.weight
		for _, prior := range counted {
			if pw := pairWeight(legs, b.voter, prior.voter); pw*b.weight < w {
				w = pw * b.weight
			}
		}
		sum += w
		counted = append(counted, b)
	}
	return sum
}

// sortBallots orders a side's ballots heaviest-first with a pubkey
// tiebreak — deterministic, so the viewer's tally cannot depend on the
// vote rows' storage order.
func sortBallots(ballots []ballot) []ballot {
	ordered := append([]ballot(nil), ballots...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].weight != ordered[j].weight {
			return ordered[i].weight > ordered[j].weight
		}
		return ordered[i].voter < ordered[j].voter
	})
	return ordered
}

// crossCampSupporters reports whether the agreeing supporters include a
// pair of habitual dissenters of EACH OTHER (ticket 10 deliverable 2):
// both carried weight for this viewer, and their legs say they take
// opposite sides at least as often as chance. Only positive-weight
// voters qualify — a stranger's vote is not evidence (checkWeight's
// own rule), so it cannot BE a bridge end either.
func crossCampSupporters(supporters []ballot, legs map[string]map[string]repository.CoRatingStat) bool {
	for i, a := range supporters {
		if a.weight <= 0 {
			continue
		}
		for _, b := range supporters[i+1:] {
			if b.weight <= 0 {
				continue
			}
			if st, ok := pairStat(legs, a.voter, b.voter); ok &&
				st.CoRated >= bridgeCoRatingFloor &&
				bridgeDisRate(st.CoRated, st.Conflicts) >= bridgeDisFloor {
				return true
			}
		}
	}
	return false
}

// dissentersOf names the supporters who habitually disagree with
// subject — the (author, rater) leg of decision 11, display flavor
// ONLY: the author of a check may be told "people who usually disagree
// with you back this", but that habit never changes a weight. Order
// follows the supporters' weight order, already fixed by sortBallots.
func dissentersOf(subject string, supporters []ballot, legs map[string]map[string]repository.CoRatingStat) []string {
	var out []string
	for _, s := range supporters {
		if s.weight <= 0 || s.voter == subject {
			continue
		}
		if st, ok := pairStat(legs, subject, s.voter); ok &&
			st.CoRated >= bridgeCoRatingFloor &&
			bridgeDisRate(st.CoRated, st.Conflicts) >= bridgeDisFloor {
			out = append(out, s.voter)
		}
	}
	return out
}
