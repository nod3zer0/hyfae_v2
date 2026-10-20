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
	// defaultTrustShare is how much author trust weighs into the
	// within-pool rank by default (ADR 0033): ratings stay the primary
	// signal, trust tilts ties and near-ties.
	defaultTrustShare = 0.3
	// defaultDistrustFloor is the author-trust level below which posts
	// are demoted to backfill-only (ADR 0033): low enough that only the
	// graph's genuinely low entries fall through, high enough that a
	// known-but-cold author (a 0.1 from one old rating) is not erased.
	defaultDistrustFloor = 0.15
	// authorSpreadSlots is how many of the last slots a repeated
	// author skips ahead over (the ticket's "~3").
	authorSpreadSlots = 3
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
	// PoolDistrusted: author below the DistrustFloor (ADR 0033) —
	// backfill-only, regardless of the post's own ratings.
	PoolDistrusted = "distrusted"
)

// builderNote is one post's builder-side classification: the note
// plus everything the pool assignment and rank need.
type builderNote struct {
	note    network.Note
	rated   bool
	quality float64
	agree   float64
	inGraph bool
	// trust is the viewer's trust in the post's author under the feed's
	// tag set (ADR 0033), resolved once here so the sorts never
	// re-query the engine. Neutral 0.5 for an author absent from the
	// graph — Known absent means unknown, never a lying zero.
	trust float64
}

// authorTrust resolves the viewer's trust in pubkey under tagSet: the
// best per-tag score across the set (any-of semantics — the set's
// members are alternative contexts, and the strongest is the one that
// should rank), falling back to the overall best score, then 0.5
// neutral when the author is absent from the graph entirely. A nil
// engine (no trust store configured) is neutral for everyone.
func authorTrust(engine *wot.WoTEngine, tagSet []string, pubkey string) float64 {
	if engine == nil {
		return 0.5
	}
	best, found := 0.0, false
	for _, tag := range tagSet {
		if s, ok := engine.GetScore(tag, pubkey); ok && (!found || s > best) {
			best, found = s, true
		}
	}
	if found {
		return best
	}
	if s := engine.OverallScore(pubkey); s > 0 {
		return s
	}
	if engine.Known(pubkey) {
		return 0 // in the graph with no positive score: genuinely low
	}
	return 0.5 // absent: unknown, not distrusted
}

// buildFeed composes the ranked tag feed. Input is the tag-matched,
// off-topic-detached notes in newest-first order (ListByTag's
// contract); output is the composed batch, whose order IS the
// display order. Errors degrade to the recency order — a broken
// ratings read never blanks the feed (the ticket's degradation
// stance: full feed beats pure composition).
func (p *Post) buildFeed(ctx context.Context, notes []network.Note, req FeedRankParams, tagSet []string, limit int) []network.Note {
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
	trustShare := req.TrustShare
	if trustShare <= 0 || trustShare >= 1 {
		trustShare = defaultTrustShare
	}
	distrustFloor := req.DistrustFloor
	if distrustFloor <= 0 {
		distrustFloor = defaultDistrustFloor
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
		b.trust = authorTrust(engine, tagSet, n.Author.Node.Pubkey)
		classed[i] = b
	}

	// Pool assignment. Below-floor posts are NOT dropped — the floor
	// is soft (answer 4): they only enter once the pools above it
	// cannot fill the batch.
	pools := map[string][]builderNote{
		PoolRatedGood:   {},
		PoolDisagreeing: {},
		PoolRatedBad:    {},
		PoolBoD:         {},
		PoolStranger:    {},
		PoolDistrusted:  {},
	}
	for _, b := range classed {
		switch {
		// The distrust gate comes first (ADR 0033): a below-floor
		// author's posts are demoted regardless of their own ratings —
		// low trust costs slots before quality can earn them back.
		// Only graph-known authors can fall through (absent authors are
		// neutral 0.5, above any sane floor), so the stranger pool's
		// population is untouched.
		case b.trust < distrustFloor:
			pools[PoolDistrusted] = append(pools[PoolDistrusted], b)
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

	// Within-pool order (ADR 0033): the rated pools rank by the blended
	// score — (1-trustShare)*avgQuality + trustShare*trustInAuthor — so
	// trust in the author and the post's ratings combine; TrustShare 0
	// is exactly the old quality-only order. The unrated pools rank by
	// author trust desc (trust is the only signal they carry); ties
	// keep the input recency order through the stable sort, so a
	// stranger-only graph still composes as before.
	byScore := func(s []builderNote) {
		sort.SliceStable(s, func(i, j int) bool {
			si := (1-trustShare)*s[i].quality + trustShare*s[i].trust
			sj := (1-trustShare)*s[j].quality + trustShare*s[j].trust
			return si > sj
		})
	}
	byTrust := func(s []builderNote) {
		sort.SliceStable(s, func(i, j int) bool { return s[i].trust > s[j].trust })
	}
	byScore(pools[PoolRatedGood])
	byScore(pools[PoolDisagreeing])
	byScore(pools[PoolRatedBad])
	byScore(pools[PoolDistrusted])
	byTrust(pools[PoolBoD])
	byTrust(pools[PoolStranger])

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
		// stranger, ratedBad, and distrusted stay at 0 — backfill only.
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
var poolOrder = []string{PoolRatedGood, PoolDisagreeing, PoolRatedBad, PoolBoD, PoolStranger, PoolDistrusted}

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
