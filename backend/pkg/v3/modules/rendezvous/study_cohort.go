package rendezvous

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/nbd-wtf/go-nostr"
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
	ID           string   `json:"id"`
	Author       string   `json:"author"`
	Kind         int      `json:"kind"`
	Tags         []string `json:"tags"`
	Text         string   `json:"text"`
	Title        string   `json:"title,omitempty"`
	Location     string   `json:"location,omitempty"`
	Start        int64    `json:"start,omitempty"`
	End          int64    `json:"end,omitempty"`
	TargetID     string   `json:"targetId,omitempty"`
	TargetKind   int      `json:"targetKind,omitempty"`
	TargetAuthor string   `json:"targetAuthor,omitempty"`
	CreatedAt    int64    `json:"createdAt"`
	SeenOn       []string `json:"seenOn"`
}

// studyCohortNoteContent keeps calendar semantics that the generic note row
// stores only in the signed wire tags. Reposts reuse the target's readable
// content while replacing the outer ID, author, kind, and timestamp.
func studyCohortNoteContent(note network.Note) StudyCohortPost {
	item := StudyCohortPost{
		ID: note.ID, Author: note.Author.Node.Pubkey, Kind: note.Kind,
		Tags: append([]string{}, note.Tags...), Text: note.Content,
		CreatedAt: note.Timestamp.Unix(),
	}
	if note.Kind != 31923 || len(note.Raw) == 0 {
		return item
	}
	var evt nostr.Event
	if json.Unmarshal(note.Raw, &evt) != nil {
		return item
	}
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "title":
			item.Title = tag[1]
		case "location":
			item.Location = tag[1]
		case "start":
			item.Start, _ = strconv.ParseInt(tag[1], 10, 64)
		case "end":
			item.End, _ = strconv.ParseInt(tag[1], 10, 64)
		}
	}
	return item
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

	// Read authored notes and the separate repost ledger. Only the final
	// bounded page resolves relay origins, rather than doing one origins query
	// for every historical note before discarding all but the newest 100.
	posts, err := r.notes.ListByAuthor(ctx, r.self)
	if err != nil {
		return StudyCohortSnapshot{}, fmt.Errorf("rendezvous: cohort posts: %w", err)
	}
	items := make([]StudyCohortPost, 0, min(len(posts), studyCohortRecentPostLimit)+studyCohortRecentPostLimit)
	seen := map[string]bool{}
	for _, note := range posts {
		if note.ID == "" || seen[note.ID] {
			continue
		}
		switch note.Kind {
		case network.KindTextNote, network.KindComment, 31923:
		default:
			continue
		}
		seen[note.ID] = true
		out.PostCounts[fmt.Sprint(note.Kind)]++
		if len(items) < studyCohortRecentPostLimit {
			items = append(items, studyCohortNoteContent(note))
		}
	}
	if r.reposts != nil {
		boosts, err := r.reposts.ListByReposter(ctx, r.self, studyCohortRecentPostLimit)
		if err != nil {
			return StudyCohortSnapshot{}, fmt.Errorf("rendezvous: cohort reposts: %w", err)
		}
		for _, boost := range boosts {
			if boost.RepostEventID == "" || seen[boost.RepostEventID] {
				continue
			}
			target, err := r.notes.Get(ctx, boost.PostID)
			if err != nil {
				continue
			}
			wrapperKind := 6
			switch target.Kind {
			case network.KindTextNote:
			case 31923:
				wrapperKind = 16
			default:
				continue
			}
			seen[boost.RepostEventID] = true
			out.PostCounts[fmt.Sprint(wrapperKind)]++
			item := studyCohortNoteContent(target)
			item.ID = boost.RepostEventID
			item.Author = r.self
			item.Kind = wrapperKind
			item.CreatedAt = boost.CreatedAt
			item.TargetID = target.ID
			item.TargetKind = target.Kind
			item.TargetAuthor = target.Author.Node.Pubkey
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt == items[j].CreatedAt {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt > items[j].CreatedAt
	})
	if len(items) > studyCohortRecentPostLimit {
		items = items[:studyCohortRecentPostLimit]
	}
	for i := range items {
		seenOn, err := r.notes.OriginsFor(ctx, items[i].ID)
		if err != nil {
			return StudyCohortSnapshot{}, fmt.Errorf("rendezvous: cohort content origins: %w", err)
		}
		items[i].SeenOn = seenOn
	}
	out.Posts = items
	return out, nil
}

var _ = repository.ErrNotFound
