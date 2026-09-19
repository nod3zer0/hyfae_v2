// Package wiki implements wiki articles ported onto the new substrate on a
// non-replaceable revision kind (ticket 12, ADR 0016): publishing a new
// revision never destroys the previous one, because each revision is its
// own immutable event rather than a slot a relay overwrites. "The current
// revision" of an article is therefore never a wire-format guarantee — it
// is whatever a caller decides from ListRevisions' results, by whichever
// rule it likes (latest CreatedAt here, but nothing stops a richer rule
// later).
//
// An article's identity is the pair (author pubkey, d-tag), not any single
// revision's own ID: an author publishes new revisions under the same
// d-tag to extend their own article, and forking creates a brand new
// article — under the forker's own pubkey, referencing the source
// revision it was forked from — rather than mutating the original.
package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&Wiki{})
}

// KindRevision and KindMergeRequest are custom, non-replaceable kinds
// (ADR 0016) — deliberately not NIP-54's kind 30818, which sits in
// Nostr's parameterized-replaceable range and so is guaranteed to have its
// previous revision deleted by a relay the instant a new one is published
// for the same (kind, pubkey, d-tag).
const (
	KindRevision     = 8818
	KindMergeRequest = 8819
)

// Wiki is the module. All state is captured once, at Provision, from
// module.Context — nothing here is constructed or resolved on its own.
type Wiki struct {
	identity identity.Signer
	publish  messaging.Publisher
	wiki     repository.WikiRepository
	self     string
}

func (*Wiki) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "wiki",
		New: func() module.Module { return &Wiki{} },
	}
}

var (
	_ module.Provisioner = (*Wiki)(nil)
	_ module.Validator   = (*Wiki)(nil)
	_ module.Handler     = (*Wiki)(nil)
	_ module.Subscriber  = (*Wiki)(nil)
)

func (w *Wiki) Provision(ctx module.Context) error {
	w.publish = ctx.Publish
	w.wiki = nil
	if ctx.Store != nil {
		w.wiki = ctx.Store.Wiki()
	}
	w.identity = ctx.Identity
	w.self = ""
	if ctx.Identity != nil {
		w.self = ctx.Identity.Pubkey()
	}
	return nil
}

// Validate rejects a configuration that could never actually publish or
// find a revision, before any module's background work begins.
func (w *Wiki) Validate() error {
	if w.self == "" {
		return fmt.Errorf("wiki: no identity configured")
	}
	if w.wiki == nil {
		return fmt.Errorf("wiki: no store configured")
	}
	if w.publish == nil {
		return fmt.Errorf("wiki: no publisher configured")
	}
	return nil
}

// PublishRequest asks to publish a new revision. DTag is the article's
// stable identifier across its author's own revisions; leave it empty to
// start a brand new article, deriving one from Title. To add a revision to
// an existing article of your own, pass that article's DTag explicitly —
// it is never re-derived from a later revision's (possibly different)
// Title, so an article's identity can't drift out from under it.
type PublishRequest struct {
	DTag    string   `json:"dTag"`
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
}

// PublishResponse echoes the persisted, tag-normalized revision.
type PublishResponse struct {
	Revision repository.WikiRevision `json:"revision"`
	// Published is false when the revision was saved locally but the
	// network send failed — see the post module's own CreateResponse for
	// why this is a successful-but-unpublished result, not an error.
	Published bool `json:"published"`
}

// ForkRequest asks to fork SourceRevisionID into a brand new article under
// the caller's own authorship. DTag, Title, and Content must all be given
// explicitly — none of them default to the source revision's own values.
// DTag is deliberately never derived from the source (e.g. reused
// verbatim): the caller choosing it consciously is what prevents an
// unrelated article the caller already owns at that same DTag from
// silently absorbing this fork's revisions into its own lineage, since
// (author, DTag) is an article's whole identity. Content and Title have
// no sensible default either — an empty string is deliberately
// unreachable as "inherit the source's," since that value is
// indistinguishable from "the caller wants it genuinely blank." Tags is
// the one field that does inherit from the source when left nil (as
// opposed to an explicit, distinguishable empty slice), since an omitted
// tag list has no comparable ambiguity.
type ForkRequest struct {
	SourceRevisionID string   `json:"sourceRevisionId"`
	DTag             string   `json:"dTag"`
	Title            string   `json:"title"`
	Content          string   `json:"content"`
	Tags             []string `json:"tags"`
}

// ForkResponse echoes the persisted, tag-normalized fork revision.
type ForkResponse struct {
	Revision  repository.WikiRevision `json:"revision"`
	Published bool                    `json:"published"`
}

// GetRequest asks for one specific, immutable revision by ID — proving an
// old revision stays readable regardless of how many newer ones exist for
// the same article.
type GetRequest struct {
	RevisionID string `json:"revisionId"`
}

type GetResponse struct {
	Revision repository.WikiRevision `json:"revision"`
}

// ListRevisionsRequest asks for every revision of the article identified
// by (AuthorPubkey, DTag).
type ListRevisionsRequest struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

// ListRevisionsResponse carries every revision of the article, oldest
// first. Deriving "the current one" from these is the caller's job
// (ADR 0016) — this module does not designate one.
type ListRevisionsResponse struct {
	Revisions []repository.WikiRevision `json:"revisions"`
}

// FeedRequest asks for the tag feed of wiki revisions carrying Tag.
type FeedRequest struct {
	Tag string `json:"tag"`
}

// FeedResponse carries every revision found for the requested tag, most
// recently published first. Like ListRevisionsResponse, this can surface
// more than one revision of the same article; reducing that to one
// "current" entry per article is left to the caller.
type FeedResponse struct {
	Revisions []repository.WikiRevision `json:"revisions"`
}

// ProposeMergeRequest proposes that the article identified by
// (TargetAuthorPubkey, TargetDTag) adopt ProposedRevisionID — one of the
// proposer's own revisions, built on top of BaseRevisionID — as a new
// revision of its own.
type ProposeMergeRequest struct {
	TargetAuthorPubkey string `json:"targetAuthorPubkey"`
	TargetDTag         string `json:"targetDTag"`
	BaseRevisionID     string `json:"baseRevisionId"`
	ProposedRevisionID string `json:"proposedRevisionId"`
	Message            string `json:"message"`
}

type ProposeMergeResponse struct {
	MergeRequest repository.WikiMergeRequest `json:"mergeRequest"`
	Published    bool                        `json:"published"`
}

// ListMergeRequestsRequest asks for every merge request targeting the
// article identified by (TargetAuthorPubkey, TargetDTag).
type ListMergeRequestsRequest struct {
	TargetAuthorPubkey string `json:"targetAuthorPubkey"`
	TargetDTag         string `json:"targetDTag"`
}

type ListMergeRequestsResponse struct {
	MergeRequests []repository.WikiMergeRequest `json:"mergeRequests"`
}

// SearchRequest asks for revisions whose title or body contains Query as a
// substring (case-insensitive), at most Limit. Query trimmed to "" returns
// nothing, never a match-everything scan.
type SearchRequest struct {
	Query string `json:"query"`
	Limit int32  `json:"limit"`
}

type SearchResponse struct {
	Revisions []repository.WikiRevision `json:"revisions"`
}

// TrendingRequest asks for articles ranked by the WoT-aware activity
// signal ticket 19 group A calls for: not by tag or author alone, but by
// the summed quality every rating this node has seen on any note by the
// article's author (the same raw-table rule ticket 18's compass feed
// applies). Limit is the page size; articles nobody has rated score 0
// rather than dropping out, so a quiet network still lists what it has.
type TrendingRequest struct {
	Limit int32 `json:"limit"`
}

type TrendingResponse struct {
	Articles []repository.WikiArticleSummary `json:"articles"`
}

// SaveRequest adds the article (AuthorPubkey, DTag) to the local node's
// personal library; UnsaveRequest removes it. Saving an already-saved
// article is a no-op (its original savedAt stays). These are node-local
// conveniences — the library is never published anywhere, and no new event
// kind exists for it.
type SaveRequest struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

type SaveResponse struct {
	Saved bool `json:"saved"`
}

type UnsaveRequest struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

type UnsaveResponse struct {
	Saved bool `json:"saved"`
}

// LibraryRequest asks for the local node's library; LibraryResponse carries
// both halves: articles the user has saved (whatever their author) and
// articles they have authored. Each entry renders the article's latest
// revision this node knows (nil Revision for a saved article the node has
// not fetched any revision of yet).
type LibraryRequest struct{}

type LibraryResponse struct {
	Saved    []repository.WikiLibraryEntry `json:"saved"`
	Authored []repository.WikiLibraryEntry `json:"authored"`
}

func (w *Wiki) Operations() []module.Operation {
	return []module.Operation{
		module.Op("publish", w.handlePublish),
		module.Op("fork", w.handleFork),
		module.Op("get", w.handleGet),
		module.Op("listRevisions", w.handleListRevisions),
		module.Op("feed", w.handleFeed),
		module.Op("proposeMerge", w.handleProposeMerge),
		module.Op("listMergeRequests", w.handleListMergeRequests),
		module.Op("search", w.handleSearch),
		module.Op("trending", w.handleTrending),
		module.Op("save", w.handleSave),
		module.Op("unsave", w.handleUnsave),
		module.Op("library", w.handleLibrary),
	}
}

func (w *Wiki) handlePublish(ctx context.Context, req PublishRequest) (PublishResponse, error) {
	dTag := req.DTag
	if dTag == "" {
		dTag = normalizeSlug(req.Title)
	}
	if dTag == "" {
		return PublishResponse{}, fmt.Errorf("wiki: dTag, or a title to derive one from, is required")
	}

	evt := nostr.Event{
		PubKey:    w.self,
		Kind:      KindRevision,
		Content:   req.Content,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"d", dTag}, {"title", req.Title}},
	}
	for _, tag := range normalizeTags(req.Tags) {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := w.identity.Sign(&evt); err != nil {
		return PublishResponse{}, fmt.Errorf("wiki: sign: %w", err)
	}

	rev := revisionFromEvent(evt)
	if err := w.wiki.SaveRevision(ctx, rev); err != nil {
		return PublishResponse{}, fmt.Errorf("wiki: save: %w", err)
	}
	if err := w.publish.Publish(ctx, evt); err != nil {
		return PublishResponse{Revision: rev, Published: false}, nil
	}
	return PublishResponse{Revision: rev, Published: true}, nil
}

func (w *Wiki) handleFork(ctx context.Context, req ForkRequest) (ForkResponse, error) {
	if req.SourceRevisionID == "" || req.DTag == "" || req.Title == "" || req.Content == "" {
		return ForkResponse{}, fmt.Errorf("wiki: sourceRevisionId, dTag, title, and content are all required")
	}
	source, err := w.wiki.GetRevision(ctx, req.SourceRevisionID)
	if err != nil {
		return ForkResponse{}, fmt.Errorf("wiki: look up source revision %q: %w", req.SourceRevisionID, err)
	}

	tags := req.Tags
	if tags == nil {
		tags = source.Tags
	}

	evt := nostr.Event{
		PubKey:    w.self,
		Kind:      KindRevision,
		Content:   req.Content,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"d", req.DTag}, {"title", req.Title}, {"e", source.ID, "", "fork"}},
	}
	for _, tag := range normalizeTags(tags) {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := w.identity.Sign(&evt); err != nil {
		return ForkResponse{}, fmt.Errorf("wiki: sign: %w", err)
	}

	rev := revisionFromEvent(evt)
	if err := w.wiki.SaveRevision(ctx, rev); err != nil {
		return ForkResponse{}, fmt.Errorf("wiki: save: %w", err)
	}
	if err := w.publish.Publish(ctx, evt); err != nil {
		return ForkResponse{Revision: rev, Published: false}, nil
	}
	return ForkResponse{Revision: rev, Published: true}, nil
}

func (w *Wiki) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	rev, err := w.wiki.GetRevision(ctx, req.RevisionID)
	if err != nil {
		return GetResponse{}, err
	}
	return GetResponse{Revision: rev}, nil
}

func (w *Wiki) handleListRevisions(ctx context.Context, req ListRevisionsRequest) (ListRevisionsResponse, error) {
	revs, err := w.wiki.ListRevisions(ctx, req.AuthorPubkey, req.DTag)
	if err != nil {
		return ListRevisionsResponse{}, err
	}
	return ListRevisionsResponse{Revisions: revs}, nil
}

func (w *Wiki) handleFeed(ctx context.Context, req FeedRequest) (FeedResponse, error) {
	revs, err := w.wiki.ListByTag(ctx, normalizeTag(req.Tag))
	if err != nil {
		return FeedResponse{}, err
	}
	return FeedResponse{Revisions: revs}, nil
}

// handleProposeMerge requires the proposal's lineage to actually hold
// together, not just that its two named revisions individually exist:
// BaseRevisionID must belong to the (TargetAuthorPubkey, TargetDTag)
// article being targeted, ProposedRevisionID must be the proposer's own,
// and the proposer's own article (the one ProposedRevisionID belongs to)
// must itself descend from BaseRevisionID via fork — see
// validateMergeLineage. Without this, a merge request could reference two
// completely unrelated revisions, or target an article that was never
// actually forked from.
func (w *Wiki) handleProposeMerge(ctx context.Context, req ProposeMergeRequest) (ProposeMergeResponse, error) {
	if req.TargetAuthorPubkey == "" || req.TargetDTag == "" || req.BaseRevisionID == "" || req.ProposedRevisionID == "" {
		return ProposeMergeResponse{}, fmt.Errorf("wiki: targetAuthorPubkey, targetDTag, baseRevisionId, and proposedRevisionId are all required")
	}
	if err := validateMergeLineage(ctx, w.wiki, req.TargetAuthorPubkey, req.TargetDTag, req.BaseRevisionID, req.ProposedRevisionID, w.self); err != nil {
		return ProposeMergeResponse{}, fmt.Errorf("wiki: invalid merge proposal: %w", err)
	}

	evt := nostr.Event{
		PubKey:    w.self,
		Kind:      KindMergeRequest,
		Content:   req.Message,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"p", req.TargetAuthorPubkey},
			{"d", req.TargetDTag},
			{"e", req.BaseRevisionID, "", "base"},
			{"e", req.ProposedRevisionID, "", "proposed"},
		},
	}
	if err := w.identity.Sign(&evt); err != nil {
		return ProposeMergeResponse{}, fmt.Errorf("wiki: sign: %w", err)
	}

	mr := mergeRequestFromEvent(evt)
	if err := w.wiki.SaveMergeRequest(ctx, mr); err != nil {
		return ProposeMergeResponse{}, fmt.Errorf("wiki: save: %w", err)
	}
	if err := w.publish.Publish(ctx, evt); err != nil {
		return ProposeMergeResponse{MergeRequest: mr, Published: false}, nil
	}
	return ProposeMergeResponse{MergeRequest: mr, Published: true}, nil
}

func (w *Wiki) handleListMergeRequests(ctx context.Context, req ListMergeRequestsRequest) (ListMergeRequestsResponse, error) {
	mrs, err := w.wiki.ListMergeRequests(ctx, req.TargetAuthorPubkey, req.TargetDTag)
	if err != nil {
		return ListMergeRequestsResponse{}, err
	}
	return ListMergeRequestsResponse{MergeRequests: mrs}, nil
}

func (w *Wiki) handleSearch(ctx context.Context, req SearchRequest) (SearchResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 40
	}
	revs, err := w.wiki.Search(ctx, req.Query, limit)
	if err != nil {
		return SearchResponse{}, err
	}
	return SearchResponse{Revisions: revs}, nil
}

func (w *Wiki) handleTrending(ctx context.Context, req TrendingRequest) (TrendingResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 40
	}
	articles, err := w.wiki.Trending(ctx, limit)
	if err != nil {
		return TrendingResponse{}, err
	}
	return TrendingResponse{Articles: articles}, nil
}

func (w *Wiki) handleSave(ctx context.Context, req SaveRequest) (SaveResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return SaveResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	if err := w.wiki.SaveLibraryEntry(ctx, req.AuthorPubkey, req.DTag, time.Now().Unix()); err != nil {
		return SaveResponse{}, err
	}
	return SaveResponse{Saved: true}, nil
}

func (w *Wiki) handleUnsave(ctx context.Context, req UnsaveRequest) (UnsaveResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return UnsaveResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	if err := w.wiki.DeleteLibraryEntry(ctx, req.AuthorPubkey, req.DTag); err != nil {
		return UnsaveResponse{}, err
	}
	return UnsaveResponse{Saved: false}, nil
}

func (w *Wiki) handleLibrary(ctx context.Context, _ LibraryRequest) (LibraryResponse, error) {
	saved, err := w.wiki.ListLibrarySaved(ctx)
	if err != nil {
		return LibraryResponse{}, err
	}
	authored, err := w.wiki.ListLibraryAuthored(ctx, w.self)
	if err != nil {
		return LibraryResponse{}, err
	}
	return LibraryResponse{Saved: saved, Authored: authored}, nil
}

// Subscriptions ingests every kind:8818 revision and kind:8819 merge
// request this node's engine sees — its own (echoed back, redundantly
// with the handlers' own save, which SaveRevision/SaveMergeRequest's
// insert-or-ignore makes harmless) and everyone else's.
//
// Known, deliberately deferred limitation, the same one carried by every
// other broad-kind ingestion in this substrate (post's kind:1
// subscription, comment's kind:1111 subscription): no trust/volume gate
// exists yet — see those modules' own doc comments for why building one
// here would preempt the project's dedicated WoT/anti-amplification work
// rather than extend it.
func (w *Wiki) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "wiki-revisions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRevision}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return ingestRevision(ctx, evt)
			},
		},
		{
			Name: "wiki-merge-requests",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindMergeRequest}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return ingestMergeRequest(ctx, evt)
			},
		},
	}
}

func ingestRevision(ctx module.Context, evt *nostr.Event) error {
	rev := revisionFromEvent(*evt)
	if rev.DTag == "" {
		return nil // no article identity, nothing usable to record
	}
	return ctx.Store.Wiki().SaveRevision(ctx, rev)
}

// ingestMergeRequest applies the exact same lineage validation
// handleProposeMerge does to a locally-issued request — without it, a
// remote peer could publish a merge request naming a ProposedRevisionID
// that actually belongs to a third party, and it would be stored and
// listed as if that peer's own contribution were genuine.
func ingestMergeRequest(ctx module.Context, evt *nostr.Event) error {
	mr := mergeRequestFromEvent(*evt)
	if mr.TargetAuthorPubkey == "" || mr.TargetDTag == "" || mr.BaseRevisionID == "" || mr.ProposedRevisionID == "" {
		return nil // malformed, nothing usable to record
	}
	switch err := validateMergeLineage(ctx, ctx.Store.Wiki(), mr.TargetAuthorPubkey, mr.TargetDTag, mr.BaseRevisionID, mr.ProposedRevisionID, mr.ProposerPubkey); {
	case err == nil:
		return ctx.Store.Wiki().SaveMergeRequest(ctx, mr)
	case errors.Is(err, repository.ErrNotFound),
		errors.Is(err, errMergeBaseNotInTargetArticle),
		errors.Is(err, errMergeProposedNotProposersOwn),
		errors.Is(err, errMergeProposedNotDescendedFromBase):
		return nil // not yet knowable locally, or genuinely invalid — either way, nothing to record
	default:
		return err // a real, unexpected storage error
	}
}

var (
	errMergeBaseNotInTargetArticle       = errors.New("base revision does not belong to the target article")
	errMergeProposedNotProposersOwn      = errors.New("proposed revision is not the proposer's own")
	errMergeProposedNotDescendedFromBase = errors.New("proposed revision's article does not descend from the base revision")
)

// validateMergeLineage checks that a proposed merge actually holds
// together: base must belong to the (targetAuthorPubkey, targetDTag)
// article, proposed must be proposerPubkey's own, and proposed's own
// article — the (proposerPubkey, proposed.DTag) lineage — must itself
// descend from base. That last check only needs to look at the oldest
// revision of proposed's lineage (ListRevisions returns oldest first)
// rather than walking a full ancestry chain: ForkOf is only ever set on a
// lineage's genesis revision (handleFork), never on a later same-article
// revision (handlePublish), so the genesis revision's ForkOf is always
// the article's one and only fork point, however many revisions came
// after it.
//
// Returns repository.ErrNotFound if base or proposed aren't known
// locally yet — a real "can't validate this" signal distinct from an
// actual lineage mismatch, letting callers (ingestMergeRequest) tell the
// two apart.
func validateMergeLineage(ctx context.Context, wiki repository.WikiRepository, targetAuthorPubkey, targetDTag, baseRevisionID, proposedRevisionID, proposerPubkey string) error {
	base, err := wiki.GetRevision(ctx, baseRevisionID)
	if err != nil {
		return err
	}
	if base.AuthorPubkey != targetAuthorPubkey || base.DTag != targetDTag {
		return fmt.Errorf("%w: %q belongs to (%s, %s), not the target article (%s, %s)",
			errMergeBaseNotInTargetArticle, baseRevisionID, base.AuthorPubkey, base.DTag, targetAuthorPubkey, targetDTag)
	}

	proposed, err := wiki.GetRevision(ctx, proposedRevisionID)
	if err != nil {
		return err
	}
	if proposed.AuthorPubkey != proposerPubkey {
		return fmt.Errorf("%w: %q", errMergeProposedNotProposersOwn, proposedRevisionID)
	}

	lineage, err := wiki.ListRevisions(ctx, proposed.AuthorPubkey, proposed.DTag)
	if err != nil {
		return err
	}
	if len(lineage) == 0 || lineage[0].ForkOf != baseRevisionID {
		return fmt.Errorf("%w: (%s, %s) does not descend from base revision %q",
			errMergeProposedNotDescendedFromBase, proposed.AuthorPubkey, proposed.DTag, baseRevisionID)
	}
	return nil
}

// revisionFromEvent builds the local storage representation of a signed
// kind:8818 event. Resolved via a full loop rather than nostr.Tags.Find,
// matching ticket 11's own comment.go: a third-party client's event could
// carry more than one occurrence of a tag, and Find would silently take
// the first rather than the last. The one place a nostr.Event becomes a
// repository.WikiRevision, shared by handlePublish/handleFork (this
// node's own revisions) and Subscriptions' Handle (everyone else's), so
// the two paths can never drift apart on how a field or tag is derived.
func revisionFromEvent(evt nostr.Event) repository.WikiRevision {
	var dTag, title, forkOf string
	var tags []string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "d":
			dTag = tag[1]
		case "title":
			title = tag[1]
		case "t":
			tags = append(tags, tag[1])
		case "e":
			if len(tag) >= 4 && tag[3] == "fork" {
				forkOf = tag[1]
			}
		}
	}
	// Marshaled here rather than by the caller, whether this event was just
	// signed by this node or received via ingestion: a nostr event's
	// signature is computed over its structured fields (id, pubkey,
	// created_at, kind, tags, content), not any particular JSON byte
	// layout, so a plain re-marshal of an already-signed/parsed event is
	// still valid, verifiable wire bytes for serving this revision to a
	// peer later (ticket 13) — it need not be the exact bytes originally
	// received over any wire.
	raw, _ := json.Marshal(evt)
	return repository.WikiRevision{
		ID:           evt.ID,
		DTag:         dTag,
		Title:        title,
		Content:      evt.Content,
		Tags:         normalizeTags(tags),
		AuthorPubkey: evt.PubKey,
		CreatedAt:    int64(evt.CreatedAt),
		ForkOf:       forkOf,
		RawEvent:     raw,
	}
}

// mergeRequestFromEvent builds the local storage representation of a
// signed kind:8819 event — shared by handleProposeMerge and Subscriptions'
// Handle, same reasoning as revisionFromEvent.
func mergeRequestFromEvent(evt nostr.Event) repository.WikiMergeRequest {
	var targetAuthor, targetDTag, baseID, proposedID string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "p":
			targetAuthor = tag[1]
		case "d":
			targetDTag = tag[1]
		case "e":
			if len(tag) >= 4 {
				switch tag[3] {
				case "base":
					baseID = tag[1]
				case "proposed":
					proposedID = tag[1]
				}
			}
		}
	}
	return repository.WikiMergeRequest{
		ID:                 evt.ID,
		TargetAuthorPubkey: targetAuthor,
		TargetDTag:         targetDTag,
		BaseRevisionID:     baseID,
		ProposedRevisionID: proposedID,
		Message:            evt.Content,
		ProposerPubkey:     evt.PubKey,
		CreatedAt:          int64(evt.CreatedAt),
	}
}

var (
	slugNonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	slugTrimDash = regexp.MustCompile(`^-+|-+$`)
)

// normalizeSlug derives a stable d-tag from a human title: lowercased,
// runs of non-alphanumeric characters (any script) collapsed to a single
// '-', leading/trailing dashes trimmed. Ported from the pre-v3 pkg/wiki's
// own NormalizeSlug.
func normalizeSlug(input string) string {
	lowered := strings.ToLower(strings.TrimSpace(input))
	collapsed := slugNonAlnum.ReplaceAllString(lowered, "-")
	return slugTrimDash.ReplaceAllString(collapsed, "")
}

// normalizeTag applies the "basic normalization" ADR 0010 sanctions —
// trim + lowercase — and nothing more, the same rule post.go's own
// normalizeTag applies (duplicated rather than shared: each module owns
// this tiny piece, avoiding a cross-module dependency for three lines).
func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// normalizeTags normalizes every tag, drops empties, and dedupes while
// preserving first-occurrence order.
func normalizeTags(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		t := normalizeTag(s)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}
