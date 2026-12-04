// Package search is the unified search surface (user-search ticket
// 01, main-functions-readiness): one op composable over every
// module's own searchable domain. The user's design call was a
// provider registry rather than per-module search ops -- "we will
// need search for almost anything not just profiles" -- so this
// module owns no queries of its own: it resolves siblings through
// the sanctioned Context.Module lookup (the same seam relay.Host
// established) and the domain modules expose their search as typed
// methods.
//
// Day-one scopes: people (profile's nodes name/prefix search), articles
// and posts (SQLite FTS5 over title/body and post content), and tags (the
// post module's tag census with a prefix). Comments are deliberately not
// indexed: without their thread they are low-value search results.
package search

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Search{})
}

// Search is the module. All state is captured once, at Provision,
// from module.Context -- nothing here is constructed or resolved on
// its own.
type acceptedAliasSearchResolver interface {
	ResolveAliasGroup(context.Context, string) ([]string, error)
}

type Search struct {
	nodes    repository.NodeRepository
	notes    repository.NoteRepository
	wiki     repository.WikiRepository
	backfill *network.Backfill
	aliases  acceptedAliasSearchResolver
	// Trust-context handles (friend-suggest trust ticket): the people
	// scope enriches each hit with the same network evidence the
	// people-recommend read carries. Optional — a host without a
	// follow graph or vouch store serves un-enriched hits, and the
	// omitempty wire fields keep the old flat render.
	self    string
	follows *social.FollowGraph
	wot     repository.WoTRepository
	vouches repository.VouchListRepository
}

// followsSearchHost is the same optional relay-host widening the post
// module's followsHost uses: only a production-flavoured host carries
// the live follow graph.
type followsSearchHost interface {
	Follows() *social.FollowGraph
}

// backfillHost is the optional relay-host widening that exposes the
// explicit two-phase requester. Engines without it remain local-search-only.
type backfillHost interface {
	Backfill() *network.Backfill
}

var (
	_ module.Provisioner = (*Search)(nil)
	_ module.Validator   = (*Search)(nil)
	_ module.Handler     = (*Search)(nil)
)

func (*Search) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "search",
		New: func() module.Module { return &Search{} },
	}
}

func (s *Search) Provision(ctx module.Context) error {
	s.nodes, s.notes, s.wiki = nil, nil, nil
	s.backfill = nil
	s.aliases = nil
	s.follows = nil
	s.wot, s.vouches = nil, nil
	s.self = ""
	if ctx.Identity != nil {
		s.self = ctx.Identity.Pubkey()
	}
	if anyMod, err := ctx.Module("rating"); err == nil {
		if resolver, ok := anyMod.(acceptedAliasSearchResolver); ok {
			s.aliases = resolver
		}
	}
	if ctx.Store != nil {
		s.nodes = ctx.Store.Nodes()
		s.notes = ctx.Store.Notes()
		s.wiki = ctx.Store.Wiki()
		s.wot = ctx.Store.WoT()
		s.vouches = ctx.Store.Vouches()
	}
	if host, err := ctx.Module(relay.HostID); err == nil {
		if h, ok := host.(backfillHost); ok {
			s.backfill = h.Backfill()
		}
		if h, ok := host.(followsSearchHost); ok {
			s.follows = h.Follows()
		}
	}
	return nil
}

// Validate rejects a configuration that could never answer a query.
// The wiki half is optional by design (the same degrade wiki-less
// engines carry for revision-rooted flags): an engine without the
// wiki module answers people and tags searches and returns an empty
// articles section, never an error.
func (s *Search) Validate() error {
	if s.nodes == nil {
		return fmt.Errorf("search: no store configured")
	}
	if s.notes == nil {
		return fmt.Errorf("search: no store configured")
	}
	return nil
}

// QueryRequest is the one op. Scopes picks the sections; an empty
// (or nil) scopes list means all of them. Limit caps each section
// independently (default 40, capped at 100 so a search cannot make
// the wire unbounded).
type QueryRequest struct {
	Query  string   `json:"query"`
	Scopes []string `json:"scopes"`
	Limit  int      `json:"limit"`
	// AskNetwork explicitly publishes public content-search wants for the
	// requested post/article scopes after answering from local storage. It is
	// never implied by an empty or small local result set. Results from peers
	// arrive asynchronously through the ordinary Have/fetch path, so callers
	// re-query later; network completeness is not promised (ADR 0048).
	AskNetwork bool `json:"askNetwork"`
}

// PersonHit is one people-section row: everything a result row needs
// to render avatar + name + npub and a follow button.
type PersonHit struct {
	Pubkey    string `json:"pubkey"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
	// Mutuals, Vouches, Trust are the people scope's optional trust
	// context (friend-suggest trust ticket), the same evidence the
	// people-recommend read carries: how many of the viewer's follows
	// follow the hit, how many of the viewer's vouches vouch them,
	// and the viewer's overall-axis standing (nil = unevidenced).
	// omitempty: an engine without the follow graph or vouch store
	// serves un-enriched hits and the old flat render survives.
	Mutuals int      `json:"mutuals,omitempty"`
	Vouches int      `json:"vouches,omitempty"`
	Trust   *float64 `json:"trust,omitempty"`
}

// TagHit is one tags-section row: the tag and how many held notes
// carry it -- the same count the chip rail shows, a count of held
// notes and never a moderation statement.
type TagHit struct {
	Tag        string   `json:"tag"`
	Count      int      `json:"count"`
	Members    []string `json:"members,omitempty"`
	DisplayTag string   `json:"displayTag,omitempty"`
}

// ArticleHit is one articles-section row: the newest revision per
// matching article, the same dedup wiki's own search performs.
type ArticleHit struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	Title        string `json:"title"`
}

// PostHit is one posts-section row. It carries enough local content to render
// a result directly; opening the post still goes through its ordinary id.
type PostHit struct {
	ID           string   `json:"id"`
	AuthorPubkey string   `json:"authorPubkey"`
	Content      string   `json:"content"`
	Tags         []string `json:"tags"`
	// URLs are the post's link objects (the objects feature): the chip
	// that opens the object's feed slice rides the hit like tags do.
	URLs      []string `json:"urls,omitempty"`
	CreatedAt int64    `json:"createdAt"`
}

// searchVouchLookupCap is the same bounded per-read voucher-lookup cap
// the people-recommend enrichment uses: a reader's own vouch list is a
// handful of names, 32 covers every real list, and one query stays one
// bounded pass.
const searchVouchLookupCap = 32

// enrichPeople adds the trust context to the people hits, one pass, no
// cache: co-follow counts from the live follow graph, vouch-chain
// counts from the vouch store (the viewer's own list once, one bounded
// foreign lookup per voucher), and the overall-axis standing from the
// rehydrated WoT engine. Hits are mutated in place; every failure mode
// (no graph, no store, unreadable row) leaves the field at its zero and
// the hit renders flat — enrichment is context, never a gate.
func (s *Search) enrichPeople(ctx context.Context, hits []PersonHit) {
	if len(hits) == 0 {
		return
	}
	// Co-follow counts: for each hit, how many of the viewer's follows
	// also follow them. One reverse-index call per hit.
	if s.follows != nil && s.self != "" {
		following := s.follows.Following(s.self)
		for i := range hits {
			count := 0
			for _, follower := range following {
				if follower == hits[i].Pubkey {
					continue
				}
				if s.follows.IsFollowing(follower, hits[i].Pubkey) {
					count++
				}
			}
			hits[i].Mutuals = count
		}
	}
	// Vouch-chain counts: how many of the viewer's own vouches also
	// vouch the hit.
	if s.vouches != nil && s.self != "" {
		row, err := s.vouches.GetVouchList(ctx, s.self)
		if err == nil && row.Pubkeys != "" {
			var own []string
			if json.Unmarshal([]byte(row.Pubkeys), &own) == nil && len(own) > 0 {
				looked := 0
				for _, voucher := range own {
					if voucher == s.self || voucher == "" {
						continue
					}
					if looked >= searchVouchLookupCap {
						break
					}
					looked++
					vRow, err := s.vouches.GetVouchList(ctx, voucher)
					if err != nil || vRow.Pubkeys == "" {
						continue
					}
					var theirList []string
					if json.Unmarshal([]byte(vRow.Pubkeys), &theirList) != nil {
						continue
					}
					for _, target := range theirList {
						for i := range hits {
							if hits[i].Pubkey == target {
								hits[i].Vouches++
							}
						}
					}
				}
			}
		}
	}
	// The viewer's overall-axis standing, from the same rehydrated
	// engine the rating surfaces use. Unevidenced stays nil.
	if s.wot != nil {
		if engine, err := wot.Rehydrate(ctx, s.wot); err == nil {
			for i := range hits {
				if p, _, found := engine.GetOpinion("", hits[i].Pubkey); found && p > 0 {
					value := p
					hits[i].Trust = &value
				}
			}
		}
	}
}

// QueryResponse carries one section per requested scope. A section
// the engine cannot answer (wiki absent) is present but empty --
// search is a discovery convenience, never a lookup that can miss.
type QueryResponse struct {
	People   []PersonHit  `json:"people"`
	Tags     []TagHit     `json:"tags"`
	Articles []ArticleHit `json:"articles"`
	Posts    []PostHit    `json:"posts"`
}

func (s *Search) Operations() []module.Operation {
	return []module.Operation{
		module.Op("query", s.handleQuery),
	}
}

func (s *Search) handleQuery(ctx context.Context, req QueryRequest) (QueryResponse, error) {
	q := strings.TrimSpace(req.Query)
	if q == "" {
		return QueryResponse{People: []PersonHit{}, Tags: []TagHit{}, Articles: []ArticleHit{}, Posts: []PostHit{}}, nil
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}
	want := func(scope string) bool {
		if len(req.Scopes) == 0 {
			return true
		}
		for _, sc := range req.Scopes {
			if sc == scope {
				return true
			}
		}
		return false
	}

	out := QueryResponse{People: []PersonHit{}, Tags: []TagHit{}, Articles: []ArticleHit{}, Posts: []PostHit{}}

	if want("people") {
		nodes, err := s.nodes.Search(ctx, q, limit)
		if err != nil {
			return QueryResponse{}, err
		}
		for _, n := range nodes {
			out.People = append(out.People, PersonHit{
				Pubkey:    n.Pubkey,
				Name:      n.Name,
				AvatarURL: n.AvatarURL,
			})
		}
		s.enrichPeople(ctx, out.People)
	}

	if want("tags") {
		// Kind 1 = posts (the feed's own census kind); prefix match is
		// the census's own search shape (ui-rework ticket 10). Blocked
		// tags are excluded (wayfinder ticket 03): search must not
		// advertise a tag the user has banned — a hit would be a
		// blocked-tag row the gate would refuse to store content for.
		counts, err := s.notes.CountPostsPerTag(ctx, 1, q)
		if err != nil {
			return QueryResponse{}, err
		}
		var blocked map[string]struct{}
		blockedList, err := s.notes.ListBlockedTags(ctx)
		if err != nil {
			// Fail the read rather than silently re-advertise a banned
			// tag: the same store the census just counted against is
			// refusing the verdict list, and a hit on a blocked tag
			// would offer the user a row the ingest gate would refuse
			// to store content for.
			return QueryResponse{}, err
		}
		if len(blockedList) > 0 {
			blocked = make(map[string]struct{}, len(blockedList))
			for _, t := range blockedList {
				blocked[t] = struct{}{}
			}
		}
		out.Tags, err = s.mergedTagHits(ctx, counts, blocked)
		if err != nil {
			return QueryResponse{}, err
		}
	}

	if want("articles") && s.wiki != nil {
		revs, err := s.wiki.Search(ctx, q, int32(limit))
		if err != nil {
			return QueryResponse{}, err
		}
		// The repository ranks matches and returns one revision per article;
		// keep this reduction as a defensive boundary for other repositories.
		seen := map[string]bool{}
		for _, rev := range revs {
			key := rev.AuthorPubkey + "/" + rev.DTag
			if seen[key] {
				continue
			}
			seen[key] = true
			out.Articles = append(out.Articles, ArticleHit{
				AuthorPubkey: rev.AuthorPubkey,
				DTag:         rev.DTag,
				Title:        rev.Title,
			})
		}
	}

	if want("posts") {
		posts, err := s.notes.SearchPosts(ctx, q, limit)
		if err != nil {
			return QueryResponse{}, err
		}
		// The objects feature's search leg (grilling Q7): the same
		// fragment matched against the r-tagged links, unioned into the
		// same section — a post the full-text pass missed because its
		// words live in a URL is still a hit. Dedupe by id; the URL
		// pass never outranks FTS relevance ordering.
		byURL, err := s.notes.SearchPostsByURL(ctx, q, limit)
		if err != nil {
			return QueryResponse{}, err
		}
		seenPosts := make(map[string]struct{}, len(posts))
		for _, post := range posts {
			seenPosts[post.ID] = struct{}{}
			out.Posts = append(out.Posts, PostHit{
				ID:           post.ID,
				AuthorPubkey: post.Author.Node.Pubkey,
				Content:      post.Content,
				Tags:         post.Tags,
				URLs:         post.URLs,
				CreatedAt:    post.Timestamp.Unix(),
			})
		}
		for _, post := range byURL {
			if _, dup := seenPosts[post.ID]; dup {
				continue
			}
			seenPosts[post.ID] = struct{}{}
			out.Posts = append(out.Posts, PostHit{
				ID:           post.ID,
				AuthorPubkey: post.Author.Node.Pubkey,
				Content:      post.Content,
				Tags:         post.Tags,
				URLs:         post.URLs,
				CreatedAt:    post.Timestamp.Unix(),
			})
		}
	}

	if req.AskNetwork && s.backfill != nil {
		if want("posts") {
			s.backfill.RequestContentSearch(q, network.KindTextNote, limit)
		}
		if want("articles") && s.wiki != nil {
			s.backfill.RequestContentSearch(q, network.KindWikiRevision, limit)
		}
	}

	return out, nil
}
