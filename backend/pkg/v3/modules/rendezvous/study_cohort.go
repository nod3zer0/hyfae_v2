package rendezvous

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// StudyCohortSnapshot is the identifiable first-cohort observation. Unlike
// StudySnapshotResponse's per-install pseudonyms, this shape deliberately
// carries public profile names, keys, authored text, and relay provenance.
// It is only for the owner's named first testing cohort.
const studyCohortRecentPostLimit = 100

type StudyCohortSnapshot struct {
	Self       StudyCohortIdentity `json:"self"`
	Follows    []GraphFollowEdge   `json:"follows"`
	Relays     []GraphRelay        `json:"relays"`
	OwnRelays  []GraphSelfRelay    `json:"ownRelays"`
	PostCounts map[string]int      `json:"postCounts"`
	Posts      []StudyCohortPost   `json:"posts"`
}

type StudyCohortIdentity struct {
	Pubkey    string `json:"pubkey"`
	Name      string `json:"name"`
	About     string `json:"about,omitempty"`
	Website   string `json:"website,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type StudyCohortPost struct {
	ID        string   `json:"id"`
	Author    string   `json:"author"`
	Kind      int      `json:"kind"`
	Tags      []string `json:"tags"`
	Text      string   `json:"text"`
	CreatedAt int64    `json:"createdAt"`
	SeenOn    []string `json:"seenOn"`
}

func (r *Rendezvous) handleStudyCohort(ctx context.Context) (StudyCohortSnapshot, error) {
	if r.follows == nil || r.notes == nil {
		return StudyCohortSnapshot{}, fmt.Errorf("rendezvous: cohort snapshot needs follows and notes")
	}
	self := StudyCohortIdentity{Pubkey: r.self}
	if r.nodeRepo != nil {
		if node, err := r.nodeRepo.Get(ctx, r.self); err == nil {
			self.Name = node.Name
			self.About = node.Description
			self.Website = node.Website
			self.AvatarURL = node.AvatarURL
		}
	}

	out := StudyCohortSnapshot{
		Self:       self,
		Follows:    []GraphFollowEdge{},
		Relays:     []GraphRelay{},
		OwnRelays:  []GraphSelfRelay{},
		PostCounts: map[string]int{},
		Posts:      []StudyCohortPost{},
	}

	// The live follow graph is the participant's own outward declarations;
	// the persisted graph is the public list itself, so both are retained.
	followed := r.follows.Following(r.self)
	sort.Strings(followed)
	for _, target := range followed {
		out.Follows = append(out.Follows, GraphFollowEdge{From: r.self, To: target})
	}
	if r.followRepo != nil {
		if persisted, err := r.followRepo.List(ctx, r.self); err == nil {
			seen := map[string]bool{}
			for _, edge := range out.Follows {
				seen[edge.To] = true
			}
			for _, target := range persisted {
				if !seen[target] {
					out.Follows = append(out.Follows, GraphFollowEdge{From: r.self, To: target})
				}
			}
		}
	}

	// Peers' advertised NIP-65 lists explain where content and profiles may
	// be found. Self rows are kept separately from those peer lists.
	if r.nodeRelays != nil {
		if rows, err := r.nodeRelays.ListAll(ctx); err == nil {
			byURL := map[string]*GraphRelay{}
			for _, row := range rows {
				url := row.Relay.RelayID
				if url == "" {
					continue
				}
				relay := byURL[url]
				if relay == nil {
					relay = &GraphRelay{URL: url, Kind: "inbox"}
					byURL[url] = relay
				}
				switch row.Relay.Role {
				case repository.RelayListRoleBoth:
					relay.Kind = "both"
				case repository.RelayListRoleOutbox:
					if relay.Kind == "inbox" {
						relay.Kind = "both"
					} else {
						relay.Kind = "outbox"
					}
				}
				if row.Pubkey != "" {
					relay.Users = append(relay.Users, row.Pubkey)
				}
			}
			urls := make([]string, 0, len(byURL))
			for url := range byURL {
				urls = append(urls, url)
			}
			sort.Strings(urls)
			for _, url := range urls {
				relay := *byURL[url]
				sort.Strings(relay.Users)
				out.Relays = append(out.Relays, relay)
			}
		}
	}
	if r.relayRepo != nil {
		if rows, err := r.relayRepo.ListAll(ctx); err == nil {
			for _, row := range rows {
				kind := "general"
				switch row.RelayType {
				case network.RelayInbox:
					kind = "inbox"
				case network.RelayOutbox:
					kind = "outbox"
				}
				out.OwnRelays = append(out.OwnRelays, GraphSelfRelay{
					URL: row.URL, Kind: kind, Disabled: row.UserDisabled,
				})
			}
		}
	}

	// Read the participant's own authored posts/comments, then resolve the
	// actual relay-origin rows recorded by the event pump. Content never
	// comes from a synthetic fixture or a global index.
	posts, err := r.notes.ListByAuthor(ctx, r.self)
	if err != nil {
		return StudyCohortSnapshot{}, fmt.Errorf("rendezvous: cohort posts: %w", err)
	}
	seen := map[string]bool{}
	for _, note := range posts {
		if note.ID == "" || seen[note.ID] {
			continue
		}
		seen[note.ID] = true
		if note.Kind != network.KindTextNote && note.Kind != network.KindComment {
			continue
		}
		out.PostCounts[fmt.Sprint(note.Kind)]++
		if len(out.Posts) >= studyCohortRecentPostLimit {
			continue
		}
		seenOn, err := r.notes.OriginsFor(ctx, note.ID)
		if err != nil {
			return StudyCohortSnapshot{}, fmt.Errorf("rendezvous: cohort post origins: %w", err)
		}
		out.Posts = append(out.Posts, StudyCohortPost{
			ID: note.ID, Author: note.Author.Node.Pubkey, Kind: note.Kind,
			Tags: append([]string{}, note.Tags...), Text: note.Content,
			CreatedAt: note.Timestamp.Unix(), SeenOn: seenOn,
		})
	}
	return out, nil
}

var _ = repository.ErrNotFound
