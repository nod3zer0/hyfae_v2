package rendezvous

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// peopleRecommendLimit bounds the response. A recommendation card is a
// handful of rows; a long ranked tail is discovery plumbing, not a
// surface the reader can use.
const peopleRecommendLimit = 20

// PeopleRecommendResponse is the reader's suggested people: mutual
// connection and shared-tag evidence, already-followed people excluded.
type PeopleRecommendResponse struct {
	People []ActivePerson `json:"people"`
}

// recommendationEvidence is one candidate's two evidence families:
// how many of the reader's follows also follow them, and how much
// tag activity they have under tags the reader themselves posts in.
type recommendationEvidence struct {
	mutuals    int
	posts      int
	lastSeen   int64
	sharedTags []string
}

// peopleRecommendVouchLookupCap bounds the per-read voucher lookups in
// the vouch-chain enrichment. A reader's own vouch list is a handful of
// names they personally staked their standing on; 32 covers every real
// list many times over while keeping the read one bounded pass (the
// owner's "keep it simple" call: no cache layer, the op rehydrates the
// engine per read already).
const peopleRecommendVouchLookupCap = 32

// recommendTrustContext is the vouch-half of the recommendation
// enrichment: how many of the reader's own vouches also vouch each
// candidate, and whether the reader themselves vouches them. One pass:
// the reader's self list once, then one bounded foreign lookup per
// voucher. Store-less or self-less hosts report zero vouches — the
// same fail-open posture the moderation gate's vouch load takes.
func (r *Rendezvous) recommendTrustContext(ctx context.Context) (map[string]int, map[string]bool) {
	if r.vouches == nil || r.self == "" {
		return nil, nil
	}
	row, err := r.vouches.GetVouchList(ctx, r.self)
	if err != nil {
		return nil, nil
	}
	var own []string
	if row.Pubkeys != "" {
		if err := json.Unmarshal([]byte(row.Pubkeys), &own); err != nil {
			return nil, nil
		}
	}
	if len(own) == 0 {
		return nil, nil
	}
	counts := make(map[string]int)
	viewerSet := make(map[string]bool, len(own))
	for _, pk := range own {
		if pk == "" {
			continue
		}
		viewerSet[pk] = true
	}
	looked := 0
	for _, voucher := range own {
		if voucher == r.self || voucher == "" {
			continue
		}
		if looked >= peopleRecommendVouchLookupCap {
			break
		}
		looked++
		vRow, err := r.vouches.GetVouchList(ctx, voucher)
		if err != nil {
			continue
		}
		var theirList []string
		if vRow.Pubkeys == "" {
			continue
		}
		if err := json.Unmarshal([]byte(vRow.Pubkeys), &theirList); err != nil {
			continue
		}
		for _, target := range theirList {
			if target != "" && target != r.self {
				counts[target]++
			}
		}
	}
	return counts, viewerSet
}

// handlePeopleRecommend suggests people by the same local evidence the
// tag suggestions use: no global ranking, no network call, only what
// this node already observed. Mutual connections come from the follow
// graph (co-follows: people two of the reader's follows already chose);
// shared-tag evidence comes from the durable people-in-tag atlas
// restricted to the tags on the reader's own posts. Trust is a prior,
// not a gate — an unrated stranger can still surface, a distrusted one
// is not excluded here because moderation owns that verdict.
func (r *Rendezvous) handlePeopleRecommend(ctx context.Context, _ struct{}) (PeopleRecommendResponse, error) {
	resp := PeopleRecommendResponse{People: []ActivePerson{}}
	if r.follows == nil {
		return resp, nil
	}
	if r.tagActivity == nil {
		return resp, fmt.Errorf("rendezvous: no tag activity atlas configured")
	}

	followed := make(map[string]struct{})
	for _, pk := range r.follows.Following(r.self) {
		followed[pk] = struct{}{}
	}

	// The reader's own tag vocabulary. Held posts, not the whole
	// corpus: recommendations should mirror what this reader actually
	// writes about, not every tag that ever transited the store.
	ownTags := map[string]struct{}{}
	if r.notes != nil {
		own, err := r.notes.ListByAuthor(ctx, r.self)
		if err != nil {
			return resp, err
		}
		for _, note := range own {
			if note.Kind != network.KindTextNote {
				continue
			}
			for _, tag := range note.Tags {
				if tag != "" {
					ownTags[tag] = struct{}{}
				}
			}
		}
	}

	rows, err := r.tagActivity.ListTagActivity(ctx, network.TagActivityKindPeer)
	if err != nil {
		return resp, err
	}
	byPeer := map[string]*recommendationEvidence{}
	for _, row := range rows {
		if row.Subject == r.self || row.Tag == "" {
			continue
		}
		e := byPeer[row.Subject]
		if e == nil {
			e = &recommendationEvidence{}
			byPeer[row.Subject] = e
		}
		if _, own := ownTags[row.Tag]; own {
			e.posts += row.Observations
			e.sharedTags = append(e.sharedTags, row.Tag)
			if row.LastSeen > e.lastSeen {
				e.lastSeen = row.LastSeen
			}
		}
	}

	// Co-follow evidence is added after the atlas pass so a candidate
	// with no tag activity still exists.
	for _, friend := range r.follows.Following(r.self) {
		for _, candidate := range r.follows.Following(friend) {
			if candidate == r.self {
				continue
			}
			e := byPeer[candidate]
			if e == nil {
				e = &recommendationEvidence{}
				byPeer[candidate] = e
			}
			e.mutuals++
		}
	}

	// Trust prior: the same rehydrated engine the people-in-tag read
	// and contribution summaries use. Missing trust is neutral.
	var engine *wot.WoTEngine
	if r.wotStore != nil {
		if rehydrated, err := wot.Rehydrate(ctx, r.wotStore); err == nil {
			engine = rehydrated
		}
	}
	// The vouch-chain trust context rides the same read: no second
	// graph build, one bounded pass over the reader's vouch list.
	vouchCounts, viewerVouches := r.recommendTrustContext(ctx)
	now := time.Now().Unix()
	for pubkey, e := range byPeer {
		if _, already := followed[pubkey]; already || pubkey == r.self {
			continue
		}
		if e.mutuals == 0 && len(e.sharedTags) == 0 {
			continue
		}
		age := now - e.lastSeen
		if age < 0 {
			age = 0
		}
		tagEvidence := float64(e.posts)
		if e.lastSeen > 0 {
			tagEvidence *= math.Pow(2, -float64(age)/network.PeopleActivityHalfLife.Seconds())
		}
		score := float64(2*e.mutuals) + tagEvidence
		prior := 1.0
		var trust *float64
		if engine != nil {
			if p, _, found := engine.GetOpinion("", pubkey); found && p > 0 {
				prior += p
				// The same opinion the prior used, carried to the row:
				// the reader's overall-axis standing, never a
				// fabricated 0 when unevidenced.
				value := p
				trust = &value
			}
		}
		var caps []string
		if r.view != nil {
			if published := r.view.PeerCapabilities(pubkey); len(published) > 0 {
				caps = network.SortedProtocolNames(published)
			}
		}
		resp.People = append(resp.People, ActivePerson{
			Pubkey:          pubkey,
			Score:           score * prior,
			LastSeen:        e.lastSeen,
			Capabilities:    caps,
			Mutuals:         e.mutuals,
			SharedTags:      e.sharedTags,
			Vouches:         vouchCounts[pubkey],
			Trust:           trust,
			VouchedByViewer: viewerVouches[pubkey],
		})
	}

	sort.Slice(resp.People, func(i, j int) bool {
		if resp.People[i].Score != resp.People[j].Score {
			return resp.People[i].Score > resp.People[j].Score
		}
		return resp.People[i].Pubkey < resp.People[j].Pubkey
	})
	if len(resp.People) > peopleRecommendLimit {
		resp.People = resp.People[:peopleRecommendLimit]
	}
	if r.nodeRepo != nil {
		for i := range resp.People {
			if node, err := r.nodeRepo.Get(ctx, resp.People[i].Pubkey); err == nil {
				resp.People[i].Name = node.Name
				resp.People[i].AvatarURL = node.AvatarURL
			}
		}
	}
	return resp, nil
}
