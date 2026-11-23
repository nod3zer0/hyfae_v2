package post

import (
	"context"
	"math"
	"sort"
	"strings"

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
	// derivedAgreeSplitMin/Max clamp the pool-derived AgreeSplit default
	// (ADR 0033): the split tilts toward the viewer's bigger agree pool
	// but can never monopolize either side.
	derivedAgreeSplitMin = 0.25
	derivedAgreeSplitMax = 0.75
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
	// weighted is the viewer-specific confidence-weighted projection
	// (subjective-logic ticket 15): when the viewer has an engine,
	// `quality` above IS this projection's P — the crowd mean moved
	// to crowdQuality for the engagement surface — and weighted says
	// whether any qualified evidence backed it. With no engine the
	// pre-ticket crowd behavior stands (quality = crowd mean).
	weighted     bool
	crowdQuality float64
	inGraph      bool
	// trust is the viewer's trust in the post's author under the feed's
	// tag set (ADR 0033), resolved once here so the sorts never
	// re-query the engine. Neutral 0.5 for an author absent from the
	// graph — Known absent means unknown, never a lying zero.
	trust float64
	// pred / predKnown carry the stance model's predicted agreement
	// (ADR 0033): the viewer's expected lean toward this post's author
	// under the tag set, from the viewer's own stated rating history.
	// A private sort key — never rendered, never propagated (ADR 0009's
	// amendment); predKnown false is the cold model, prediction 0.
	pred      float64
	predKnown bool
	// ownRated / ownAgree are the viewer's own rating of THIS post
	// (ADR 0033): the strongest lean signal there is — what the viewer
	// actually stated beats both the crowd's average and the model's
	// prediction for the author.
	ownRated bool
	ownAgree float64
	// interest is the caller's interest weight for this note's
	// strongest tag (feed tailoring), 0 when no weight applies.
	interest float64
}

// stanceModel is the viewer's own agreement history (ADR 0033): the
// per-(tag, author) and per-author averages of agreements THIS viewer
// stated. Built once per composed feed call; viewer-local and private
// by construction — the ADR 0009 amendment's whole point is that this
// never leaves the feed's own ordering.
type stanceModel struct {
	byTagAuthor map[string]map[string]float64
	byAuthor    map[string]float64
}

// predict returns the viewer's expected agreement with author under
// tagSet: the per-(tag, author) average for the first set tag that has
// one (set order is request priority), else the per-author average,
// else not found. Not found is the cold model — the caller falls back
// to the crowd's average, exactly the pre-0033 behavior.
func (s *stanceModel) predict(tagSet []string, author string) (float64, bool) {
	if s == nil {
		return 0, false
	}
	for _, tag := range tagSet {
		if m := s.byTagAuthor[tag]; m != nil {
			if v, ok := m[author]; ok {
				return v, true
			}
		}
	}
	if v, ok := s.byAuthor[author]; ok {
		return v, true
	}
	return 0, false
}

// loadStances reads the viewer's own agreement history for the stance
// model's two tiers. Each tier degrades independently (an empty tier
// is simply absent); both empty or both failed returns nil — the cold
// model, the pre-0033 crowd-only behavior.
func (p *Post) loadStances(ctx context.Context) *stanceModel {
	if p.ratings == nil {
		return nil
	}
	s := &stanceModel{}
	if byTagAuthor, err := p.ratings.AvgAgreementByTagAuthor(ctx, p.self); err == nil && len(byTagAuthor) > 0 {
		s.byTagAuthor = byTagAuthor
	}
	if byAuthor, err := p.ratings.AvgAgreementByAuthor(ctx, p.self); err == nil && len(byAuthor) > 0 {
		s.byAuthor = byAuthor
	}
	if s.byTagAuthor == nil && s.byAuthor == nil {
		return nil
	}
	return s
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
	// AgreeSplit: an explicit number in (0,1) wins exactly as it
	// always has; a value at or beyond 1 re-centers to 0.5 (outside
	// (0,1) is meaningless). An omitted (zero/negative) split is no
	// longer a flat 0.5-for-everyone — it derives from the viewer's
	// actual pool sizes once the pools exist (below, ADR 0033).
	agreeSplit := req.AgreeSplit
	deriveSplit := agreeSplit <= 0
	if agreeSplit >= 1 {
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
		summaries   map[string]repository.RatingSummary
		engine      *wot.WoTEngine
		ratingsByID map[string][]repository.QualityRating
		err         error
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
		// The per-rater rows pre-load once for the window (the sweep's
		// performance M1, ticket 12): the order's projection below used
		// to fire one RatingsForPost per rated note. Fail-open like the
		// summaries: a broken read keeps the crowd-only behavior.
		if ratingsByID, err = p.ratings.RatingsForPosts(ctx, ids); err != nil {
			ratingsByID = map[string][]repository.QualityRating{}
		}
	}
	if p.wotStore != nil {
		engine, err = wot.Rehydrate(ctx, p.wotStore)
		if err != nil {
			return capFeed(notes, limit)
		}
	}
	// The stance model (ADR 0033): the viewer's own stated agreement
	// history, per (tag, author) and per author. Viewer-local and
	// private — its only consumer is this feed's order (ADR 0009's
	// amendment); a failed or empty read is the old crowd-only
	// behavior, never a failed feed.
	stances := p.loadStances(ctx)

	classed := make([]builderNote, len(notes))
	for i, n := range notes {
		b := builderNote{note: n, inGraph: true}
		if sum, ok := summaries[n.ID]; ok && sum.NumRaters > 0 {
			b.rated = true
			b.quality = sum.AvgQuality
			b.crowdQuality = sum.AvgQuality
			b.agree = sum.AvgAgreement
		}
		// Subjective-logic ticket 15: with a viewer engine, the blend's
		// quality term becomes the confidence-weighted projection of
		// the rater rows this viewer's WoT can vouch for — self-ratings
		// excluded, unknown raters unqualified, honest neutral 0.5 when
		// no qualified evidence exists. The crowd mean stays on
		// crowdQuality for the engagement surface; the order tells the
		// truth about evidence, the chip still tells the crowd's.
		// Without an engine there is no viewer projection at all and
		// the pre-ticket crowd behavior stands, named here.
		if engine != nil && p.ratings != nil && b.rated {
			if rows := ratingsByID[n.ID]; rows != nil {
				proj := projectQuality(rows, engine, tagSet, n.Author.Node.Pubkey)
				// Zero qualified raters (the viewer's graph knows
				// nobody who judged this post) keeps the crowd's whole
				// behavior — quality, floor, pool — the ticket's own
				// "keep posts in existing benefit-of-the-doubt/
				// backfill" rule: a crowd-0.1 post the viewer cannot
				// personally vouch for is not rescued to neutral by
				// the viewer's ignorance of its raters. The projection
				// orders the moment ANY rater is qualified; thin
				// qualified evidence never falls back to the crowd
				// mean ("do not silently fall back whenever trusted
				// coverage weak").
				if proj.Qualified {
					b.quality = proj.P
					b.weighted = true
				}
			}
		}
		// The viewer's own rating of THIS post (ADR 0033): a point
		// read per window post, the SummaryForPosts loop precedent —
		// the window bounds it at 30. ErrNotFound (the common case,
		// not rated) is not an error here.
		if p.ratings != nil {
			if own, err := p.ratings.Get(ctx, n.ID, p.self); err == nil {
				b.ownRated = true
				b.ownAgree = own.Agreement
			}
		}
		if v, ok := stances.predict(tagSet, n.Author.Node.Pubkey); ok {
			b.pred, b.predKnown = v, true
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
		// The agree-axis lean (ADR 0033): the viewer's own stated
		// agreement with THIS post first, then the stance model's
		// prediction for its author, and only then the crowd's average —
		// the viewer's lean always outranks the room's.
		lean := b.agree
		if b.predKnown {
			lean = b.pred
		}
		if b.ownRated {
			lean = b.ownAgree
		}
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
		case lean < 0:
			pools[PoolDisagreeing] = append(pools[PoolDisagreeing], b)
		default:
			pools[PoolRatedGood] = append(pools[PoolRatedGood], b)
		}
	}

	// Within-pool order (ADR 0033): the rated pools rank by the blended
	// score — (1-trustShare)*avgQuality + trustShare*trustInAuthor — so
	// trust in the author and the post's ratings combine; TrustShare 0
	// is exactly the old quality-only order. The caller's per-tag
	// interest weight (feed tailoring) rides ON TOP of that blend,
	// capped by interestBoostScale so it reorders near-equals without
	// outweighing quality or trust: interest stays a signal with teeth,
	// never a gate, and the pool quotas below it are untouched by it.
	// The unrated pools rank by prediction confidence first (abs(pred)
	// desc — the ones the stance model is most sure about, either way,
	// come first), then interest, then author trust, so a cold model
	// degrades to the interest-then-trust order the tailoring pass
	// described, and a trust-neutral graph to recency (stable sort).
	byScore := func(s []builderNote) {
		sort.SliceStable(s, func(i, j int) bool {
			si := (1-trustShare)*s[i].quality + trustShare*s[i].trust + interestBoostScale*s[i].interest
			sj := (1-trustShare)*s[j].quality + trustShare*s[j].trust + interestBoostScale*s[j].interest
			return si > sj
		})
	}
	byPrediction := func(s []builderNote) {
		sort.SliceStable(s, func(i, j int) bool {
			ai, aj := math.Abs(s[i].pred), math.Abs(s[j].pred)
			if ai != aj {
				return ai > aj
			}
			if s[i].interest != s[j].interest {
				return s[i].interest > s[j].interest
			}
			return s[i].trust > s[j].trust
		})
	}
	byScore(pools[PoolRatedGood])
	byScore(pools[PoolDisagreeing])
	byScore(pools[PoolRatedBad])
	byScore(pools[PoolDistrusted])
	byPrediction(pools[PoolBoD])
	byPrediction(pools[PoolStranger])

	// The derived AgreeSplit (ADR 0033): when the request omits the
	// dial, the default centers on the viewer's actual agree-pool
	// sizes instead of 0.5-for-everyone — a viewer whose lean history
	// leaves one side chronically unfilled stops receiving a page
	// whose quota degenerates into backfill. Clamped to
	// [0.25, 0.75] so the split can tilt toward the bigger pool but
	// never monopolize either side; an explicit client number never
	// reaches this branch and wins exactly as before.
	if deriveSplit {
		agreePool, disagreePool := len(pools[PoolRatedGood]), len(pools[PoolDisagreeing])
		switch {
		case agreePool+disagreePool == 0:
			// No rated candidates at all: the flat 0.5 default —
			// there is no pool shape to derive from.
			agreeSplit = 0.5
		default:
			agreeSplit = float64(agreePool) / float64(agreePool+disagreePool)
			if agreeSplit < derivedAgreeSplitMin {
				agreeSplit = derivedAgreeSplitMin
			}
			if agreeSplit > derivedAgreeSplitMax {
				agreeSplit = derivedAgreeSplitMax
			}
		}
	}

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
	recentClusters := make([]string, 0, authorSpreadSlots)
	served := map[string]int{}
	clusters := make(map[string]string, batchSize)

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
		if repeatsInPool(pools[best], recentAuthors, recentClusters, clusters) {
			for _, pool := range poolOrder {
				if pool != best && !repeatsInPool(pools[pool], recentAuthors, recentClusters, clusters) {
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
			key := campaignKey(b.note.Content)
			repeated := false
			for _, a := range recentClusters {
				if a == key {
					repeated = true
					break
				}
			}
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
		chosenKey := campaignKey(chosen.note.Content)
		clusters[chosen.note.ID] = chosenKey
		recentAuthors = append(recentAuthors, chosen.note.Author.Node.Pubkey)
		if len(recentAuthors) > authorSpreadSlots {
			recentAuthors = recentAuthors[1:]
		}
		recentClusters = append(recentClusters, chosenKey)
		if len(recentClusters) > authorSpreadSlots {
			recentClusters = recentClusters[1:]
		}
	}
	if len(out) == 0 {
		return capFeed(notes, limit)
	}
	return out
}

// spreadByCampaign is the All/follow feed's share of the anti-astroturf
// spread (the tag feeds' buildFeed carries its own): one greedy walk
// over the composed page, emitting the first note whose campaign
// cluster AND author are absent from the last authorSpreadSlots slots —
// a wall of fresh accounts restating one argument occupies at most the
// spread window before a distinct voice takes a slot. A full wall with
// no distinct voice left degrades to the head (a full feed beats pure
// spread), the same rule buildFeed's pick loop runs.
func spreadByCampaign(notes []network.Note) []network.Note {
	if len(notes) <= authorSpreadSlots+1 {
		return notes
	}
	recentAuthors := make([]string, 0, authorSpreadSlots)
	recentClusters := make([]string, 0, authorSpreadSlots)
	out := make([]network.Note, 0, len(notes))
	rest := append([]network.Note{}, notes...)
	for len(out) < len(notes) {
		pick := -1
		for i, n := range rest {
			repeated := false
			key := campaignKey(n.Content)
			for _, a := range recentClusters {
				if a == key {
					repeated = true
					break
				}
			}
			// An empty author is not an identity: authorless notes
			// never repeat each other through the author leg (the
			// cluster leg still applies to them).
			if n.Author.Node.Pubkey != "" {
				for _, a := range recentAuthors {
					if a == n.Author.Node.Pubkey {
						repeated = true
						break
					}
				}
			}
			if !repeated {
				pick = i
				break
			}
		}
		if pick < 0 {
			pick = 0
		}
		chosen := rest[pick]
		rest = append(rest[:pick], rest[pick+1:]...)
		out = append(out, chosen)
		recentAuthors = append(recentAuthors, chosen.Author.Node.Pubkey)
		if len(recentAuthors) > authorSpreadSlots {
			recentAuthors = recentAuthors[1:]
		}
		recentClusters = append(recentClusters, campaignKey(chosen.Content))
		if len(recentClusters) > authorSpreadSlots {
			recentClusters = recentClusters[1:]
		}
	}
	return out
}

// campaignKey is the anti-astroturf cluster key: the note content's
// normalized 80-character prefix (case, whitespace runs and punctuation
// collapsed — the same conservative shape the harness's own-post dedup
// uses). A wall of fresh accounts restating one argument shares one
// key, and the spread treats the cluster as ONE voice: the Sybil
// question ("hundreds of accounts sway the feed") is answered at the
// composition line, where a coordinated campaign's total stranger-band
// share collapses to what any single author could hold. Genuinely
// distinct posts from distinct authors share nothing and spread
// normally.
func campaignKey(content string) string {
	var b strings.Builder
	lastSpace := false
	n := 0
	for _, r := range strings.ToLower(content) {
		if n >= 80 {
			break
		}
		switch {
		case r == ' ' || r == '\t' || r == '\n':
			if !lastSpace {
				b.WriteByte(' ')
				n++
			}
			lastSpace = true
		case r == ',' || r == '.' || r == '!' || r == '?' || r == ';' || r == ':' ||
			r == '"' || r == '\'' || r == '-' || r == '(' || r == ')':
			lastSpace = false
		default:
			b.WriteRune(r)
			n++
			lastSpace = false
		}
	}
	return b.String()
}

// poolOrder is the deterministic iteration order over the pools —
// map iteration order in Go is random, and a random pool order makes
// the interleave nondeterministic between identical requests.
var poolOrder = []string{PoolRatedGood, PoolDisagreeing, PoolRatedBad, PoolBoD, PoolStranger, PoolDistrusted}

// repeatsInPool reports whether the pool can offer NO fresh author:
// every candidate repeats one of recentAuthors, or the pool is empty
// (an empty pool has nothing to offer by definition — the spread
// override must not switch to it).
func repeatsInPool(pool []builderNote, recentAuthors, recentClusters []string, clusters map[string]string) bool {
	for _, b := range pool {
		r := false
		key := clusters[b.note.ID]
		if key == "" {
			key = campaignKey(b.note.Content)
			clusters[b.note.ID] = key
		}
		for _, a := range recentClusters {
			if a == key {
				r = true
				break
			}
		}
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
