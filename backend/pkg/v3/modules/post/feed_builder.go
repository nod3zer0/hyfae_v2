package post

import (
	"context"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// The feed builder (main-functions ticket 04, resolved 2026-10-04):
// the tag feed's ranking exists to FEED THE RATING SYSTEM, not to
// arrange posts — unrated posts from in-graph authors are shown
// precisely so people can rate them. A pure rank stratifies (ten
// unknowns in a row, a wall of agreeing posts), so the builder
// MIXES: a sliding window of the tag's newest posts, a quality rank
// within the window, benefit-of-the-doubt pools for the graph's
// unknowns, and a quota-weighted interleave with author spread.
//
// Extendability is a first-class requirement here (the ticket's
// answer 7): new pool axes plug in as new pool definitions plus
// quota weights, not redesignes. The pool set below is the day-one
// axis set the dials can express.

const (
	// defaultRankWindow is how many of the tag's newest posts the
	// builder draws from. 30 keeps the composition stable across
	// refreshes while still letting post #31 push the oldest out of
	// candidacy.
	defaultRankWindow = 30
	// defaultQualityFloor is the soft floor on avgQuality.
	defaultQualityFloor = 0.4
	// defaultBoDShare is the unrated in-graph pool's default share.
	defaultBoDShare = 0.3
	// authorSpreadSlots is how many of the last slots a repeated
	// author skips ahead over (the ticket's "~3").
	authorSpreadSlots = 3
	// interestBoostScale caps how far a per-tag interest weight (feed
	// tailoring) may move a post inside its pool: 0.25 of the boost a
	// full-quality gap is worth. Interest is SIGNAL, not gate — it
	// reorders within a pool but must never outweigh quality outright
	// or the ranked pools become an echo chamber ordered by taste.
	interestBoostScale = 0.25
)

// Pool names for Quotas — typed, stable wire values. The quota map
// keys on these; unknown keys are ignored (a future client's new
// pool this backend doesn't know yet is not a failure).
const (
	// PoolRatedGood: rated at/above the floor, leaning agreeing.
	PoolRatedGood = "ratedGood"
	// PoolDisagreeing: rated at/above the floor, leaning disagreeing.
	PoolDisagreeing = "disagreeing"
	// PoolRatedBad: rated below the floor.
	PoolRatedBad = "ratedBad"
	// PoolBoD: unrated, in-graph author.
	PoolBoD = "bod"
	// PoolStranger: unrated, out-of-graph author.
	PoolStranger = "stranger"
)

// builderNote is one post's builder-side classification: the note
// plus everything the pool assignment and rank need.
type builderNote struct {
	note    network.Note
	rated   bool
	quality float64
	agree   float64
	inGraph bool
	// interest is the caller's interest weight for this note's
	// strongest tag (feed tailoring), 0 when no weight applies.
	interest float64
}

// buildFeed composes the ranked tag feed. Input is the tag-matched,
// off-topic-detached notes in newest-first order (ListByTag's
// contract); output is the composed batch, whose order IS the
// display order. Errors degrade to the recency order — a broken
// ratings read never blanks the feed (the ticket's degradation
// stance: full feed beats pure composition).
func (p *Post) buildFeed(ctx context.Context, notes []network.Note, req FeedRankParams, limit int) []network.Note {
	if len(notes) == 0 {
		return notes
	}

	// Normalize params to their defaults: a zero/negative value means
	// "the default", the same treatment the feed limit contract gives
	// omitted fields. AgreeSplit outside (0,1) is meaningless, so it
	// re-centers too.
	window := req.Window
	if window <= 0 {
		window = defaultRankWindow
	}
	floor := req.QualityFloor
	if floor <= 0 {
		floor = defaultQualityFloor
	}
	bodShare := req.BoDShare
	if bodShare <= 0 || bodShare >= 1 {
		bodShare = defaultBoDShare
	}
	agreeSplit := req.AgreeSplit
	if agreeSplit <= 0 || agreeSplit >= 1 {
		agreeSplit = 0.5
	}

	// The sliding window: recency is candidacy, never display order.
	if len(notes) > window {
		notes = notes[:window]
	}

	// The ratings and trust-graph reads. Both degrade: no ratings
	// store (the storeless test shape) leaves everything unrated; a
	// failed ratings read falls back to the recency order rather than
	// failing the feed.
	var (
		summaries map[string]repository.RatingSummary
		engine    *wot.WoTEngine
		err       error
	)
	if p.ratings != nil {
		ids := make([]string, len(notes))
		for i, n := range notes {
			ids[i] = n.ID
		}
		summaries, err = p.ratings.SummaryForPosts(ctx, ids)
		if err != nil {
			return capFeed(notes, limit)
		}
	}
	if p.wotStore != nil {
		engine, err = wot.Rehydrate(ctx, p.wotStore)
		if err != nil {
			return capFeed(notes, limit)
		}
	}

	classed := make([]builderNote, len(notes))
	for i, n := range notes {
		b := builderNote{note: n, inGraph: true}
		if sum, ok := summaries[n.ID]; ok && sum.NumRaters > 0 {
			b.rated = true
			b.quality = sum.AvgQuality
			b.agree = sum.AvgAgreement
		}
		// The interest weight rides the note's STRONGEST tag: a post
		// carrying one cared-about tag among three strangers' is still
		// a post about something the reader cares about. Weights the
		// map does not carry leave 0 — an unknown tag is unranked, not
		// disliked.
		for _, tag := range n.Tags {
			if w := req.TagWeights[tag]; w > b.interest {
				b.interest = w
			}
		}
		// in-graph defaults true: with no trust graph configured
		// (storeless, or nothing ingested yet) the BoD pool is the
		// default posture — benefit of the doubt over stranger
		// gating, because Known absent means unknown, never a lying
		// zero. Only a live engine's explicit false demotes to the
		// stranger pool. The local identity's own posts are always
		// in-graph — you cannot rate yourself, so Known(self) is
		// false, but nobody is more inside your graph than you.
		if engine != nil && n.Author.Node.Pubkey != p.self && !engine.Known(n.Author.Node.Pubkey) {
			b.inGraph = false
		}
		classed[i] = b
	}

	// Pool assignment. Below-floor posts are NOT dropped — the floor
	// is soft (answer 4): they only enter once the pools above it
	// cannot fill the batch.
	pools := map[string][]builderNote{
		PoolRatedGood:     {},
		PoolDisagreeing:   {},
		PoolRatedBad:      {},
		PoolBoD:           {},
		PoolStranger:      {},
	}
	for _, b := range classed {
		switch {
		case !b.rated && b.inGraph:
			pools[PoolBoD] = append(pools[PoolBoD], b)
		case !b.rated:
			pools[PoolStranger] = append(pools[PoolStranger], b)
		case b.quality < floor:
			pools[PoolRatedBad] = append(pools[PoolRatedBad], b)
		case b.agree < 0:
			pools[PoolDisagreeing] = append(pools[PoolDisagreeing], b)
		default:
			pools[PoolRatedGood] = append(pools[PoolRatedGood], b)
		}
	}

	// Within-pool order: quality descending for the rated pools
	// (the rank half of "window + rank + compose"), with the caller's
	// per-tag interest riding ALONGSIDE (feed tailoring): the boost is
	// bounded by interestBoostScale so it reorders near-equals without
	// outweighing quality — interest is a tiebreaker with teeth, never
	// a gate. BoD and stranger pools rank by interest alone (stable
	// sort: recency stays the order within equal interest) — nothing
	// else to rank on yet, and showing them at all IS the point.
	byQualityThenInterest := func(s []builderNote) {
		sort.SliceStable(s, func(i, j int) bool {
			return s[i].quality+interestBoostScale*s[i].interest >
				s[j].quality+interestBoostScale*s[j].interest
		})
	}
	byInterestThenRecency := func(s []builderNote) {
		sort.SliceStable(s, func(i, j int) bool { return s[i].interest > s[j].interest })
	}
	byQualityThenInterest(pools[PoolRatedGood])
	byQualityThenInterest(pools[PoolDisagreeing])
	byQualityThenInterest(pools[PoolRatedBad])
	byInterestThenRecency(pools[PoolBoD])
	byInterestThenRecency(pools[PoolStranger])

	// Quotas: explicit Quotas win when the map carries any recognized
	// pool; otherwise the default split derived from BoDShare and
	// AgreeSplit. Below-floor posts get no share by default — the
	// soft floor means they enter only through backfill.
	quotas := map[string]float64{}
	if len(req.Quotas) > 0 {
		for pool, w := range req.Quotas {
			if _, known := pools[pool]; known && w > 0 {
				quotas[pool] = w
			}
		}
	}
	if len(quotas) == 0 {
		ratedShare := 1 - bodShare
		quotas[PoolRatedGood] = ratedShare * agreeSplit
		quotas[PoolDisagreeing] = ratedShare * (1 - agreeSplit)
		quotas[PoolBoD] = bodShare
		// stranger and ratedBad stay at 0 — backfill only.
	}

	// The interleave: round-robin by quota weight. Each pool's
	// consumption rate is its quota share, so a 50/50 split yields
	// alternating picks, and a 0.3 BoD share yields roughly every
	// third slot. Quotas are TARGETS, not gates (answer 3): an
	// exhausted pool's remaining demand spills to the richest live
	// pool, and the batch stays full.
	total := 0.0
	for _, w := range quotas {
		total += w
	}
	if total <= 0 {
		// Degenerate config (all-zero quotas over recognized pools):
		// recency order is the honest fallback.
		return capFeed(notes, limit)
	}

	batchSize := capFeedLen(len(notes), limit)
	out := make([]network.Note, 0, batchSize)
	recentAuthors := make([]string, 0, authorSpreadSlots)
	served := map[string]int{}

	for len(out) < batchSize {
		// The pool with the highest remaining demand picks next:
		// demand = quota share of the batch minus picks already
		// served. Ties break on poolOrder's fixed order (map
		// iteration is random, and identical requests must compose
		// identically).
		best := ""
		bestDemand := 0.0
		live := false
		for _, pool := range poolOrder {
			s := pools[pool]
			if len(s) == 0 {
				continue
			}
			live = true
			demand := quotas[pool]*float64(batchSize) - float64(served[pool])
			if demand > bestDemand {
				bestDemand = demand
				best = pool
			}
		}
		if !live {
			break // every pool exhausted
		}
		if best == "" {
			// All quota demand is spent but pools still hold items —
			// the backfill rule (answer 3): quotas are targets, not
			// gates, so the richest live pool fills the rest and the
			// batch stays full.
			for _, pool := range poolOrder {
				if len(pools[pool]) > len(pools[best]) {
					best = pool
				}
			}
		}
		// Author spread is a constraint on the WHOLE composition (the
		// ticket's final constraint): when the chosen pool's every
		// candidate repeats one of the last authorSpreadSlots
		// authors, a live pool that can offer a fresh author takes
		// the slot instead — a wall must not occupy slots by default.
		// Quota demand yields to spread only at the margin (one slot
		// at a time), so the interleave's proportions survive; only
		// the wall breaks.
		if repeatsInPool(pools[best], recentAuthors) {
			for _, pool := range poolOrder {
				if pool != best && !repeatsInPool(pools[pool], recentAuthors) {
					best = pool
					break
				}
			}
		}
		pool := best
		// Author spread: skip ahead within the pool when the next
		// candidate's author appeared in the last authorSpreadSlots
		// slots — spread across a wall of one author's posts.
		s := pools[pool]
		pick := -1
		for i, b := range s {
			repeated := false
			for _, a := range recentAuthors {
				if a == b.note.Author.Node.Pubkey {
					repeated = true
					break
				}
			}
			if !repeated {
				pick = i
				break
			}
		}
		if pick < 0 {
			// Every remaining candidate repeats an author: take the
			// head anyway — a full feed beats pure spread.
			pick = 0
		}
		chosen := s[pick]
		pools[pool] = append(s[:pick], s[pick+1:]...)
		served[pool]++
		out = append(out, chosen.note)
		recentAuthors = append(recentAuthors, chosen.note.Author.Node.Pubkey)
		if len(recentAuthors) > authorSpreadSlots {
			recentAuthors = recentAuthors[1:]
		}
	}
	if len(out) == 0 {
		return capFeed(notes, limit)
	}
	return out
}

// poolOrder is the deterministic iteration order over the pools —
// map iteration order in Go is random, and a random pool order makes
// the interleave nondeterministic between identical requests.
var poolOrder = []string{PoolRatedGood, PoolDisagreeing, PoolRatedBad, PoolBoD, PoolStranger}

// repeatsInPool reports whether the pool can offer NO fresh author:
// every candidate repeats one of recentAuthors, or the pool is empty
// (an empty pool has nothing to offer by definition — the spread
// override must not switch to it).
func repeatsInPool(pool []builderNote, recentAuthors []string) bool {
	for _, b := range pool {
		r := false
		for _, a := range recentAuthors {
			if a == b.note.Author.Node.Pubkey {
				r = true
				break
			}
		}
		if !r {
			return false
		}
	}
	return true
}

// capFeedLen is capFeed's length computation without the slicing:
// the builder needs the batch size up front to derive per-pool
// targets from the quota weights.
func capFeedLen(n, limit int) int {
	if limit <= 0 {
		limit = DefaultFeedLimit
	}
	if limit > maxFeedLimit {
		limit = maxFeedLimit
	}
	if n < limit {
		return n
	}
	return limit
}
