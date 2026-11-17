package rendezvous

import (
	"context"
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
		if engine != nil {
			if p, _, found := engine.GetOpinion("", pubkey); found && p > 0 {
				prior += p
			}
		}
		var caps []string
		if r.view != nil {
			if published := r.view.PeerCapabilities(pubkey); len(published) > 0 {
				caps = network.SortedProtocolNames(published)
			}
		}
		resp.People = append(resp.People, ActivePerson{
			Pubkey:       pubkey,
			Score:        score * prior,
			LastSeen:     e.lastSeen,
			Capabilities: caps,
			Mutuals:      e.mutuals,
			SharedTags:   e.sharedTags,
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
