// disagreement.go is ticket 09's shared organ and its consumer: the
// dis() statistic over co-rated posts (the legs table) and the per-post
// friend fusion that fuses friends' real STATED agreement into the
// reader's own perception of conflict.
//
// dis(X, Y) is the Laplace-smoothed sign-conflict rate (c+1)/(n+2)
// over the pair's co-rated agreement stances — ticket 01's form:
// symmetric, bounded, leniency-robust (signs only, magnitudes never
// enter). The legs differ by consumer (map.md decision 11):
// (rater, rater) feeds the dependence discount here (and ticket 10's
// checks); (author, rater) feeds ticket 10's author feedback state;
// (self, rater) feeds display flavor ONLY — agreement with the viewer
// is an echo amplifier and disagreement a contrarian amplifier, so the
// (self, ·) legs NEVER enter evidence weights (trust weights
// testimony; dis only counts independent voices).
//
// The dependence correction is the pragmatic first-person hybrid of
// decision 10 — the book has no partial-dependence parameter, and the
// formal dependent-consensus operator with estimated alpha-matrices
// stays thesis-only future work; this is its licensed stand-in
// (p.231's "hybrid of cumulative and averaging fusion", ref 54).
package rating

import (
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

const (
	// disCoRatingFloor is the n_min below which a pair counts as
	// INDEPENDENT — decision 10: the correction only bites where data
	// exists, so below-floor pairs behave exactly as before this
	// ticket. 5 mirrors Community Notes' five-rating bridge floor
	// (ticket 01 picked it).
	disCoRatingFloor = 5
	// thinUncertaintyFloor: the fused friend opinion is "thin — nobody
	// has spoken yet" (or only whisper-quiet testimony exists) above
	// this u. ONE full-trust full-lean voice alone drives u to 2/3, so
	// 0.9 separates "a real voice spoke" from "nothing moved the
	// prior": a friend whose trust is just past the 0.1 mass floor
	// (P = 1/2.05) still shifts u to 2/(2+0.487) = 0.804 < 0.9.
	thinUncertaintyFloor = 0.9
	// splitBalanceFloor: split is REAL CONFLICT, not thinness — the
	// weaker horn must carry at least this fraction of the stronger
	// horn's belief before the state can read as friends disagreeing
	// (the thin guard below keeps "almost nobody spoke" out of this
	// branch; within what's actually said, one voice against a wall is
	// a whisper, not a disagreement). 1/2: a balanced pair of equally
	// trusted friends is the canonical split and reads ratio 1; a 3-to-1
	// pile-on of the same pair is ratio 1/3 and reads consensus. An
	// absolute horn floor would mis-read every balanced split at
	// realistic trust (b = d = m/(2m+2) reaches 1/4 only at infinite
	// mass) — balance is a shape, measured against the opinion's own
	// stronger horn, not against the prior.
	splitBalanceFloor = 0.5
	// dissenterRateFloor: a "usual dissenter" is a friend whose
	// smoothed disagreement WITH SELF sits no lower than a coin flip —
	// for the flavor line only, never a weight (the decision-11
	// prohibition). 0.5 = raw rate >= 5/9 at the 5-rating floor.
	dissenterRateFloor = 0.5
)

// Friend-split states. "thin" is the one the pre-ticket list could not
// distinguish from a split — the badge exists to separate "nobody has
// spoken yet" from "your friends genuinely disagree".
const (
	FriendSplitSplit     = "split"
	FriendSplitConsensus = "consensus"
	FriendSplitThin      = "thin"
)

// disRate is the Laplace-smoothed mutual sign-conflict rate of a pair
// over their co-rated posts (ticket 01's dis() form): (c+1)/(n+2),
// always in (0,1) — a pair proven to never disagree still rates an
// epsilon of conflict, and vice versa; the rate never lies at an
// extreme on finite evidence.
func disRate(coRated, conflicts int) float64 {
	return float64(conflicts+1) / float64(coRated+2)
}

// independenceWeight returns how much of a second voice's mass counts
// given the pair's co-rating history — the decision-10 heuristic. A
// sign-conflict rate of exactly 1/2 is INDEPENDENT raters (weight 1);
// rates toward EITHER extreme mean dependence — an echo (rate -> 0)
// and a mirror (rate -> 1) both carry no new information — so the
// weight is 1 - |2*rate - 1|: clones count for a sliver, adversarial
// twins likewise, half-disagreeing pairs count in full. Below the
// co-rating floor the pair counts as independent (today's behavior —
// α = 0 in decision 10's notation).
func independenceWeight(coRated, conflicts int) float64 {
	if coRated < disCoRatingFloor {
		return 1
	}
	dependence := 2*disRate(coRated, conflicts) - 1
	if dependence < 0 {
		dependence = -dependence
	}
	return 1 - dependence
}

// fusedFriendStatements fuses each friend's real stated agreement on
// the post into ONE opinion — the reader's own perception of where
// their friends' testimony lands (ADR 0009: this aggregate never
// predicts anyone's stance and the individually-attributed list beside
// it stays the primary surface; the badge explains itself against
// "these friends, these stances").
//
// Per voice: the stated lean a in [-1,1] becomes one unit of evidence
// FromLean((1+a)/2, 1), its mass discounted by the reader's trust in
// that friend — the mean projection P over the post's tags (decision 7;
// min-of-P is the named pessimistic alternative averageTrust's
// comment documents) — and then by the dependence weight: processing
// most-trusted first, each voice's mass counts only as independent of
// every voice already fused (the min over pair weights — a voice
// dependent on ANY counted voice is down-weighted, the conservative
// reading of "dependent evidence contributes its mass once").
func fusedFriendStatements(speakers []FriendAgreement, stats map[string]map[string]repository.CoRatingStat) wot.Evidence {
	sorted := make([]FriendAgreement, len(speakers))
	copy(sorted, speakers)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Trust != sorted[j].Trust {
			return sorted[i].Trust > sorted[j].Trust
		}
		return sorted[i].FollowedPubkey < sorted[j].FollowedPubkey
	})

	fused := wot.Evidence{}
	var counted []string
	for _, s := range sorted {
		weight := 1.0
		for _, other := range counted {
			if w := pairWeight(stats[s.FollowedPubkey], other); w < weight {
				weight = w
			}
		}
		fused = fused.Add(wot.FromLean((1+s.Agreement)/2, s.Trust*weight))
		counted = append(counted, s.FollowedPubkey)
	}
	return fused
}

// pairWeight is the independence weight between rater and partner from
// the pre-fetched legs rows of rater (absent pair = no co-ratings at
// all: independent, the below-floor rule).
func pairWeight(raterStats map[string]repository.CoRatingStat, partner string) float64 {
	st, ok := raterStats[partner]
	if !ok {
		return 1
	}
	return independenceWeight(st.CoRated, st.Conflicts)
}

// friendSplitState reads the fused opinion's own shape: both horns
// real = split ("friends genuinely disagree"), one horn dominant =
// consensus, too little testimony at all = thin. Thresholds sit in
// this file's const block — the one config place.
func friendSplitState(b, d, u float64) string {
	if u >= thinUncertaintyFloor {
		return FriendSplitThin
	}
	stronger, weaker := b, d
	if d > b {
		stronger, weaker = d, b
	}
	if stronger > 0 && weaker/stronger >= splitBalanceFloor {
		return FriendSplitSplit
	}
	return FriendSplitConsensus
}

// usualDissentersApproving is the (self, rater) leg's display flavor:
// friends who usually DISAGREE with self (smoothed rate at or past the
// floor, i.e. at least a coin-flip's worth of data saying so) but
// whose stance on THIS post lands on self's side. Self legs never
// touch the fusion's weights — this list only flavors the badge's copy
// ("your usual dissenter approves this"). Empty when self has not
// rated the post (no own side to compare against).
func usualDissentersApproving(speakers []FriendAgreement, selfStats map[string]repository.CoRatingStat, selfAgreement float64, selfRated bool) []string {
	var out []string
	for _, s := range speakers {
		st, ok := selfStats[s.FollowedPubkey]
		if !ok || st.CoRated < disCoRatingFloor {
			continue
		}
		if disRate(st.CoRated, st.Conflicts) < dissenterRateFloor {
			continue
		}
		if selfRated && s.Agreement*selfAgreement > 0 {
			out = append(out, s.FollowedPubkey)
		}
	}
	return out
}
