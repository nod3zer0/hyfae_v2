package post

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// ShelfRequest asks for one author's posts — their public activity page
// (shelf-mentions). Tag optionally scopes the shelf; an accepted alias
// group expands local matching and outbound history wants while signed
// posts and literal author/tag filters otherwise keep their original form.
type ShelfRequest struct {
	Author string `json:"author"`
	Tag    string `json:"tag"`
}

// ShelfResponse lists the author's posts — the same per-post rows the
// feed returns (engagement attached via attachEngagement), so a shelf
// renders with the same compass/repost counts as the feed does.
type ShelfResponse struct {
	Posts []PostWithEngagement `json:"posts"`
}

// RelatedRequest asks for posts sharing a tag (or a tag in the same
// alias group) with the post being composed or viewed — the related-
// posts rail's read. PostID excludes that post itself (set it to the
// post being viewed, leave empty while composing); the requesting
// author's own posts are always excluded.
type RelatedRequest struct {
	Tags   []string `json:"tags"`
	PostID string   `json:"postId"`
}

// RelatedPost is one rail entry: the post with engagement attached, plus
// the trust score the rail was ordered by (the maximum per-tag trust
// across any shared/aliased tag — an author authoritative under one
// shared tag is not diluted by being unranked in another).
type RelatedPost struct {
	Post  PostWithEngagement `json:"post"`
	Score float64            `json:"score"`
}

// RelatedResponse lists the rail's posts, highest trust first.
type RelatedResponse struct {
	Posts []RelatedPost `json:"posts"`
}

// MentionsRequest asks for every post that mentions one post (the
// backlinks panel).
type MentionsRequest struct {
	PostID string `json:"postId"`
}

// MentionsResponse lists the posts mentioning PostID, most recently
// mentioned first, with engagement attached so each entry renders as a
// standard feed card.
type MentionsResponse struct {
	Posts []PostWithEngagement `json:"posts"`
}

// handleMentions is the backlinks lookup: every locally held post that
// mentions the given post (ticket 01's ListMentionsOf), with the usual
// engagement attachment. Edges whose mentioning post this node never
// ingested stay out — the panel renders held notes only.
func (p *Post) handleMentions(ctx context.Context, req MentionsRequest) (MentionsResponse, error) {
	if req.PostID == "" {
		return MentionsResponse{}, fmt.Errorf("post: postId is required")
	}
	notes, err := p.notes.ListMentionsOf(ctx, req.PostID)
	if err != nil {
		return MentionsResponse{}, err
	}
	engaged, err := p.attachEngagement(ctx, notes)
	if err != nil {
		return MentionsResponse{}, err
	}
	return MentionsResponse{Posts: engaged}, nil
}

// aliasQuerier is the narrow seam the related rail resolves from the
// rating module at Provision (the wiki module's TrustApplier pattern):
// post never imports rating's package; it asserts the registered module
// to this locally-declared interface instead. Always returns a non-nil
// slice (an error is reported, not disguised as "no aliases").
type aliasQuerier interface {
	ResolveAliasGroup(ctx context.Context, tag string) ([]string, error)
}

// handleShelf lists a specific author's kind:1 posts, optionally tag-
// filtered. The tagged path is the new ListByAuthorAndTag (ticket 01);
// the untagged path is ListByAuthor + module-level kind filter, exactly
// like handleFeed's author branch. No alias expansion: the shelf's tag
// filter is a literal match by design (spec: synonyms are related's
// concern, not the shelf's).
func (p *Post) handleShelf(ctx context.Context, req ShelfRequest) (ShelfResponse, error) {
	if req.Author == "" {
		return ShelfResponse{}, fmt.Errorf("post: author is required")
	}
	tag := normalizeTag(req.Tag)

	var notes []network.Note
	if tag != "" {
		group, err := p.acceptedAliases(ctx, tag)
		if err != nil {
			return ShelfResponse{}, err
		}
		seen := map[string]bool{}
		notes = []network.Note{}
		for _, member := range group {
			found, err := p.notes.ListByAuthorAndTag(ctx, req.Author, member, Kind)
			if err != nil {
				return ShelfResponse{}, err
			}
			for _, note := range found {
				if !seen[note.ID] {
					seen[note.ID] = true
					notes = append(notes, note)
				}
			}
		}
		sort.Slice(notes, func(i, j int) bool {
			if notes[i].Timestamp.Equal(notes[j].Timestamp) {
				return notes[i].ID > notes[j].ID
			}
			return notes[i].Timestamp.After(notes[j].Timestamp)
		})
	} else {
		written, err := p.notes.ListByAuthor(ctx, req.Author)
		if err != nil {
			return ShelfResponse{}, err
		}
		notes = make([]network.Note, 0, len(written))
		for _, note := range written {
			if note.Kind == Kind {
				notes = append(notes, note)
			}
		}
	}

	var blurred, collapsed map[string]bool
	if tag != "" {
		// A tagged shelf is one of the specified tag feeds. The untagged
		// author shelf deliberately bypasses all media-hash automation.
		// The shelf drops no hidden summary, so the verdict leg's count
		// is intentionally discarded here — the feed surfaces carry it.
		var verdictHidden []string
		notes, blurred, collapsed, verdictHidden = p.detachOffTopic(ctx, notes, tag)
		_ = verdictHidden
	}
	engaged, err := p.attachEngagement(ctx, notes)
	if err != nil {
		return ShelfResponse{}, err
	}
	markBlurred(engaged, blurred)
	markCollapsed(engaged, collapsed)
	return ShelfResponse{Posts: engaged}, nil
}

// BoostsRequest names one reposter's boost list: the profile surface's
// "Boosts" section, the read back of the kind:6 acts handleRepost
// stores. Empty Reposter resolves to self — the own profile's default,
// resolved here so the frontend needs no whoami round trip first.
type BoostsRequest struct {
	Reposter string `json:"reposter"`
	// Limit is the page bound; 0 takes the default page size.
	Limit int `json:"limit"`
	// Before is the older-page cursor: the last row of the previous
	// page, (createdAt, postId). Nil on the first page.
	Before *BoostCursor `json:"before,omitempty"`
}

// BoostCursor is the (createdAt, postId) tuple the repost rows order
// by — the same tie-break shape the feed cursor uses, keyed on the
// repost act instead of the note.
type BoostCursor struct {
	CreatedAt int64  `json:"createdAt"`
	PostID    string `json:"postId"`
}

// BoostsResponse lists the reposter's boosts, newest first, as the same
// per-post rows the shelf returns (engagement attached), so a boost row
// renders with the compass/repost readouts a feed card carries. Rows
// whose note this node no longer holds are dropped, not errored: the
// ring's trim and retention both delete notes out from under a stored
// boost act, and a dead reference must not take the section down.
type BoostsResponse struct {
	Posts   []PostWithEngagement `json:"posts"`
	HasMore bool                 `json:"hasMore"`
	// NextCursor is the last returned row's cursor tuple; nil when the
	// page is the tail (HasMore false).
	NextCursor *BoostCursor `json:"nextCursor,omitempty"`
}

// handleBoosts lists one reposter's boosts joined back to held notes:
// the repost row is the act's record, the note join is what renders.
// The over-fetch (+1) is the hasMore probe, the feed's own pagination
// shape — one extra row read instead of a count per page.
func (p *Post) handleBoosts(ctx context.Context, req BoostsRequest) (BoostsResponse, error) {
	reposter := req.Reposter
	if reposter == "" {
		reposter = p.self
	}
	if reposter == "" {
		return BoostsResponse{}, fmt.Errorf("post: reposter is required")
	}
	const defaultBoostsPage = 20
	limit := req.Limit
	if limit <= 0 {
		limit = defaultBoostsPage
	}
	var (
		rows []repository.Repost
		err  error
	)
	if req.Before != nil {
		rows, err = p.reposts.ListByReposterBefore(ctx, reposter, limit+1, req.Before.CreatedAt, req.Before.PostID)
	} else {
		rows, err = p.reposts.ListByReposter(ctx, reposter, limit+1)
	}
	if err != nil {
		return BoostsResponse{}, fmt.Errorf("post: list boosts: %w", err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	notes := make([]network.Note, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.PostID] {
			continue
		}
		seen[row.PostID] = true
		note, err := p.notes.Get(ctx, row.PostID)
		if err != nil {
			continue // dead reference: the act outlived the note
		}
		if note.Kind != Kind {
			continue
		}
		notes = append(notes, note)
	}
	engaged, err := p.attachEngagement(ctx, notes)
	if err != nil {
		return BoostsResponse{}, err
	}
	out := BoostsResponse{Posts: engaged, HasMore: hasMore}
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		out.NextCursor = &BoostCursor{CreatedAt: last.CreatedAt, PostID: last.PostID}
	}
	return out, nil
}

// handleRelated ranks the rail: posts by people the viewer follows that
// share a tag (or a trusted-aliased tag) with the request, scored by the
// maximum per-tag trust across any matched tag of the request — not an
// average, so an author authoritative under one shared tag is not buried
// for being unranked in another (spec's max-not-average rule, user
// story 8). Non-followed authors and the requesting author are excluded
// outright, as is PostID itself.
func (p *Post) handleRelated(ctx context.Context, req RelatedRequest) (RelatedResponse, error) {
	input := normalizeTags(req.Tags)
	if len(input) == 0 {
		return RelatedResponse{Posts: []RelatedPost{}}, nil
	}
	// Optional by design, conn/view's own shape: no follow graph or no
	// trust store means no social scoping/ranking is possible, so the rail
	// is empty rather than an unfiltered firehose or an error.
	if p.follows == nil || p.wotStore == nil {
		return RelatedResponse{Posts: []RelatedPost{}}, nil
	}

	following := p.follows.Following(p.self)
	if len(following) == 0 {
		return RelatedResponse{Posts: []RelatedPost{}}, nil
	}
	followed := make(map[string]struct{}, len(following))
	for _, f := range following {
		followed[f] = struct{}{}
	}

	engine := p.sharedWot(ctx)

	// Expand every input tag with its trusted alias group. searchTag is
	// the literal tag to query note_tags against; scoreTag is that
	// match's own input tag — trust is scored in the request's own
	// vocabulary, so a post reached via the aliased "#dune-herbert" is
	// scored under the "#dune" the request actually named.
	type match struct {
		searchTag string
		scoreTag  string
	}
	matches := make([]match, 0, len(input)+4)
	seenMatch := map[string]bool{}
	for _, tag := range input {
		group, err := p.acceptedAliases(ctx, tag)
		if err != nil {
			return RelatedResponse{}, err
		}
		if len(group) == 0 {
			group = []string{tag}
		}
		for _, member := range group {
			key := member + "\x00" + tag
			if !seenMatch[key] {
				seenMatch[key] = true
				matches = append(matches, match{searchTag: member, scoreTag: tag})
			}
		}
	}

	best := make(map[string]*RelatedPost)
	for _, m := range matches {
		notes, err := p.notes.ListByTag(ctx, m.searchTag, Kind)
		if err != nil {
			return RelatedResponse{}, err
		}
		for _, n := range notes {
			if n.ID == req.PostID || n.Author.Node.Pubkey == p.self {
				continue
			}
			if _, ok := followed[n.Author.Node.Pubkey]; !ok {
				continue
			}
			score, _ := engine.GetScore(m.scoreTag, n.Author.Node.Pubkey)
			if cur, seen := best[n.ID]; seen {
				if score > cur.Score {
					cur.Score = score
				}
				continue
			}
			engaged, err := p.attachEngagement(ctx, []network.Note{n})
			if err != nil {
				return RelatedResponse{}, err
			}
			best[n.ID] = &RelatedPost{Post: engaged[0], Score: score}
		}
	}

	out := make([]RelatedPost, 0, len(best))
	for _, rp := range best {
		out = append(out, *rp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Post.Note.ID < out[j].Post.Note.ID
	})
	return RelatedResponse{Posts: out}, nil
}

// trustedAliases returns the tags trusted-declared as aliases of tag.
// The v1 rule (recorded in the ticket): a declaration counts only when
// this node's own author-level trust in its declarer — GetScore("",
// declarer), person-trust off any tag axis — is > 0; a stranger's or
// distrusted declarer's claim must not expand matching (spec user
// story 11). An engine without the rating module resolves no aliases.
func (p *Post) acceptedAliases(ctx context.Context, tag string) ([]string, error) {
	if p.aliases == nil {
		return []string{tag}, nil
	}
	cache, _ := ctx.Value(acceptedAliasContextKey{}).(map[string]acceptedAliasResult)
	if cache != nil {
		if cached, ok := cache[tag]; ok {
			return cached.group, cached.err
		}
	}
	group, err := p.aliases.ResolveAliasGroup(ctx, tag)
	if cache != nil {
		cache[tag] = acceptedAliasResult{group: group, err: err}
	}
	return group, err
}

// ensure the package's module import is anchored — Provision (post.go)
// uses it for the dynamic sibling lookup this file's seam relies on.
var _ = module.Context{}.Module
