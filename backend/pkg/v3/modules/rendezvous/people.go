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

// PeopleInTagRequest names one tag's people read (people-discovery
// ticket 01).
type PeopleInTagRequest struct {
	Tag string `json:"tag"`
}

// ActivePerson is one peer observed in the tag, ranked. Serves reports
// whether any of the peer's evidence is the serve kind (a Have
// answering a tag-shaped want) — the scarcer cooperation signal the UI
// can name.
type ActivePerson struct {
	Pubkey    string  `json:"pubkey"`
	Name      string  `json:"name,omitempty"`
	AvatarURL string  `json:"avatarUrl,omitempty"`
	Score     float64 `json:"score"`
	Serves    bool    `json:"serves"`
	LastSeen  int64   `json:"lastSeen"`
	// Capabilities is peer's published kind-11004 protocol set
	// (network-pooling ticket 10), sorted — UI's hyfae-node marker
	// reads it. Empty = stock nostr client: never published, never
	// guessed.
	Capabilities []string `json:"capabilities,omitempty"`

	// Mutuals and SharedTags are recommendation reasons only: how many
	// of the reader's follows also follow this peer, and which of the
	// reader's own tags this peer is active in. They are empty on the
	// active-in-tag read.
	Mutuals    int      `json:"mutuals,omitempty"`
	SharedTags []string `json:"sharedTags,omitempty"`

	// Vouches, Trust, and VouchedByViewer are the recommendation read's
	// network trust context: how many of the reader's own vouches also
	// vouch the candidate, the reader's overall-axis standing for them
	// (nil = unevidenced — never a fabricated 0 rating), and whether
	// the reader themselves vouches them. Recommendation-only, like
	// Mutuals: the active-in-tag read leaves them unset.
	Vouches         int      `json:"vouches,omitempty"`
	Trust           *float64 `json:"trust,omitempty"`
	VouchedByViewer bool     `json:"vouchedByViewer,omitempty"`
}

// PeopleInTagResponse is the ranked people list. An empty People on a
// real tag is the honest cold-start state the UI renders as "no one
// known here yet" — never fabricated from thin evidence.
type PeopleInTagResponse struct {
	Tag    string         `json:"tag"`
	People []ActivePerson `json:"people"`
}

// peopleInTagLimit bounds the response the way every other list op
// does: a people section renders a handful of rows, and the rest of
// the ranking is not information the surface can use.
const peopleInTagLimit = 50

// handlePeopleInTag is the people-discovery read (ticket 01, every
// design settled in the grilling): peers observed participating in the
// tag, ranked by decayed activity times the WoT prior — a followed peer
// active in the tag tops the list, a trusted-but-two-hops peer with
// heavy activity outranks a distant stranger with one post, and no
// hard distance cutoff exists because a ranking can be tightened under
// load and a filter cannot be loosened.
//
// Score = (posts + PeopleServeWeight × serves) × 2^(-age/half-life)
// × (1 + positive trust mass). Self is excluded (the reader already
// knows themselves), distrust is not an exclusion — a peer with no
// positive mass ranks as an unknown, the same posture the feed's own
// trust machinery takes, and the reader's judgement finishes the job.
func (r *Rendezvous) handlePeopleInTag(ctx context.Context, req PeopleInTagRequest) (PeopleInTagResponse, error) {
	if req.Tag == "" {
		return PeopleInTagResponse{}, fmt.Errorf("rendezvous: people-in-tag needs a tag")
	}
	resp := PeopleInTagResponse{Tag: req.Tag, People: []ActivePerson{}}
	if r.tagActivity == nil {
		return resp, fmt.Errorf("rendezvous: no tag activity atlas configured")
	}

	type evidence struct {
		posts, serves int
		lastSeen      int64
	}
	byPeer := map[string]*evidence{}
	for _, kind := range []string{network.TagActivityKindPeer, network.TagActivityKindPeerServe} {
		rows, err := r.tagActivity.ListTagActivity(ctx, kind)
		if err != nil {
			return resp, fmt.Errorf("rendezvous: people-in-tag read: %w", err)
		}
		for _, row := range rows {
			if row.Tag != req.Tag || row.Subject == r.self {
				continue
			}
			e := byPeer[row.Subject]
			if e == nil {
				e = &evidence{}
				byPeer[row.Subject] = e
			}
			if kind == network.TagActivityKindPeer {
				e.posts += row.Observations
			} else {
				e.serves += row.Observations
			}
			if row.LastSeen > e.lastSeen {
				e.lastSeen = row.LastSeen
			}
		}
	}

	// The WoT prior: the viewer's own rehydrated engine, the same
	// shape the contribution read and the compromise tally use.
	var engine *wot.WoTEngine
	if r.wotStore != nil {
		rehydrated := r.peopleWotEngine(ctx)
		if rehydrated != nil {
			engine = rehydrated
		}
	}
	now := time.Now().Unix()

	for peer, e := range byPeer {
		age := now - e.lastSeen
		if age < 0 {
			age = 0
		}
		activity := float64(e.posts) + network.PeopleServeWeight*float64(e.serves)
		activity *= math.Pow(2, -float64(age)/(network.PeopleActivityHalfLife.Seconds()))
		prior := 1.0
		if engine != nil {
			if p, _, found := engine.GetOpinion("", peer); found && p > 0 {
				prior += p
			}
		}
		// Network-pooling ticket 10: the peer's published capabilities
		// ride the row — the UI's hyfae-node marker reads them. A peer
		// with no document stays empty, the stock-client posture.
		var caps []string
		if r.view != nil {
			if published := r.view.PeerCapabilities(peer); len(published) > 0 {
				caps = network.SortedProtocolNames(published)
			}
		}
		resp.People = append(resp.People, ActivePerson{
			Pubkey: peer, Score: activity * prior, Serves: e.serves > 0, LastSeen: e.lastSeen,
			Capabilities: caps,
		})
	}

	sort.Slice(resp.People, func(i, j int) bool {
		if resp.People[i].Score != resp.People[j].Score {
			return resp.People[i].Score > resp.People[j].Score
		}
		return resp.People[i].Pubkey < resp.People[j].Pubkey // stable tie-break
	})
	if len(resp.People) > peopleInTagLimit {
		resp.People = resp.People[:peopleInTagLimit]
	}

	// Names are best-effort enrichment: a peer without a kind-0 row
	// still ranks; the UI renders the npub fallback it already has.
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

// ActiveAuthorKeys is the narrow local-group audience read. It returns only
// public author keys; local group identity and criteria never enter the wire.
func (r *Rendezvous) ActiveAuthorKeys(ctx context.Context, tag string) ([]string, error) {
	response, err := r.handlePeopleInTag(ctx, PeopleInTagRequest{Tag: tag})
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(response.People))
	for i, person := range response.People {
		keys[i] = person.Pubkey
	}
	return keys, nil
}
