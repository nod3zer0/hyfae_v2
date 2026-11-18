package moderation

// independence.go is ticket 15's re-cut of the co-rating independence
// heuristic (rating/disagreement.go's independenceWeight — the same
// smoothed shape, moderation's own constants per the codebase's
// "re-cut, don't share" rule): a pair's sign-conflict rate over their
// shared history prices how much of a LATER voice's mass counts when
// both are already on one tally row.

// coFlagHistoryFloor is the shared-history floor: below it the pair
// counts as independent — no attenuation, and no claim that independence
// was verified (rating's α = 0 shape).
const coFlagHistoryFloor = 5

// coFlagIndependenceWeight prices one labeler pair: a sign-conflict rate
// of exactly one half is independent raters (weight 1); rates toward
// EITHER extreme mean dependence — an echo (rate → 0) and a mirror
// (rate → 1) both carry no new information — so the weight is
// 1 − |2·rate − 1|: clones count for a sliver, adversarial twins
// likewise, half-disagreeing pairs count in full.
func coFlagIndependenceWeight(coRated, conflicts int) float64 {
	if coRated < coFlagHistoryFloor {
		return 1
	}
	dis := float64(conflicts+1) / float64(coRated+2)
	dependence := 2*dis - 1
	if dependence < 0 {
		dependence = -dependence
	}
	return 1 - dependence
}
