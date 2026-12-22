// Package comment implements the one primitive for discussing or arguing
// about anything — a post, a wiki article, or another comment (ticket 11).
// It replaces every ad hoc reply mechanism with a single, reusable
// "discuss any event" wire format: NIP-22 (kind 1111), exactly the
// primitive ADR 0019 calls for, reusing the pre-v3 pkg/comment's own wire
// shape (E/K/P for the root, e/k/p for the immediate parent) rather than
// inventing a new one.
//
// A comment's NIP-22 event carries freeform content, with no embedded stance
// field. For social post/comment roots, creation first records an explicit
// compass rating of the immediate parent through the same rating module used
// elsewhere; Wiki revision/MR roots do not impose that requirement. The comment
// then remains ratable itself, exactly like a post, by reusing the rating module
// with no
// changes to it at all: a comment inherits its root's tags, so
// rating.rate(postID=<comment's own ID>) already works, since the rating
// module only ever needs a network.Note's Author and Tags — it has no
// idea, and no need to know, whether the note it's rating is a post or a
// comment (ADR 0008: "a comment is now a first-class tag-credit target
// like any other content," extending the existing mechanism, not a second
// parallel one).
package comment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// backfillHost is the optional widening of relay.Host that exposes the
// on-demand two-phase want-list path (relays-as-trackers ticket 21) —
// kept narrow and private, the same opt-in pattern post.go's followsHost
// uses, so every existing fake host in this module's own tests keeps
// satisfying relay.Host without growing a Backfill() method it has
// nothing to return.
type backfillHost interface {
	Backfill() *network.Backfill
}

func init() {
	module.Register(&Comment{})
}

// Kind is NIP-22's standardized generic comment kind — not a custom
// application kind like rating/dispute use, since a comment is
// meant to be readable by any standard Nostr client (ADR 0011: reuse a
// NIP by default).
const Kind = 1111

// Comment is the module. All state is captured once, at Provision, from
// module.Context — nothing here is constructed or resolved on its own.
type Comment struct {
	identity identity.Signer
	publish  messaging.Publisher
	// operation supplies the host's sibling resolution; each request replaces
	// only its embedded parent context before invoking rating.rate.
	operation module.Context
	notes     repository.NoteRepository
	// ratings backs each commenter's actual agreement at the parent
	// they replied to, read fresh when a thread is listed. Nil is only
	// a store-less test/degraded shape, where no vote is presented.
	ratings repository.RatingRepository
	// nodes backs the kind-0 profile enrichment of handleList: a
	// comment's wire shape carries its author as a bare pubkey, and the
	// thread UI has nowhere to ask "who is this" — the same name/avatar
	// fill the post module's feed path does, applied to the comment
	// list. Nil in an engine that provisions comment without a store;
	// the list then carries bare pubkeys, the frontend's npub fallback.
	nodes     repository.NodeRepository
	retention repository.RetentionRepository
	self      string
	// backfill is the on-demand two-phase want-list path (relays-as-
	// trackers ticket 21), resolved from the relayhost pseudo-module the
	// same way post.go resolves conn/view. Nil in an engine without that
	// host (the module-test setups) — AskNetwork then has nothing to
	// call and handleList degrades to its pre-ticket-21 local-only read.
	backfill *network.Backfill
	// commentModeration is the moderation seam for the thread read (the
	// FeedEffects precedent), resolved at Provision like post's effects:
	// nil in an engine without the widening — the flags sort then
	// renders the raw thread.
	commentModeration commentModeration
	// emission and wotStore back the ingest gate (the sweep's security
	// M2, ticket 03): a comment is a durable row plus a notification on
	// a held post, and nothing bounded how many a sender may add. Nil
	// in a store-less test/degraded shape — the gate then degrades to
	// allow, the same nil-gate posture every other gated module keeps.
	emission *network.EmissionLimiter
	wotStore repository.WoTRepository
	// wotCache is the shared trust engine (ticket 16) behind the
	// comment ranking reads: one rehydrate per (trust-write epoch, UTC day).
	wotCache *wot.CachedEngine
}

func (*Comment) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "comment",
		New: func() module.Module { return &Comment{} },
	}
}

var (
	_ module.Provisioner = (*Comment)(nil)
	_ module.Validator   = (*Comment)(nil)
	_ module.Handler     = (*Comment)(nil)
	_ module.Subscriber  = (*Comment)(nil)
)

func (c *Comment) Provision(ctx module.Context) error {
	c.publish = ctx.Publish
	c.operation = ctx
	c.notes = nil
	c.nodes = nil
	c.ratings = nil
	c.retention = nil
	if ctx.Store != nil {
		c.notes = ctx.Store.Notes()
		c.nodes = ctx.Store.Nodes()
		c.ratings = ctx.Store.Ratings()
		if store, ok := ctx.Store.(interface {
			Retention() repository.RetentionRepository
		}); ok {
			c.retention = store.Retention()
		}
		// The ingest gate's inputs (the sweep's security M2, ticket 03).
		c.wotStore = ctx.Store.WoT()
		c.wotCache = wot.NewCachedEngine()
	}
	c.identity = ctx.Identity
	c.self = ""
	if ctx.Identity != nil {
		c.self = ctx.Identity.Pubkey()
	}
	c.backfill = nil
	if host, err := ctx.Module(relay.HostID); err == nil {
		if bh, ok := host.(backfillHost); ok {
			c.backfill = bh.Backfill()
		}
	}
	// The thread curation's moderation seam (comment-thread-curation.md):
	// resolved the same optional way post resolves its effects — the
	// widening is moderation's own, the comment module stays narrow.
	c.commentModeration = nil
	if anyMod, err := ctx.Module("moderation"); err == nil {
		if m, ok := anyMod.(commentModeration); ok {
			c.commentModeration = m
		}
	}
	c.emission = network.NewEmissionLimiter(func() time.Time { return time.Now() })
	return nil
}

// Validate rejects a configuration that could never actually create or
// find a comment, before any module's background work begins.
func (c *Comment) Validate() error {
	if c.self == "" {
		return fmt.Errorf("comment: no identity configured")
	}
	if c.notes == nil {
		return fmt.Errorf("comment: no store configured")
	}
	if c.publish == nil {
		return fmt.Errorf("comment: no publisher configured")
	}
	return nil
}

// CreateRequest asks to comment on RootID (a post, a wiki article, or
// another comment — this module neither knows nor cares which). ParentID
// is the immediate reply target; leave it empty for a top-level comment
// on the root itself. Content is freeform: no stance, source, or citation
// field exists to fill in.
//
// The anchor fields carry the ui-rework text-anchored context-note model
// (ticket 07's answer, W3C Web Annotation style): when set, the comment is
// anchored to a span of its root revision's text — Quote is the selected
// text verbatim, Prefix/Suffix ~32-64 chars of surrounding context, and
// all three ride the wire event as lowercase quote/prefix/suffix tags so
// any client can re-anchor from text alone. Empty for an ordinary
// freeform comment; Quote alone (without prefix/suffix) is valid.
type CreateRequest struct {
	RootID   string                    `json:"rootId"`
	ParentID string                    `json:"parentId"`
	Content  string                    `json:"content"`
	Media    []network.MediaAttachment `json:"media,omitempty"`
	Quote    string                    `json:"quote"`
	Prefix   string                    `json:"prefix"`
	Suffix   string                    `json:"suffix"`
	// [Owner, 2026-11-15] a social root comment needs an explicit
	// quality-and-agreement rating of its immediate parent. Nil is
	// accepted only for the wiki-specific/MR discussion roots that
	// do not use this social-rating path.
	Agreement *float64 `json:"agreement,omitempty"`
	Quality   *float64 `json:"quality,omitempty"`
	// MentionPubkeys optionally names people this comment addresses with p tags.
	// They are distinct from the root and immediate-parent authors, which are
	// never removed or duplicated.
	MentionPubkeys []string `json:"mentionPubkeys,omitempty"`
}

// CreateResponse echoes the persisted comment.
type CreateResponse struct {
	Comment network.Note `json:"comment"`
	// Published is false when the comment was saved locally but the
	// network send failed — see the post module's own CreateResponse for
	// why this is a successful-but-unpublished result, not an error.
	Published bool `json:"published"`
}

// ActiveThreadsRequest asks for the viewer's watched posts with the most
// comments inside a recency window. Since is unix seconds; zero means the
// last seven days. The read never asks the network or claims completeness.
type ActiveThreadsRequest struct {
	Since int64 `json:"since,omitempty"`
	Limit int   `json:"limit,omitempty"`
}

type ActiveThread struct {
	Note         network.Note `json:"note"`
	CommentCount int          `json:"commentCount"`
}

type ActiveThreadsResponse struct {
	Threads []ActiveThread `json:"threads"`
}

// ListRequest asks for every comment in the thread rooted at RootID.
type ListRequest struct {
	RootID string `json:"rootId"`
	// Sort picks the thread's curation: "recency" (the default — the
	// existing oldest-first contract, unchanged), "trust" (the viewer's
	// trust in each commenter, highest first), "trustAsc" (lowest first),
	// "agreement" (the parent's mean agreement, highest first), or "flags"
	// (the same moderation filtering every mode applies: the applied tier
	// hides the comment for this viewer, the prompt tier renders with the
	// marker, the badge tier badged — the same tier vocabulary the post
	// feed applies; off-topic on a comment is a badge, there is no tag feed
	// for it to detach from). Ordering happens after moderation filtering;
	// ListByRoot keeps its ASC contract.
	Sort string `json:"sort,omitempty"`
	// AskNetwork fires an on-demand want-list ask (relays-as-trackers
	// ticket 21) for replies to RootID this node may be missing — the
	// explicit "ask network"/"load more" affordance, sent only when the
	// client's own view of the thread looks exhausted and the user taps
	// it. Never automatic: handleList itself applies no staleness
	// heuristic, since only the client knows what it is already
	// rendering.
	AskNetwork bool `json:"askNetwork"`
}

// ListResponse carries the whole thread, oldest first.
type ListResponse struct {
	Comments []network.Note `json:"comments"`
	// Agreements maps each comment id to its commenter's signed compass
	// agreement against the immediate parent, only where held locally.
	// Missing means no explicit vote, never "neutral". Values are -1..1;
	// the UI supplies without/positive/negative labels afterward.
	Agreements map[string]float64 `json:"agreements"`
	// AgreementMeans maps an immediate parent's ID (including the root post)
	// to the arithmetic mean of its direct replies' known explicit-agreement
	// values. There is no entry when no known votes contribute; zero then
	// remains an explicit neutral/cancelling mean, not a missing value.
	AgreementMeans map[string]float64 `json:"agreementMeans"`
	// Pending is the bounded local content wait, not peer completion or an
	// exhaustion claim. QueryID is shared with the actual root-reference want
	// and its readiness notification. AskIssued is false for a coalesced ask.
	Pending   bool   `json:"pending"`
	QueryID   string `json:"queryId,omitempty"`
	AskIssued bool   `json:"askIssued"`
	// Hidden counts the comments this response filtered out under the
	// flags sort's applied tier (the viewer's trust weights the
	// flaggers; the same affordance the post feed's N-hidden renders).
	// Zero unless the flags sort ran with the moderation seam present.
	Hidden int `json:"hidden,omitempty"`
}

func (c *Comment) Operations() []module.Operation {
	return []module.Operation{
		module.Op("create", c.handleCreate),
		module.Op("list", c.handleList),
		module.Op("activeThreads", c.handleActiveThreads),
	}
}

func (c *Comment) handleActiveThreads(ctx context.Context, req ActiveThreadsRequest) (ActiveThreadsResponse, error) {
	if c.retention == nil {
		return ActiveThreadsResponse{Threads: []ActiveThread{}}, nil
	}
	interests, err := c.retention.ListActiveInterests(ctx)
	if err != nil {
		return ActiveThreadsResponse{}, fmt.Errorf("comment: watched threads: %w", err)
	}
	watched := make(map[string]struct{}, len(interests))
	for _, interest := range interests {
		if interest.Kind == network.WatchScopeThread && interest.Subscribed && interest.Value != "" {
			watched[interest.Value] = struct{}{}
		}
	}
	if len(watched) == 0 {
		return ActiveThreadsResponse{Threads: []ActiveThread{}}, nil
	}
	since := req.Since
	if since == 0 {
		since = time.Now().Add(-7 * 24 * time.Hour).Unix()
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	visible, err := c.notes.ListByKind(ctx, 1)
	if err != nil {
		return ActiveThreadsResponse{}, fmt.Errorf("comment: active thread visibility: %w", err)
	}
	if len(visible) == 0 {
		return ActiveThreadsResponse{Threads: []ActiveThread{}}, nil
	}
	// Filter after ranking all held roots, not before: applying the UI limit
	// first can hide a watched quieter thread behind unwatched hotter ones.
	counts, err := c.notes.HotCommented(ctx, since, 1, len(visible))
	if err != nil {
		return ActiveThreadsResponse{}, fmt.Errorf("comment: active threads: %w", err)
	}
	byID := make(map[string]network.Note, len(visible))
	for _, note := range visible {
		byID[note.ID] = note
	}
	threads := make([]ActiveThread, 0, min(limit, len(counts)))
	for _, count := range counts {
		if _, ok := watched[count.PostID]; !ok {
			continue
		}
		if root, ok := byID[count.PostID]; ok {
			threads = append(threads, ActiveThread{Note: root, CommentCount: count.Count})
			if len(threads) == limit {
				break
			}
		}
	}
	return ActiveThreadsResponse{Threads: threads}, nil
}

// handleCreate signs and publishes a plain NIP-22 comment tagged with the
// root (E/K/P) and immediate parent (e/k/p) it replies to, then persists
// it locally carrying the root's own tags — the one thing that makes it
// ratable exactly like the root would be, through the existing rating
// module unchanged.
// resolveRoot finds the root a comment discusses: a note first (a post,
// another comment, anything the notes store holds), then — the wiki
// bridge — a wiki revision by event id, since revisions live in their own
// store, never in notes. The revision case synthesizes the minimal
// note-shape the create path needs: E/K/P tags come from the revision's
// own id/kind/author, and the note's Tags from the revision's own t tags
// (the same "a comment inherits its root's tags" rule the notes path
// applies, so a revision-rooted comment stays rating-creditable).
func (c *Comment) resolveRoot(ctx context.Context, rootID string) (network.Note, error) {
	root, err := c.notes.Get(ctx, rootID)
	if err == nil {
		return root, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return network.Note{}, fmt.Errorf("comment: look up root %q: %w", rootID, err)
	}
	// (The wiki-revision/merge-request root half is retired with the wiki
	// module: revision-rooted comments fail as "root not found", the same
	// answer an unknown id always gave.)
	return network.Note{}, fmt.Errorf("comment: look up root %q: %w", rootID, err)
}

func (c *Comment) handleCreate(ctx context.Context, req CreateRequest) (CreateResponse, error) {
	if req.RootID == "" {
		return CreateResponse{}, fmt.Errorf("comment: rootId is required")
	}
	root, err := c.resolveRoot(ctx, req.RootID)
	if err != nil {
		return CreateResponse{}, err
	}

	parentID := req.ParentID
	if parentID == "" {
		parentID = root.ID
	}
	parentKind, parentAuthor := root.Kind, root.Author.Node.Pubkey
	if parentID != root.ID {
		parent, err := c.notes.Get(ctx, parentID)
		if err != nil {
			return CreateResponse{}, fmt.Errorf("comment: look up parent %q: %w", parentID, err)
		}
		// A note can only be a valid parent within this thread if it is
		// itself a comment already rooted at req.RootID — otherwise a
		// caller could point RootID and ParentID at two unrelated threads,
		// producing a wire event whose e/k/p tags misattribute a reply to
		// content it never actually replied to.
		if parent.ReplyTo == nil || parent.ReplyTo.Root != root.ID {
			return CreateResponse{}, fmt.Errorf("comment: parent %q does not belong to the thread rooted at %q", parentID, root.ID)
		}
		parentKind, parentAuthor = parent.Kind, parent.Author.Node.Pubkey
	}

	evt := nostr.Event{
		PubKey:    c.self,
		Kind:      Kind,
		Content:   req.Content,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"E", root.ID},
			{"K", strconv.Itoa(root.Kind)},
			{"P", root.Author.Node.Pubkey},
			{"e", parentID},
			{"k", strconv.Itoa(parentKind)},
		},
	}
	for _, m := range req.Media {
		evt.Tags = append(evt.Tags, network.MediaToImetaTag(m))
	}
	// Person mentions are validated before any companion rating is persisted.
	// Keeping the parent-author p tag last preserves NIP-22 context for
	// existing readers, which already treat the final p tag as that context.
	evt.Tags, err = network.AppendPersonMentionTags(evt.Tags, req.MentionPubkeys, parentAuthor)
	if err != nil {
		return CreateResponse{}, fmt.Errorf("comment: person mentions: %w", err)
	}
	evt.Tags = append(evt.Tags, nostr.Tag{"p", parentAuthor})

	// Social post and comment discussions carry an explicit stance at their
	// immediate target. Wiki revision/MR discussions retain optional voting.
	if root.Kind == 1 || root.Kind == Kind {
		if req.Agreement == nil || req.Quality == nil {
			return CreateResponse{}, fmt.Errorf("comment: agreement and quality are required for social comments")
		}
		if err := c.rateWrite(ctx, parentID, *req.Agreement, *req.Quality); err != nil {
			return CreateResponse{}, fmt.Errorf("comment: save required compass rating: %w", err)
		}
	}
	// Anchor tags ride the wire event (ticket 07's model): any client can
	// re-anchor from the text alone, without this repo's backend.
	if req.Quote != "" {
		evt.Tags = append(evt.Tags, nostr.Tag{"quote", req.Quote})
		if req.Prefix != "" {
			evt.Tags = append(evt.Tags, nostr.Tag{"prefix", req.Prefix})
		}
		if req.Suffix != "" {
			evt.Tags = append(evt.Tags, nostr.Tag{"suffix", req.Suffix})
		}
	}
	if err := c.identity.Sign(&evt); err != nil {
		return CreateResponse{}, fmt.Errorf("comment: sign: %w", err)
	}

	note := noteFromCommentEvent(evt, root.Tags, &network.NoteRef{ID: parentID, Root: root.ID, Author: parentAuthor})
	if err := c.notes.Save(ctx, note); err != nil {
		return CreateResponse{}, fmt.Errorf("comment: save: %w", err)
	}
	if err := c.publish.Publish(ctx, evt); err != nil {
		return CreateResponse{Comment: note, Published: false}, nil
	}
	return CreateResponse{Comment: note, Published: true}, nil
}

func (c *Comment) handleList(ctx context.Context, req ListRequest) (ListResponse, error) {
	comments, err := c.notes.ListByRoot(ctx, req.RootID)
	if err != nil {
		return ListResponse{}, err
	}
	agreements := make(map[string]float64, len(comments))
	agreementMeans := make(map[string]float64)
	type parentTotal struct {
		value float64
		count int
	}
	totals := make(map[string]parentTotal)
	for _, reply := range comments {
		if reply.ReplyTo == nil || reply.ReplyTo.ID == "" {
			continue
		}
		agreement, ok := c.ratingFor(ctx, reply.ReplyTo.ID, reply.Author.Node.Pubkey)
		if !ok {
			continue
		}
		agreements[reply.ID] = agreement
		parent := reply.ReplyTo.ID
		total := totals[parent]
		total.value += agreement
		total.count++
		totals[parent] = total
	}
	for parentID, total := range totals {
		agreementMeans[parentID] = total.value / float64(total.count)
	}

	// Kind-0 enrichment, the post module's own per-author memo idiom: one
	// nodes.Get per distinct commenter, a missing row leaves the bare
	// pubkey (never a failed thread). The frontend's npub fallback stands
	// until the profile backfill ingests the author's kind-0.
	if c.nodes != nil {
		profiles := make(map[string]social.Node, len(comments))
		for i := range comments {
			pk := comments[i].Author.Node.Pubkey
			if pk == "" {
				continue
			}
			if _, seen := profiles[pk]; seen {
				continue
			}
			node, err := c.nodes.Get(ctx, pk)
			if err != nil {
				continue // ErrNotFound or worse: the bare pubkey stands
			}
			profiles[pk] = node
		}
		for i := range comments {
			node, ok := profiles[comments[i].Author.Node.Pubkey]
			if ok && (node.Name != "" || node.AvatarURL != "") {
				if comments[i].Author.Node.Name == "" {
					comments[i].Author.Node.Name = node.Name
				}
				if comments[i].Author.Node.AvatarURL == "" {
					comments[i].Author.Node.AvatarURL = node.AvatarURL
				}
			}
		}
	}

	// The thread curation (comment-thread-curation.md): moderation always
	// applies, matching the feed's own never-optional stance. The sort then
	// selects which input dominates. recency keeps the read's own order;
	// trust and agreement reorder in place; flags is recency plus the same
	// filtering (kept as the existing explicit name). One trust rehydrate
	// per thread read drives both trust directions and the flag weights —
	// the rehydrate lives behind the moderation seam's batched path.
	hidden := c.applyFlagTiers(ctx, comments)
	switch strings.ToLower(strings.TrimSpace(req.Sort)) {
	case "", "recency", "flags":
		// The existing contract, unchanged.
	case "trust":
		c.sortByTrust(ctx, comments, false)
	case "trustasc":
		c.sortByTrust(ctx, comments, true)
	case "agreement":
		c.sortByAgreement(comments, agreementMeans, agreements)
	}

	// The on-demand ask (ticket 21): fired only when the caller taps it
	// (AskNetwork), never on every ordinary list read. RootID's own root
	// note/revision is resolved through resolveRoot so a wiki-rooted
	// thread's RefEvents want carries the right Kind, the same lookup
	// handleCreate already trusts for the identical reason.
	var ask network.ShelfHistoryStatus
	if c.backfill != nil {
		if req.AskNetwork {
			if root, err := c.resolveRoot(ctx, req.RootID); err == nil {
				ask = c.backfill.RequestReplies(root)
			}
		} else {
			ask = c.backfill.RepliesStatus(req.RootID)
		}
		ask.Pending = c.backfill.IsRepliesPending(req.RootID)
	}
	return ListResponse{
		Comments: comments, Agreements: agreements, AgreementMeans: agreementMeans,
		Pending: ask.Pending, QueryID: ask.QueryID, AskIssued: ask.Issued,
		Hidden: hidden,
	}, nil
}

// sortByTrust orders the thread by the viewer's trust in each commenter.
// Highest first is the default; ascending reverses that direction for the
// UI's below-neutral trust dial. Unknown authors stay below known ones in
// both directions; ties keep the read's own order (the stable guarantee).
func (c *Comment) sortByTrust(ctx context.Context, comments []network.Note, ascending bool) {
	if c.wotStore == nil {
		return
	}
	engine, err := c.wotCacheOrInit().Get(ctx, c.wotStore)
	if err != nil {
		return
	}
	trust := make(map[string]float64, len(comments))
	for _, comment := range comments {
		pk := comment.Author.Node.Pubkey
		if pk == "" {
			continue
		}
		if _, seen := trust[pk]; seen {
			continue
		}
		// A thread has no single trust tag: the root may carry several, and
		// OverallOpinion is the WoT engine's explicit no-tag-context read.
		// GetOpinion("", pk) incorrectly made every rated commenter unknown.
		score, known := engine.OverallOpinion(pk)
		if !known {
			trust[pk] = -1 // unknown sorts under every known commenter
			continue
		}
		trust[pk] = score
	}
	sort.SliceStable(comments, func(i, j int) bool {
		left, right := comments[i].Author.Node.Pubkey, comments[j].Author.Node.Pubkey
		if ascending {
			if trust[left] == -1 || trust[right] == -1 {
				return trust[left] != -1 && trust[right] == -1
			}
			return trust[left] < trust[right]
		}
		return trust[left] > trust[right]
	})
}

// sortByAgreement orders the thread by each comment's parent mean,
// highest first; a comment whose parent has no mean falls back to its own
// agreement value, then to the tail in read order.
func (c *Comment) sortByAgreement(comments []network.Note, means, own map[string]float64) {
	value := func(i int) float64 {
		n := comments[i]
		if n.ReplyTo != nil && n.ReplyTo.ID != "" {
			if m, ok := means[n.ReplyTo.ID]; ok {
				return m
			}
		}
		if v, ok := own[n.ID]; ok {
			return v
		}
		return 0
	}
	sort.SliceStable(comments, func(i, j int) bool {
		return value(i) > value(j)
	})
}

// commentModeration is the seam the comment module reads the thread's
// moderation verdicts through — the FeedEffects precedent, retargeted at
// comment ids (the label machinery is target-agnostic). Nil in an engine
// whose moderation does not widen: the flags sort then renders the raw
// thread rather than failing provisioning.
type commentModeration interface {
	CommentEffects(ctx context.Context, commentIDs []string) (map[string]bool, map[string]bool, map[string]string)
}

// applyFlagTiers applies the moderation verdicts to the thread in place:
// applied hides (the comment is removed from the slice and counted in
// the response's Hidden), prompt badged, badge badged. The marker/badge
// rendering is the caller's (the response carries no per-comment tier
// today; the sim's renderer and the frontend read the same verdicts
// through the same seam when they need the tier). Returns the hidden
// count.
func (c *Comment) applyFlagTiers(ctx context.Context, comments []network.Note) int {
	if c.commentModeration == nil {
		return 0
	}
	ids := make([]string, len(comments))
	for i := range comments {
		ids[i] = comments[i].ID
	}
	hidden, blurred, markers := c.commentModeration.CommentEffects(ctx, ids)
	out := comments[:0]
	hiddenCount := 0
	for _, comment := range comments {
		switch {
		case hidden[comment.ID]:
			hiddenCount++
		case blurred[comment.ID]:
			// A blurred comment stays in the thread — the caller renders
			// the marker (the same blur-means-cw decision the post feed
			// makes); the row's position is unchanged beyond the sort.
			out = append(out, comment)
		default:
			_ = markers[comment.ID]
			out = append(out, comment)
		}
	}
	// The in-place filter keeps the caller's slice contract: ListResponse
	// carries the visible thread only, plus the hidden count.
	clear(comments[len(out):])
	return hiddenCount
}

// Subscriptions ingests kind:1111 comments this node's engine sees — its
// own (echoed back, redundantly with handleCreate's own save, which
// Save's upsert makes harmless) and everyone else's. A comment whose root
// this node doesn't have locally is dropped, not stored: without the
// root, its tags (needed for rating-credit) can't be resolved, and a
// comment nobody here has context for isn't usefully creditable anyway —
// the same "can't be usefully used, so don't bother storing" reasoning
// the post module applies to untagged posts.
//
// The once-deliberately-deferred trust/volume gate is now real
// (the sweep's security M2, ticket 03): gateIngest meters unknown-trust
// senders per EmissionWindow. post's kind:1 subscription and rating's
// ratings/disputes subscriptions carry the same deferral note; rating's
// own labels/votes are already gated, and this module no longer waits.
// gateIngest is the comment ingest gate (the sweep's security M2,
// ticket 03). The deferral comment this gate replaces argued that
// building one here would preempt the project's dedicated WoT work;
// that work has since landed in the moderation module's emission gates,
// and this is the same mechanism re-cut for this module. Unknown-trust
// senders are metered per EmissionWindow against the social-signal
// budget, per sender and node-wide (EmissionLimiter.AllowAggregate, the
// M4 ceiling). Nil inputs degrade to allow: a store-less test shape has
// no gate inputs, matching every other gated module's nil-gate posture.
func (c *Comment) gateIngest(ctx module.Context, sender string) bool {
	if c.emission == nil || c.wotStore == nil {
		return true
	}
	engine, err := c.wotCacheOrInit().Get(ctx, c.wotStore)
	if err != nil {
		// A failed trust read must not become a comment black hole:
		// degrade to allow rather than refusing threads on an infra
		// hiccup.
		return true
	}
	score, _, known := engine.GetOpinion("", sender)
	verdict := network.ClassifyTrust(score, known)
	if !c.emission.Allow(sender, Kind, verdict, network.EmissionBudgetSocialSignal) {
		return false
	}
	return c.emission.AllowAggregate(Kind, verdict, network.BudgetAggregateIngest)
}

func (c *Comment) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "comments",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{Kind}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				// The ingest gate (the sweep's security M2, ticket 03):
				// metered before the store write, silent drop on refusal.
				if !c.gateIngest(ctx, evt.PubKey) {
					return nil
				}
				return ingestComment(ctx, evt)
			},
		},
	}
}

func ingestComment(ctx module.Context, evt *nostr.Event) error {
	// Resolved via a full loop rather than Tags.Find, matching the pre-v3
	// pkg/comment's own ParseComment: NIP-22 permits more than one context
	// tag on an event from a third-party client, and Find would silently
	// take the first occurrence rather than the last.
	var rootID, parentID, parentAuthor string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "E":
			rootID = tag[1]
		case "e":
			parentID = tag[1]
		case "p":
			parentAuthor = tag[1]
		}
	}
	if rootID == "" || parentID == "" {
		return nil // malformed, nothing to record
	}
	root, err := ctx.Store.Notes().Get(ctx, rootID)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return err // a genuine storage failure is not "not held"
		}
		return nil // root not held; nothing to resolve tags for
	}

	note := noteFromCommentEvent(*evt, root.Tags, &network.NoteRef{ID: parentID, Root: rootID, Author: parentAuthor})
	if err := ctx.Store.Notes().Save(ctx, note); err != nil {
		// A blocked tag or a muted author is the user's standing
		// verdict, not an ingest failure (wayfinder ticket 03's rule,
		// block-and-report ticket 01 widened it to persons): the
		// comment copies its root's tags, so a gated root gates the
		// thread, and a muted author's comment gates it the same way.
		// The tag verdict's tombstone is already recorded; the
		// notification below is suppressed either way (no alert for
		// content the user has blocked).
		if repository.IsIngestSkip(err) {
			return nil
		}
		return err
	}

	// Notify the person whose contribution was actually answered. A
	// top-level comment keeps the original post.commented contract; a
	// nested reply notifies its parent author, not the root author again.
	recipient := root.Author.Node.Pubkey
	notificationType := "post.commented"
	if parentID != rootID {
		notificationType = "post.replyReceived"
		if parent, err := ctx.Store.Notes().Get(ctx, parentID); err == nil {
			recipient = parent.Author.Node.Pubkey
		} else {
			recipient = parentAuthor
		}
	}
	if recipient != "" && recipient != evt.PubKey {
		if err := ctx.Notify.Notify(ctx, module.Notification{
			Type: notificationType,
			For:  recipient,
			Payload: struct {
				CommentID string `json:"commentId"`
				RootID    string `json:"rootId"`
				ParentID  string `json:"parentId"`
				Author    string `json:"author"`
				Excerpt   string `json:"excerpt"`
			}{
				CommentID: evt.ID,
				RootID:    rootID,
				ParentID:  parentID,
				Author:    evt.PubKey,
				Excerpt:   excerpt(evt.Content, 140),
			},
		}); err != nil {
			return fmt.Errorf("comment: notify reply recipient: %w", err)
		}
	}
	return nil
}

// excerpt truncates content to at most limit runes on a rune boundary (a
// byte-index slice would split a multi-byte character mid-sequence),
// appending an ellipsis when anything was cut — a notification's payload
// carries a preview, not the whole comment.
func excerpt(content string, limit int) string {
	runes := []rune(content)
	if len(runes) <= limit {
		return content
	}
	return string(runes[:limit]) + "…"
}

// noteFromCommentEvent builds the local storage representation of a signed
// kind:1111 event, shared by handleCreate (this node's own comment) and
// ingestComment (everyone else's), so the two paths can never drift apart
// on how a field is derived. Raw is a plain re-marshal, not necessarily
// the exact bytes originally received over any wire: a nostr event's
// signature is computed over its structured fields, not any particular
// JSON byte layout, so this is still valid, verifiable wire bytes for
// serving this comment to a peer later (ticket 13).
func noteFromCommentEvent(evt nostr.Event, tags []string, replyTo *network.NoteRef) network.Note {
	raw, _ := json.Marshal(evt)
	return network.Note{
		ID:              evt.ID,
		Content:         evt.Content,
		Timestamp:       evt.CreatedAt.Time(),
		Author:          social.Contact{Node: social.NewNode(evt.PubKey, "")},
		Kind:            Kind,
		Tags:            tags,
		ReplyTo:         replyTo,
		Mentions:        network.PersonMentionsFromEvent(&evt),
		Media:           network.MediaFromEvent(&evt),
		ContentWarnings: network.ContentWarningsFromEvent(&evt),
		Raw:             raw,
		Anchor:          network.AnchorFromEvent(&evt),
	}
}

// cWotCache lazy-inits the shared trust engine for hand-built
// module graphs (the contract tests) that skip Provision: first use
// constructs it, so the (epoch, day) validation applies everywhere.
func (c *Comment) wotCacheOrInit() *wot.CachedEngine {
	if c.wotCache == nil {
		c.wotCache = wot.NewCachedEngine()
	}
	return c.wotCache
}
