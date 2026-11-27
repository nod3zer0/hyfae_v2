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
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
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
	if anyMod, err := ctx.Module("rating"); err == nil {
		if resolver, ok := anyMod.(acceptedAliasSearchResolver); ok {
			s.aliases = resolver
		}
	}
	if ctx.Store != nil {
		s.nodes = ctx.Store.Nodes()
		s.notes = ctx.Store.Notes()
		s.wiki = ctx.Store.Wiki()
	}
	if host, err := ctx.Module(relay.HostID); err == nil {
		if h, ok := host.(backfillHost); ok {
			s.backfill = h.Backfill()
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
