package post

import (
	"bytes"
	"crypto/sha256"
	"math"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	LocalityNear    = "near"
	LocalityWider   = "wider"
	LocalityExplore = "explore"

	defaultNearShare    = 0.60
	defaultWiderShare   = 0.25
	defaultExploreShare = 0.15
)

var localityLaneOrder = []string{LocalityNear, LocalityWider, LocalityExplore}

// composeFeedPage preserves explicitly requested evidence-pool quotas. The
// default composition adds a second, orthogonal allocation: locality decides
// who gets exposure, while the existing evidence pools decide ordering within
// each locality lane.
func composeFeedPage(rows []repository.FeedPoolRow, asks []repository.FeedAsk, self string, req FeedRankParams, before *FeedCursor, limit int) composedFeedPage {
	if len(recognizedQuotas(req.Quotas)) > 0 {
		return composeEvidenceFeedPage(rows, asks, self, req, before, limit)
	}
	return composeLocalizedFeedPage(rows, asks, self, req, before, limit)
}

func composeLocalizedFeedPage(rows []repository.FeedPoolRow, asks []repository.FeedAsk, self string, req FeedRankParams, before *FeedCursor, limit int) composedFeedPage {
	lim := feedLimit(limit)
	_, servedAsks := cursorServed(before)
	shares := localityShares(req)
	evidenceQuotas := map[string]float64{
		repository.PoolTrusted: normalizedUnit(req.TrustShare, defaultTrustShare),
		repository.PoolRated:   (1 - normalizedUnit(req.TrustShare, defaultTrustShare)) * (1 - defaultBoDShare),
		repository.PoolBoD:     (1 - normalizedUnit(req.TrustShare, defaultTrustShare)) * defaultBoDShare,
	}

	pages := make(map[string]composedFeedPage, len(localityLaneOrder))
	laneNotes := make(map[string][]network.Note, len(localityLaneOrder))
	available := 0
	moreInLanes := false
	sparse := make([]string, 0, len(localityLaneOrder))
	for _, lane := range localityLaneOrder {
		share := shares[lane]
		laneRows := make([]repository.FeedPoolRow, 0, len(rows))
		for _, row := range rows {
			if classifyLocality(row, self) != lane {
				continue
			}
			if lane != LocalityWider {
				// Audience size may order Wider candidates, but it cannot buy
				// exposure in Near or Explore.
				row.Reposts = 0
			}
			laneRows = append(laneRows, row)
		}
		laneReq := req
		laneReq.Quotas = evidenceQuotas
		laneReq.exploreOrder = lane == LocalityExplore
		laneReq.ExploreSeed = req.ExploreSeed + "\x00" + self
		page := composeEvidenceFeedPage(laneRows, nil, self, laneReq, before, lim)
		pages[lane] = page
		laneNotes[lane] = append([]network.Note(nil), page.notes...)
		available += len(page.notes)
		moreInLanes = moreInLanes || page.hasMore
		target := localityTarget(share, lim)
		if target > 0 && len(page.notes) < target {
			sparse = append(sparse, lane)
		}
	}

	postSlots := lim
	var ask *repository.FeedAsk
	for i := range asks {
		if !servedAsks[asks[i].ID] {
			ask = &asks[i]
			break
		}
	}
	if ask != nil && postSlots > 0 {
		postSlots--
	}
	askAvailable := false
	for i := range asks {
		if !servedAsks[asks[i].ID] {
			askAvailable = true
			break
		}
	}
	if postSlots > available {
		postSlots = available
	}

	out := make([]network.Note, 0, postSlots)
	locality := make(map[string]string, postSlots)
	servedCount := map[string]int{}
	next := beforeServedCopy(before)
	for len(out) < postSlots {
		lane := nextLocalityLane(laneNotes, shares, servedCount, postSlots)
		if lane == "" {
			break
		}
		note := laneNotes[lane][0]
		laneNotes[lane] = laneNotes[lane][1:]
		out = append(out, note)
		locality[note.ID] = lane
		servedCount[lane]++
		next.Served[lane] = append(next.Served[lane], note.ID)
	}
	if ask != nil {
		next.Asks = append(next.Asks, ask.ID)
	}

	remaining := 0
	for _, notes := range laneNotes {
		remaining += len(notes)
	}
	hasMore := remaining > 0 || moreInLanes || askAvailable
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
	return composedFeedPage{
		notes: out, ask: ask, hasMore: hasMore, cursor: cursor,
		locality: locality, sparseLocality: sparse,
	}
}

func classifyLocality(row repository.FeedPoolRow, self string) string {
	author := row.Note.Author.Node.Pubkey
	if self != "" && author == self || row.Followed || row.InGraph {
		return LocalityNear
	}
	if row.Unknown && !row.Rated {
		return LocalityExplore
	}
	return LocalityWider
}

func localityShares(req FeedRankParams) map[string]float64 {
	if req.NearShare <= 0 && req.WiderShare <= 0 && req.ExploreShare <= 0 {
		return map[string]float64{
			LocalityNear: defaultNearShare, LocalityWider: defaultWiderShare,
			LocalityExplore: defaultExploreShare,
		}
	}
	near := math.Max(0, req.NearShare)
	wider := math.Max(0, req.WiderShare)
	explore := math.Max(0, req.ExploreShare)
	total := near + wider + explore
	return map[string]float64{
		LocalityNear: near / total, LocalityWider: wider / total,
		LocalityExplore: explore / total,
	}
}

func localityTarget(share float64, size int) int {
	if share <= 0 || size <= 0 {
		return 0
	}
	target := int(math.Round(share * float64(size)))
	if target == 0 {
		return 1
	}
	return target
}

func nextLocalityLane(pools map[string][]network.Note, quotas map[string]float64, served map[string]int, size int) string {
	best, bestDemand := "", 0.0
	for _, lane := range localityLaneOrder {
		if len(pools[lane]) == 0 {
			continue
		}
		demand := quotas[lane]*float64(size) - float64(served[lane])
		if demand > bestDemand {
			best, bestDemand = lane, demand
		}
	}
	if best == "" {
		richest := -1
		for _, lane := range localityLaneOrder {
			if len(pools[lane]) > richest {
				best, richest = lane, len(pools[lane])
			}
		}
	}
	return best
}

func stampLocality(posts []PostWithEngagement, locality map[string]string) {
	for i := range posts {
		posts[i].Locality = locality[posts[i].Note.ID]
	}
}

// sortExploreCandidates gives unknown authors a stable rotation rather than a
// popularity contest or a fresh random lottery on every refresh. Interest and
// quality still lead; the seed owns otherwise-tied candidates. The viewer's
// composedFeed supplies a per-viewer/per-period seed; note IDs make the order
// reproducible across processes and hyfsim runs.
func sortExploreCandidates(rows []poolCandidate, seed string) {
	keys := make(map[string][sha256.Size]byte, len(rows))
	for _, candidate := range rows {
		keys[candidate.row.Note.ID] = sha256.Sum256([]byte(seed + "\x00" + candidate.row.Note.ID))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		left, right := keys[rows[i].row.Note.ID], keys[rows[j].row.Note.ID]
		if cmp := bytes.Compare(left[:], right[:]); cmp != 0 {
			return cmp < 0
		}
		return rows[i].row.Note.ID < rows[j].row.Note.ID
	})
}
