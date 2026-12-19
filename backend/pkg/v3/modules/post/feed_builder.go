package post

import (
	"math"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/feedpool"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	defaultQualityFloor  = 0.4
	defaultTrustShare    = 0.3
	defaultBoDShare      = 0.15
	defaultDistrustFloor = 0.15
	defaultTrustedCutoff = 0.5
	defaultReadDepth     = 150
	campaignSpreadSlots  = 3
	interestBoostScale   = 0.25
	lightTrustWeight     = 0.15
	rateFairnessWeight   = 0.15
	// repostBoostScale caps what any repost count can add to a pool
	// score: the saturating sqrt keeps one extra reposter worth less
	// than the last (1 reposter ≈ +0.15, 4 ≈ +0.3, 16 ≈ the cap), so a
	// repost wall cannot dominate trust and quality — it reorders, not
	// overrules (the same bounded-boost guardrail the rated pool's
	// quality boost obeys). W2's composed-path half: a repost now
	// changes what the ranked feeds show, not only the hot weave.
	repostBoostScale = 0.45
	// bridgeAgreementBoost caps what the 6c disagreement-zone term can
	// add to a pool score: gentle by design — a full zone intersection
	// reorders within a pool but cannot displace a trusted-pool post
	// into a rated-pool slot (pool quotas are untouched, the echo-
	// chamber guardrail stands).
	bridgeAgreementBoost = 0.2
)

var composedPoolOrder = []string{
	repository.PoolTrusted, repository.PoolRated, repository.PoolBoD, repository.PoolBackfill,
}

type poolCandidate struct {
	row       repository.FeedPoolRow
	pool      string
	score     float64
	leanAgree bool
}

type composedFeedPage struct {
	notes   []network.Note
	ask     *repository.FeedAsk
	hasMore bool
	cursor  *FeedCursor
	// locality maps each served note to near, wider, or explore. Nil on
	// explicit legacy-quota reads; the default composed read populates it.
	locality       map[string]string
	sparseLocality []string
}

// composeFeedPage derives first-match pools from stored columns, then composes
// one stable page. No ratings query, stance prediction or WoT rehydrate occurs
// here: those are write-time materialization concerns.
func composeEvidenceFeedPage(rows []repository.FeedPoolRow, asks []repository.FeedAsk, self string, req FeedRankParams, before *FeedCursor, limit int) composedFeedPage {
	lim := feedLimit(limit)
	servedPosts, servedAsks := cursorServed(before)

	pools := map[string][]poolCandidate{
		repository.PoolTrusted: {}, repository.PoolRated: {},
		repository.PoolBoD: {}, repository.PoolBackfill: {},
	}
	floor := normalizedUnit(req.QualityFloor, defaultQualityFloor)
	distrustFloor := normalizedUnit(req.DistrustFloor, defaultDistrustFloor)
	for _, row := range rows {
		author := row.Note.Author.Node.Pubkey
		if self != "" && author == self {
			row.Followed, row.InGraph, row.Unknown = true, true, false
		}
		if servedPosts[row.Note.ID] {
			continue
		}
		pool := firstMatchPool(row, floor, distrustFloor)
		// ADR 0033's strongest lean: a post the viewer has rated pools
		// by the viewer's OWN agreement sign, even when the crowd leans
		// the other way. The materialized row carries the own rating's
		// consequence separately from the crowd mean, so the read
		// applies it here — the write-time lean overwrite covers stores
		// built with the local pubkey, this covers the rest.
		leanAgree := row.Lean >= 0
		if row.OwnRated {
			leanAgree = row.OwnAgreement >= 0
		}
		candidate := poolCandidate{
			row: row, pool: pool, leanAgree: leanAgree,
			score: poolScore(row, pool, req.TagWeights, req.DisagreementZone),
		}
		pools[pool] = append(pools[pool], candidate)
	}

	depth := req.Depth
	if depth <= 0 {
		depth = defaultReadDepth
	}
	for name, candidates := range pools {
		sortPoolCandidates(candidates)
		if req.exploreOrder {
			sortExploreCandidates(candidates, req.ExploreSeed)
		}
		if len(candidates) > depth {
			candidates = candidates[:depth]
		}
		pools[name] = authorSweeps(candidates)
	}
	pools[repository.PoolRated] = alternateAgreement(pools[repository.PoolRated], req.AgreeSplit)

	var ask *repository.FeedAsk
	for i := range asks {
		if !servedAsks[asks[i].ID] {
			ask = &asks[i]
			break
		}
	}

	postSlots := lim
	if ask != nil && postSlots > 0 {
		postSlots--
	}
	available := 0
	for _, candidates := range pools {
		available += len(candidates)
	}
	if postSlots > available {
		postSlots = available
	}
	askAvailable := false
	for i := range asks {
		if !servedAsks[asks[i].ID] {
			askAvailable = true
			if ask != nil && asks[i].ID == ask.ID {
				continue
			}
			break
		}
	}
	hasMore := available > postSlots || askAvailable

	trustShare := normalizedUnit(req.TrustShare, defaultTrustShare)
	quotas := recognizedQuotas(req.Quotas)
	if len(quotas) == 0 {
		quotas = map[string]float64{
			repository.PoolTrusted: trustShare,
			repository.PoolRated:   (1 - trustShare) * (1 - defaultBoDShare),
			repository.PoolBoD:     (1 - trustShare) * defaultBoDShare,
		}
	}

	out := make([]network.Note, 0, postSlots)
	next := beforeServedCopy(before)
	servedCount := map[string]int{}
	type recentCampaign struct {
		key, author string
	}
	recent := make([]recentCampaign, 0, campaignSpreadSlots)
	for len(out) < postSlots {
		name := nextPool(pools, quotas, servedCount, postSlots)
		if name == "" {
			break
		}
		candidates := pools[name]
		pick := 0
		for i, candidate := range candidates {
			conflict := false
			for _, campaign := range recent {
				if campaign.key == candidate.row.CampaignKey && campaign.author != "" && campaign.author != candidate.row.Note.Author.Node.Pubkey {
					conflict = true
					break
				}
			}
			if !conflict {
				pick = i
				break
			}
		}
		chosen := candidates[pick]
		pools[name] = append(candidates[:pick], candidates[pick+1:]...)
		out = append(out, chosen.row.Note)
		servedCount[name]++
		next.Served[name] = append(next.Served[name], chosen.row.Note.ID)
		recent = append(recent, recentCampaign{chosen.row.CampaignKey, chosen.row.Note.Author.Node.Pubkey})
		if len(recent) > campaignSpreadSlots {
			recent = recent[1:]
		}
	}
	if ask != nil {
		next.Asks = append(next.Asks, ask.ID)
	}

	var cursor *FeedCursor
	if hasMore {
		cursor = next
		if len(out) > 0 {
			last := out[len(out)-1]
			cursor.CreatedAt, cursor.EventID = last.Timestamp.Unix(), last.ID
		} else if before != nil {
			cursor.CreatedAt, cursor.EventID = before.CreatedAt, before.EventID
		}
	}
	return composedFeedPage{notes: out, ask: ask, hasMore: hasMore, cursor: cursor}
}

func firstMatchPool(row repository.FeedPoolRow, qualityFloor, distrustFloor float64) string {
	return row.Pool(qualityFloor, distrustFloor)
}

func normalizedUnit(value, fallback float64) float64 {
	if value <= 0 || value >= 1 {
		return fallback
	}
	return value
}

func poolScore(row repository.FeedPoolRow, pool string, interests map[string]float64, disagreementZone map[string]float64) float64 {
	interest := 0.0
	for _, tag := range row.Note.Tags {
		if weight := interests[tag]; weight > interest {
			interest = weight
		}
	}
	// The spread term is pool-agnostic: a repost is a reader action, not
	// a trust or quality opinion, so it adds the same bounded boost in
	// every pool (W2). Zero reposts contribute zero. The sqrt curve
	// saturates: one reposter ≈ +0.15, four ≈ +0.3, and sixteen-plus
	// reach the 0.45 cap — a repost wall reorders, never overrules.
	repostBoost := 0.0
	if row.Reposts > 0 {
		repostBoost = repostBoostScale * math.Sqrt(float64(row.Reposts)/16)
		if repostBoost > repostBoostScale {
			repostBoost = repostBoostScale
		}
	}
	// The 6c bridge-agreement visibility term: a post whose endorsement
	// set (raters) intersects the reader's disagreement zone earns a
	// small bounded rank bonus FOR THIS READER — cross-camp endorsement
	// of a post is exactly the signal that should carry it across the
	// camp line. Gentle (capped below the repost boost), per-reader
	// only, zero when the zone is empty (fail-open). The zone weight is
	// the reader's disagreement with that rater; the bonus sums it over
	// the post's raters and saturates at bridgeAgreementBoost.
	bridgeBoost := 0.0
	if len(disagreementZone) > 0 {
		for _, rater := range row.RaterPubkeys {
			bridgeBoost += disagreementZone[rater]
		}
		if bridgeBoost > bridgeAgreementBoost {
			bridgeBoost = bridgeAgreementBoost
		}
	}
	switch pool {
	case repository.PoolTrusted:
		return row.Trust + interestBoostScale*interest + repostBoost + bridgeBoost
	case repository.PoolRated:
		return row.Quality*(1-lightTrustWeight*row.Trust) + lightTrustWeight*row.Trust + interestBoostScale*interest + repostBoost + bridgeBoost
	case repository.PoolBoD:
		return 0.5 + interestBoostScale*interest + repostBoost + bridgeBoost
	default:
		score := row.Quality + interestBoostScale*interest + repostBoost + bridgeBoost
		if row.Trust < defaultDistrustFloor {
			score -= 2
		}
		return score
	}
}

func sortPoolCandidates(rows []poolCandidate) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		if !rows[i].row.Note.Timestamp.Equal(rows[j].row.Note.Timestamp) {
			return rows[i].row.Note.Timestamp.After(rows[j].row.Note.Timestamp)
		}
		return rows[i].row.Note.ID > rows[j].row.Note.ID
	})
}

// authorSweeps emits one post per author per sweep. A seven-day posting-rate
// penalty changes AUTHOR order, not a post's quality: a quiet author's best row
// gets its turn ahead of a firehose's surplus.
func authorSweeps(rows []poolCandidate) []poolCandidate {
	byAuthor := map[string][]poolCandidate{}
	for _, row := range rows {
		author := row.row.Note.Author.Node.Pubkey
		byAuthor[author] = append(byAuthor[author], row)
	}
	out := make([]poolCandidate, 0, len(rows))
	for len(out) < len(rows) {
		heads := make([]poolCandidate, 0, len(byAuthor))
		for author, candidates := range byAuthor {
			if len(candidates) > 0 {
				heads = append(heads, candidates[0])
				byAuthor[author] = candidates[1:]
			}
		}
		sort.SliceStable(heads, func(i, j int) bool {
			si := heads[i].score - rateFairnessWeight*math.Log1p(heads[i].row.PostingRatePerDay)
			sj := heads[j].score - rateFairnessWeight*math.Log1p(heads[j].row.PostingRatePerDay)
			if si != sj {
				return si > sj
			}
			return heads[i].row.Note.ID > heads[j].row.Note.ID
		})
		out = append(out, heads...)
	}
	return out
}

func alternateAgreement(rows []poolCandidate, split float64) []poolCandidate {
	if len(rows) < 2 {
		return rows
	}
	split = normalizedUnit(split, 0.5)
	out := make([]poolCandidate, 0, len(rows))
	agree, disagree := 0, 0
	for len(rows) > 0 {
		wantAgree := split > 0 && float64(agree) <= split*float64(agree+disagree)
		pick := -1
		for i, row := range rows {
			if row.leanAgree == wantAgree {
				pick = i
				break
			}
		}
		if pick < 0 {
			pick = 0
		}
		chosen := rows[pick]
		rows = append(rows[:pick], rows[pick+1:]...)
		out = append(out, chosen)
		if chosen.leanAgree {
			agree++
		} else {
			disagree++
		}
	}
	return out
}

func recognizedQuotas(explicit map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for name, weight := range explicit {
		if weight <= 0 {
			continue
		}
		switch name {
		case repository.PoolTrusted, repository.PoolRated, repository.PoolBoD, repository.PoolBackfill:
			out[name] = weight
		}
	}
	return out
}

func nextPool(pools map[string][]poolCandidate, quotas map[string]float64, served map[string]int, size int) string {
	best, bestDemand := "", 0.0
	for _, name := range composedPoolOrder {
		if len(pools[name]) == 0 {
			continue
		}
		demand := quotas[name]*float64(size) - float64(served[name])
		if demand > bestDemand {
			best, bestDemand = name, demand
		}
	}
	if best == "" {
		richest := -1
		for _, name := range composedPoolOrder {
			if len(pools[name]) > richest {
				best, richest = name, len(pools[name])
			}
		}
	}
	return best
}

func cursorServed(cursor *FeedCursor) (map[string]bool, map[string]bool) {
	posts, asks := map[string]bool{}, map[string]bool{}
	if cursor == nil {
		return posts, asks
	}
	for _, ids := range cursor.Served {
		for _, id := range ids {
			posts[id] = true
		}
	}
	for _, id := range cursor.Asks {
		asks[id] = true
	}
	return posts, asks
}

func beforeServedCopy(before *FeedCursor) *FeedCursor {
	out := &FeedCursor{Served: map[string][]string{}, Asks: []string{}}
	if before == nil {
		return out
	}
	for name, ids := range before.Served {
		out.Served[name] = append([]string(nil), ids...)
	}
	out.Asks = append(out.Asks, before.Asks...)
	return out
}

// spreadByCampaign remains the recency-only Shelf/object ordering aid. Pool
// composition has its own different-author campaign check above.
func spreadByCampaign(notes []network.Note) []network.Note {
	if len(notes) <= campaignSpreadSlots+1 {
		return notes
	}
	type recent struct{ key, author string }
	var window []recent
	out := make([]network.Note, 0, len(notes))
	rest := append([]network.Note(nil), notes...)
	for len(out) < len(notes) {
		pick := 0
		for i, note := range rest {
			key := feedpool.CampaignKey(note.Content)
			conflict := false
			for _, prior := range window {
				if prior.key == key && prior.author != note.Author.Node.Pubkey {
					conflict = true
					break
				}
			}
			if !conflict {
				pick = i
				break
			}
		}
		chosen := rest[pick]
		rest = append(rest[:pick], rest[pick+1:]...)
		out = append(out, chosen)
		window = append(window, recent{feedpool.CampaignKey(chosen.Content), chosen.Author.Node.Pubkey})
		if len(window) > campaignSpreadSlots {
			window = window[1:]
		}
	}
	return out
}

func capFeedLen(n, limit int) int {
	lim := feedLimit(limit)
	if n < lim {
		return n
	}
	return lim
}
