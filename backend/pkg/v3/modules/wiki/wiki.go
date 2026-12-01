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
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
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
	// KindEndorsement is a wiki endorsement (ticket 19 group B): a
	// signed, world-readable verdict on one revision — the wiki-domain
	// sibling of rating's kind:8801 post rating. Same custom-range
	// reasoning as KindRevision above.
	KindEndorsement = 8820
	// KindMergeResponse is the target author's accept/reject verdict on a
	// merge request (ticket 27) — a signed, world-readable response, the
	// merge-domain sibling of rating's kind:8801 and wiki's own kind:8820.
	// The pre-v3 engine used a NIP-25 kind:7 reaction for this, whose
	// e-tag/p-tag/+-content shape is indistinguishable from an ordinary
	// post like — the custom kind removes that ambiguity (see
	// ParseWikiMergeResponse's v2 doc comment for the confusion it caused).
	// The number moved from 8821 to 8824 (2026-10-22): 8821 had been
	// claimed by dm.Kind (ADR 0025) and this kind was added without a
	// row in ADR 0023's registry, so both modules silently shared a
	// kind. Nothing on the wire persists across the move that cannot be
	// re-derived: merge responses already ingested live in the table,
	// and a stored old-kind event simply never re-ingests.
	KindMergeResponse = 8824
	// KindResolution is a viewer's currently honored revision of one
	// article (ADR 0034): a signed, world-readable "this is the revision
	// my client resolves for this article" — the public graph of what
	// everyone trusts, published only when the honored revision changes
	// (never per render). e-tag the revision, p-tag the article's
	// author, d-tag the article. Same custom-range reasoning as
	// KindRevision above.
	KindResolution = 8822
)

// maxConsultedRelays caps how many discovered relays ticket 20's routing
// reports as consulted per tag — kept at the same budget as the post
// module's feed routing and the Rendezvous planner's per-tag selection,
// so the reported set and the dialed set can never disagree.
const maxConsultedRelays = 2

// resolveApplyP is the applied bar: the fused endorsement opinion's
// projected probability at which a revision is read as confidently
// endorsed and honored on the trusted-endorsement basis (ADR 0034,
// ticket 07). 0.6 — the same cut moderation's labelApplyP uses for
// "confidently carries the value"; the two bars stay independently
// named so either can move on its own evidence.
const resolveApplyP = 0.6

// endorsementEvidenceMass is the testimony one endorsement or debunk
// carries toward its revision before trust discounting — one full
// unit, the same size ticket 05 gives one flag (flagEvidenceMass).
// The trust discount (Def 14.6, continuous) does the work the retired
// trustEndorseFloor existential did crudely: a barely-trusted word is
// a barely-heard word, no cliff.
const endorsementEvidenceMass = 1.0

// wikiEditingAxis is the expertise axis endorse/debunk accrual persists
// onto (ticket 13, subjective-logic): a dedicated axis, not community's
// factCheckingAxis — this codebase's convention is each module re-cuts
// its own axis so ladders can drift independently (community.go's own
// rationale for not sharing moderation's flag constants, applied here).
const wikiEditingAxis = "wiki-editing"

// wikiEditingEvidenceMass is the testimony one endorse/debunk distributes
// across the current-line contributors' wiki-editing standing — a separate
// concern from endorsementEvidenceMass above even though it starts at the same value:
// that constant weighs resolveCurrent's per-viewer fusion tally (picking
// which revision to show), this one is Dirichlet accrual onto a
// persisted trust axis (community.go's checkVoteEvidenceMass shape,
// re-cut for wiki — the two operations don't have to share a rule, and
// keeping them separately named lets either move without the other).
const wikiEditingEvidenceMass = 1.0

// wikiEditingSkillMass is the practice testimony one cast endorse/debunk
// adds to the ENDORSER's own wiki-editing standing, positive-only —
// community's checkVoteSkillMass shape, re-cut: endorsing is practice,
// and practice earns; the penalty side of a verdict stays on the
// content contributors.
const wikiEditingSkillMass = 0.5

// Wiki is the module. All state is captured once, at Provision, from
// module.Context — nothing here is constructed or resolved on its own.
type Wiki struct {
	identity identity.Signer
	publish  messaging.Publisher
	wiki     repository.WikiRepository
	self     string
	// notes backs seedFromPost's post read (ticket 27) — the one place
	// this module touches the notes store. Kept as its own handle so the
	// op can degrade with an explicit "no note store configured" error
	// rather than a nil dereference in engines that provision wiki
	// without one.
	notes repository.NoteRepository
	// conn/view are the network handles behind ticket 20's thin
	// search/trending routing, resolved from the relayhost
	// pseudo-module. Nil in an engine without that host — the ops then
	// degrade to purely local reads, exactly the pre-ticket-20
	// behaviour, rather than failing provisioning.
	conn *network.ConnectionManager
	view *network.NetworkView
	// wotStore backs the DAG's per-author scores and, when the rating
	// module is absent, accept-version's persisted trust write. Resolved
	// per call rather than cached, so a direct-trust change or incoming
	// trust share takes effect immediately (the topic module's own
	// per-read rule).
	wotStore repository.WoTRepository
	// emission is flood-control ticket 01's ingestion/publish-side
	// budget: an unknown-trust sender's revisions/merge-requests/
	// endorsements/resolutions are capped per EmissionWindow, and a
	// resolution republished on every render is capped on this node's
	// own outgoing leg too (handleResolveCurrent).
	emission *network.EmissionLimiter
	// ratingAccept is the rating module's local-trust write path, when a
	// rating module is registered — resolved via ctx.Module, the
	// relayhost pattern (a local TrustApplier interface, not an import:
	// modules never depend on each other's packages). Nil otherwise, in
	// which case acceptVersion writes the store directly (the live WoT
	// engine then picks the change up on its next Rehydrate). Routing
	// the write through rating keeps exactly one live trust engine and
	// one broadcast pipeline rather than two that could drift.
	ratingAccept func(ctx context.Context, target string, score float64) error
	aliases      acceptedAliasGroupResolver
	// trust is rating's live tagged-evidence accrual seam (ticket 13,
	// subjective-logic), resolved as a sibling the same way community.go's
	// identically-shaped trustSharer is: endorse/debunk accrual moves the
	// wiki-editing axis through the engine that owns it when rating is
	// provisioned, so the movement reaches friends through the ordinary
	// trust share; nil otherwise, in which case the write falls back to
	// the store directly (adjustEditingTrust's own fallback).
	trust trustSharer
}

// ratingModuleID is the module ID of the optional rating sibling
// accept-version routes its trust write through.
const ratingModuleID = "rating"

// TrustApplier is the one method of the rating module wiki's
// accept-version needs: write a local, direct trust score for target,
// through rating's live WoT engine. The rating module satisfies it
// structurally; wiki never imports the rating package (the same local
// interface topic.Host uses for the relayhost pseudo-module).
type TrustApplier interface {
	ApplyLocalTrust(ctx context.Context, target string, score float64) error
}

// trustSharer is rating's live tagged-evidence write — community.go's
// identically-named, identically-shaped seam, copied rather than shared
// for the same reason every such seam in this codebase is: no feature
// module imports another's package. ApplyTaggedEvidence carries real
// (r, w) counts, unlike TrustApplier's untagged single score.
type trustSharer interface {
	ApplyTaggedEvidence(ctx context.Context, tag, target string, ev wot.Evidence) error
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
		w.notes = ctx.Store.Notes()
	}
	w.identity = ctx.Identity
	w.self = ""
	if ctx.Identity != nil {
		w.self = ctx.Identity.Pubkey()
	}
	w.emission = network.NewEmissionLimiter(nil)
	// Ticket 20's routing is optional-by-design (the post module's own
	// Provision comment explains the reasoning): resolve the relayhost
	// pseudo-module when registered, leave both handles nil otherwise.
	w.conn, w.view = nil, nil
	if host, err := ctx.Module(relay.HostID); err == nil {
		if h, ok := host.(relay.Host); ok {
			w.conn = h.Conn()
			w.view = h.View()
		}
	}
	// accept-version's trust write routes through the rating module's
	// live engine when one is registered (one write path, one broadcast
	// pipeline — see ratingAccept's own doc comment); otherwise it falls
	// back to a direct store write the engine picks up on rehydrate.
	// Both are optional: an engine with no store at all is caught by
	// Validate, and an engine with no rating module still works, just
	// without a live recalculation for the wiki-side trust bump.
	w.wotStore, w.ratingAccept, w.trust = nil, nil, nil
	w.aliases = nil
	if ctx.Store != nil {
		w.wotStore = ctx.Store.WoT()
	}
	if anyMod, err := ctx.Module(ratingModuleID); err == nil {
		if r, ok := anyMod.(TrustApplier); ok {
			w.ratingAccept = r.ApplyLocalTrust
		}
		if t, ok := anyMod.(trustSharer); ok {
			w.trust = t
		}
		if resolver, ok := anyMod.(acceptedAliasGroupResolver); ok {
			w.aliases = resolver
		}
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
	Limit        int32  `json:"limit"`
	Offset       int32  `json:"offset"`
}

// ListRevisionsResponse carries every revision of the article, oldest
// first. Deriving "the current one" from these is the caller's job
// (ADR 0016) — this module does not designate one.
type ListRevisionsResponse struct {
	Revisions []repository.WikiRevision `json:"revisions"`
	HasMore   bool                      `json:"hasMore"`
}

// FeedRequest asks for the tag feed of wiki revisions carrying Tag.
type FeedRequest struct {
	Tag string `json:"tag"`
	// Limit caps the returned revisions (newest first, after the sort).
	// Zero means WikiFeedDefaultLimit: the alias group's whole revision
	// history unbounded was one popular tag away from a very large
	// response, and the feed read only ever needs the newest slice —
	// the caller reduces to one entry per article anyway.
	Limit int `json:"limit,omitempty"`
}

// WikiFeedDefaultLimit is the feed read's default cap. Generous enough
// that the caller-side newest-per-article reduction loses nothing for
// any realistic tag, small enough that a hostile tag group cannot turn
// one feed read into a whole-table dump.
const WikiFeedDefaultLimit = 200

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

// ListMergeRequestsRequest asks for one page of merge requests targeting the
// article identified by (TargetAuthorPubkey, TargetDTag).
type ListMergeRequestsRequest struct {
	TargetAuthorPubkey string `json:"targetAuthorPubkey"`
	TargetDTag         string `json:"targetDTag"`
	Limit              int32  `json:"limit"`
	Offset             int32  `json:"offset"`
}

type ListMergeRequestsResponse struct {
	MergeRequests []repository.WikiMergeRequest `json:"mergeRequests"`
	HasMore       bool                          `json:"hasMore"`
}

// RespondMergeRequest accepts or rejects a merge request — as the merge
// request's target author (the engine's own identity; the wire request
// names the proposal, never a key). Responding does NOT itself adopt the
// proposed revision: per the merge model (and NIP-54's own spirit), the
// target author still publishes the proposed content as their own next
// revision deliberately if they accept — see the accept half of the
// request type below.
type RespondMergeRequest struct {
	MergeRequestID string `json:"mergeRequestId"`
	// Verdict is "accept" or "reject".
	Verdict string `json:"verdict"`
	// Adopt, on an accept verdict, also publishes the proposed revision's
	// content as the target author's own next revision of the article in
	// the same operation — the "apply" step, deliberately explicit (the
	// pre-v3 model's separate "Apply to my article" action). False (the
	// default) records the verdict alone: accepting praises the proposal
	// without publishing its content, exactly like rejecting changes
	// nothing.
	Adopt bool `json:"adopt"`
}

type RespondMergeResponse struct {
	Response repository.WikiMergeResponse `json:"response"`
	// AcceptedRevision is set only when Verdict is "accept" and Adopt was
	// true: the new revision published under the target author's own
	// pubkey, the actual content change the verdict alone never makes.
	// nil otherwise — and when adoption was requested but failed, see
	// AdoptionError.
	AcceptedRevision *repository.WikiRevision `json:"acceptedRevision,omitempty"`
	// Published reports the verdict event's own network fate — false when
	// the kind:8824 was saved locally but the network send failed.
	Published bool `json:"published"`
	// AdoptionPublished reports the adopted revision event's network fate;
	// meaningful only when AcceptedRevision is set.
	AdoptionPublished bool `json:"adoptionPublished"`
	// AdoptionError carries why a requested adoption (Adopt=true, accept)
	// did not happen — empty on success. The verdict itself always stands
	// regardless: it was saved before adoption runs, so a failed adoption
	// is reported, never returned as an error that would hide the verdict.
	AdoptionError string `json:"adoptionError"`
}

// MergeInboxRequest asks for the caller's merge-request inbox: proposals
// targeting any of the caller's own articles (incoming) plus proposals
// the caller sent to others (outgoing), one response rendering both
// directions of the same screen.
type MergeInboxRequest struct {
	Limit          int32 `json:"limit"`
	IncomingOffset int32 `json:"incomingOffset"`
	OutgoingOffset int32 `json:"outgoingOffset"`
}

// MergeInboxEntry is one inbox row: the merge request itself, the base
// and proposed revisions' contents (what a diff view renders), and the
// current verdict — "pending" when the target author has not responded,
// else their verdict.
type MergeInboxEntry struct {
	MergeRequest repository.WikiMergeRequest `json:"mergeRequest"`
	Base         *repository.WikiRevision    `json:"base,omitempty"`
	Proposed     *repository.WikiRevision    `json:"proposed,omitempty"`
	// Verdict is "pending", "accept", or "reject".
	Verdict string `json:"verdict"`
}

type MergeInboxResponse struct {
	Incoming        []MergeInboxEntry `json:"incoming"`
	Outgoing        []MergeInboxEntry `json:"outgoing"`
	IncomingHasMore bool              `json:"incomingHasMore"`
	OutgoingHasMore bool              `json:"outgoingHasMore"`
}

// SeedFromPostRequest asks for a draft article seeded from a post: the
// post's content and author, whatever the editor needs to pre-fill
// (ticket 27). Escalation per the glossary is manual authoring — the
// seed is a prefill, never a publish; the actual article lands through
// wiki.publish once the author has edited and chosen to send it.
type SeedFromPostRequest struct {
	PostID string `json:"postId"`
}

type SeedFromPostResponse struct {
	// PostID echoes the source post's id, so the editor's provenance
	// (which post this draft was seeded from) is rebuildable from the
	// response alone.
	PostID string `json:"postId"`
	// PostContent is the post's text as the draft's starting point.
	PostContent string `json:"postContent"`
	// PostAuthorPubkey is the post's author (the draftee is the caller:
	// whoever escalates the post does the authoring).
	PostAuthorPubkey string `json:"postAuthorPubkey"`
	// PostTimestamp is unix seconds.
	PostTimestamp int64    `json:"postTimestamp"`
	Tags          []string `json:"tags"`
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
	// ConsultedRelays lists the discovered relays ticket 20's routing
	// asked when local results were thin — the routing decision made
	// wire-observable, same contract as post's FeedResponse.
	ConsultedRelays []string `json:"consultedRelays"`
}

// ByDTagRequest asks for every locally-held article published under
// DTag, any author — one row per article, each its newest revision,
// newest article first. This is the wikilink resolution read: a
// [[wikilink]] names only the target's d-tag (no author), so the reader
// needs all articles under the tag to pick from, and a title/content
// substring search cannot answer a link slug ("mycology-101" almost
// never appears verbatim in the target's text). An empty DTag returns
// nothing, never a scan.
type ByDTagRequest struct {
	DTag string `json:"dTag"`
}

type ByDTagResponse struct {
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
	// ConsultedRelays — see SearchResponse.ConsultedRelays.
	ConsultedRelays []string `json:"consultedRelays"`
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

// MuteRequest sets the article's two node-local mute switches (ADR
// 0034). Both are independent: either, neither, or both may be set in
// one call, and a later call replaces the whole row — toggling one
// switch means re-sending the other's current value too (the wiki.mutes
// read exists so a caller knows what that value is).
type MuteRequest struct {
	AuthorPubkey    string `json:"authorPubkey"`
	DTag            string `json:"dTag"`
	MuteRevisions   bool   `json:"muteRevisions"`
	HideAttachments bool   `json:"hideAttachments"`
}

// MuteResponse echoes the persisted mute row.
type MuteResponse struct {
	Mute repository.WikiMute `json:"mute"`
}

// UnmuteRequest clears an article's mute entirely — both switches off.
type UnmuteRequest struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

// UnmuteResponse confirms the article is no longer muted.
type UnmuteResponse struct {
	Muted bool `json:"muted"`
}

// MutesRequest asks for every muted article with both switches.
type MutesRequest struct{}

type MutesResponse struct {
	Mutes []repository.WikiMute `json:"mutes"`
}

// EndorseRequest labels one revision endorse or debunk (ticket 19
// group B). Verdict is "endorse" or "debunk"; Reason is optional. StartLine
// and EndLine select an inclusive one-based passage; their zero defaults vote
// on the whole revision. A labeler's latest verdict and scope are the only ones
// that count — a newer vote replaces both, never double-counting.
type EndorseRequest struct {
	RevisionID string `json:"revisionId"`
	Verdict    string `json:"verdict"`
	Reason     string `json:"reason"`
	StartLine  int    `json:"startLine,omitempty"`
	EndLine    int    `json:"endLine,omitempty"`
}

type EndorseResponse struct {
	Endorsement repository.WikiEndorsement `json:"endorsement"`
	Published   bool                       `json:"published"`
}

// ViewerEndorsementRequest reads this node's latest delivered verdict on the
// immutable revision, including a passage scope when one was selected.
type ViewerEndorsementRequest struct {
	RevisionID string `json:"revisionId"`
}

type ViewerEndorsementResponse struct {
	Found       bool                          `json:"found"`
	Endorsement *repository.WikiEndorsement `json:"endorsement,omitempty"`
}

// BacklinksRequest asks which articles reference the article
// (AuthorPubkey, DTag) — forks of its revisions and [[wikilinks]] to
// its dTag.
type BacklinksRequest struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

type BacklinksResponse struct {
	Backlinks []repository.WikiBacklink `json:"backlinks"`
}

// DagRequest asks for the article's (AuthorPubkey, DTag) full revision
// DAG: every revision of the article itself plus every fork
// descendant, with per-revision endorsement counts and per-author WoT
// scores.
type DagRequest struct {
	AuthorPubkey     string `json:"authorPubkey"`
	DTag             string `json:"dTag"`
	Limit            int32  `json:"limit"`
	RevisionOffset   int32  `json:"revisionOffset"`
	ForkOffset       int32  `json:"forkOffset"`
	ResolutionOffset int32  `json:"resolutionOffset"`
}

// DagNode is one revision in the DAG page, carrying its curation
// signals: the current endorse/debunk tallies and this node's overall
// WoT score for the revision's author.
type DagNode struct {
	Revision repository.WikiRevision `json:"revision"`
	// WotScore is this node's overall (empty-tag) trust in the
	// revision's author, 0 when the author is unrated.
	WotScore     float64 `json:"wotScore"`
	EndorseCount int     `json:"endorseCount"`
	DebunkCount  int     `json:"debunkCount"`
}

// DagEdge is one parent→child link in the DAG. Kind is "fork" (child
// was forked from the revision From names) or "revision" (child is the
// same author's next consecutive edit of the same article — an
// implicit edge, inferred from ordering rather than signed).
type DagEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// DagResolution is one viewer's current honored revision, as carried
// by their latest kind:8822 event — the "graph of what others trust"
// half of a DAG page (ADR 0034).
type DagResolution struct {
	ResolverPubkey string `json:"resolverPubkey"`
	RevisionID     string `json:"revisionId"`
	ResolvedAt     int64  `json:"resolvedAt"`
}

type DagResponse struct {
	Nodes []DagNode `json:"nodes"`
	Edges []DagEdge `json:"edges"`
	// Each DAG source has its own offset: a page never silently cuts off
	// either the article's history, its forks, or the resolutions overlay.
	HasMoreRevisions   bool `json:"hasMoreRevisions"`
	HasMoreForks       bool `json:"hasMoreForks"`
	HasMoreResolutions bool `json:"hasMoreResolutions"`
	RevisionCount      int  `json:"revisionCount"`
	ForkCount          int  `json:"forkCount"`
	// Resolutions lists every resolver's currently honored revision for
	// the article, most recently resolved first. A resolution for a
	// revision this node doesn't hold still lists — the row is stored
	// on ingest for exactly that reason.
	Resolutions []DagResolution `json:"resolutions"`
}

// AcceptVersionRequest records the reader's explicit preference for
// one revision as their current view of the article (ticket 19 group
// B). Score is 1 (spam) to 5 (insightful), matching the app-wide
// rating scale; it maps to direct overall trust in the revision's
// author. This is a local, read-side computation — it mutates the
// reader's own trust, never the article.
type AcceptVersionRequest struct {
	RevisionID string `json:"revisionId"`
	Score      int    `json:"score"`
}

type AcceptVersionResponse struct {
	Accepted bool    `json:"accepted"`
	Trust    float64 `json:"trust"`
}

// ResolveCurrentRequest asks which revision of the article
// (authorPubkey, dTag) the viewer should see — the module-offered
// default ADR 0016 always left to callers (every one of which
// defaulted to newest). The rule is the viewer's own trust graph, per
// ADR 0034.
type ResolveCurrentRequest struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

// ResolveCurrentResponse carries the resolved revision and the basis
// it was chosen on (ticket 07's vocabulary): "trusted-endorsement"
// (the revision whose trust-discounted endorsement evidence projects
// confidently — P at the applied bar), "contested" (trusted readers
// disagree — split across two revisions within each other's
// uncertainty, or endorse-vs-debunk on the revision itself; Revision
// renders as the top-P candidate with ContestedWith surfaced
// alongside), or "newest" (no trusted testimony anywhere, or none
// that clears honest doubt — the old no-opinion default, kept with
// its reason: something must render).
type ResolveCurrentResponse struct {
	Revision repository.WikiRevision `json:"revision"`
	Basis    string                  `json:"basis"`
	// ContestedWith is the rival revision when basis is "contested":
	// the sources the viewer trusts disagree between Revision and this
	// one (or, when nothing else carries trusted testimony, the newest
	// revision that would otherwise render). Nil otherwise.
	ContestedWith *repository.WikiRevision `json:"contestedWith,omitempty"`
	// Published reports whether this resolve emitted a kind:8822
	// resolution event: only a change of honored revision publishes, so
	// re-resolving the same revision is silent (ADR 0034). False when
	// nothing changed or the network send failed (the stored row and
	// the resolve itself still stand).
	Published bool `json:"published"`
	// ChangedSinceRead is true when the resolved revision differs from
	// the one the viewer last read (a get on a revision): the
	// changed-since-last-read badge. False when never read — nothing
	// has changed since a check that never happened. A resolve never
	// marks read; only reading does, or the badge would erase itself
	// before anyone saw it.
	ChangedSinceRead bool `json:"changedSinceRead"`
	// LastReadRevisionID is the revision the viewer last read, "" when
	// they never read the article — the badge's "from" end of the diff.
	LastReadRevisionID string `json:"lastReadRevisionId"`
}

func (w *Wiki) Operations() []module.Operation {
	return []module.Operation{
		module.Op("publish", w.handlePublish),
		module.Op("fork", w.handleFork),
		module.Op("get", w.handleGet),
		module.Op("blame", w.handleBlame),
		module.Op("listRevisions", w.handleListRevisions),
		module.Op("feed", w.handleFeed),
		module.Op("proposeMerge", w.handleProposeMerge),
		module.Op("listMergeRequests", w.handleListMergeRequests),
		module.Op("search", w.handleSearch),
		module.Op("byDTag", w.handleByDTag),
		module.Op("trending", w.handleTrending),
		module.Op("save", w.handleSave),
		module.Op("unsave", w.handleUnsave),
		module.Op("library", w.handleLibrary),
		module.Op("endorse", w.handleEndorse),
		module.Op("viewerEndorsement", w.handleViewerEndorsement),
		module.Op("backlinks", w.handleBacklinks),
		module.Op("dag", w.handleDag),
		module.Op("acceptVersion", w.handleAcceptVersion),
		module.Op("resolveCurrent", w.handleResolveCurrent),
		module.Op("respondMerge", w.handleRespondMerge),
		module.Op("mergeInbox", w.handleMergeInbox),
		module.Op("seedFromPost", w.handleSeedFromPost),
		module.Op("mute", w.handleMute),
		module.Op("unmute", w.handleUnmute),
		module.Op("mutes", w.handleMutes),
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
	// Reading a revision is the viewer's attention moment (ADR 0034,
	// the post_reads precedent): record it so resolveCurrent's
	// changed-since badge knows what "last time you checked" means. A
	// failed badge row must not fail the read itself (the sinkNotifier
	// contract), so the mark is best-effort and silent.
	_ = w.wiki.SaveRead(ctx, repository.WikiRead{
		ViewerPubkey: w.self,
		AuthorPubkey: rev.AuthorPubkey,
		DTag:         rev.DTag,
		RevisionID:   rev.ID,
		ReadAt:       time.Now().Unix(),
	})
	return GetResponse{Revision: rev}, nil
}

func (w *Wiki) handleListRevisions(ctx context.Context, req ListRevisionsRequest) (ListRevisionsResponse, error) {
	limit, offset := normalizeWikiPage(req.Limit, req.Offset)
	readPage := func() ([]repository.WikiRevision, bool, error) {
		rows, err := w.wiki.ListRevisions(ctx, req.AuthorPubkey, req.DTag, limit+1, offset)
		if err != nil {
			return nil, false, err
		}
		page, hasMore := trimWikiPage(rows, limit)
		// SQL pages newest-first so the first page is useful to a reader;
		// retain the operation's established oldest-first order within it.
		reverseWikiRevisions(page)
		return page, hasMore, nil
	}
	revs, hasMore, err := readPage()
	if err != nil {
		return ListRevisionsResponse{}, err
	}
	// The thin-article widen (i18n ticket 05's second consumer of the
	// tag-value filter): an article this node has HEARD of - a merge
	// request's target, a post's wiki-context reference - but holds no
	// revisions of answers from the network, one #d + author query,
	// the wire shape the repo's QueryByTagValues mirrors locally. The
	// wiki's own widen-thin conventions hold: best-effort (a failed
	// fan-in degrades to the local answer), ingest through
	// revisionFromEvent so a fetched revision is bit-identical to a
	// subscribed one, re-read after the fetch.
	if len(revs) == 0 && offset == 0 && w.conn != nil && req.AuthorPubkey != "" && req.DTag != "" {
		if w.widenThinArticle(ctx, req.AuthorPubkey, req.DTag) {
			if revs, hasMore, err = readPage(); err != nil {
				return ListRevisionsResponse{}, err
			}
		}
	}
	return ListRevisionsResponse{Revisions: revs, HasMore: hasMore}, nil
}

// widenThinArticle asks the network for one article's revisions by
// #d tag value + author, ingesting whatever comes back. Returns
// whether anything was stored. Every failure is false - the local
// (empty) answer stands, exactly like widenFromDiscovered's own
// best-effort shape - because an unreachable relay and an article
// nobody published are both, to the caller, an empty revision list.
func (w *Wiki) widenThinArticle(ctx context.Context, authorPubkey, dTag string) bool {
	notes, err := w.conn.Query(network.Filter{
		Kinds:     []int{KindRevision},
		Authors:   []string{authorPubkey},
		TagValues: map[string][]string{"d": {dTag}},
		Mode:      network.QueryRecent,
		// The thin-article article is by definition one whose author
		// this node has no relay list for (a merge target heard about
		// third-hand), so the outbox-shaped plan is empty - the same
		// day-zero treatment profile.fetch and the cold-tag feed
		// already give empty plans.
		FallbackToBootstrap: true,
	})
	if err != nil {
		return false
	}
	stored := false
	for i := range notes {
		if notes[i].Kind != KindRevision || len(notes[i].Raw) == 0 {
			continue
		}
		var evt nostr.Event
		if err := json.Unmarshal(notes[i].Raw, &evt); err != nil {
			continue // not a wire event we can re-derive; skip
		}
		rev := revisionFromEvent(evt)
		if rev.DTag != dTag {
			continue // a relay answering outside the filter's contract
		}
		if err := w.wiki.SaveRevision(ctx, rev); err != nil {
			return stored // surface nothing; what landed stands
		}
		stored = true
	}
	return stored
}

func (w *Wiki) handleFeed(ctx context.Context, req FeedRequest) (FeedResponse, error) {
	tag := normalizeTag(req.Tag)
	group, err := w.acceptedTagGroup(ctx, tag)
	if err != nil {
		return FeedResponse{}, err
	}
	seen := map[string]bool{}
	revs := []repository.WikiRevision{}
	for _, member := range group {
		found, err := w.wiki.ListByTag(ctx, member)
		if err != nil {
			return FeedResponse{}, err
		}
		for _, rev := range found {
			if !seen[rev.ID] {
				seen[rev.ID] = true
				revs = append(revs, rev)
			}
		}
	}
	sort.Slice(revs, func(i, j int) bool {
		if revs[i].CreatedAt == revs[j].CreatedAt {
			return revs[i].ID > revs[j].ID
		}
		return revs[i].CreatedAt > revs[j].CreatedAt
	})
	limit := req.Limit
	if limit <= 0 {
		limit = WikiFeedDefaultLimit
	}
	if len(revs) > limit {
		revs = revs[:limit]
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
	limit, offset := normalizeWikiPage(req.Limit, req.Offset)
	rows, err := w.wiki.ListMergeRequests(ctx, req.TargetAuthorPubkey, req.TargetDTag, limit+1, offset)
	if err != nil {
		return ListMergeRequestsResponse{}, err
	}
	mrs, hasMore := trimWikiPage(rows, limit)
	return ListMergeRequestsResponse{MergeRequests: mrs, HasMore: hasMore}, nil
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
	consulted, err := w.widenThinSearch(ctx, req.Query, revs)
	if err != nil {
		return SearchResponse{}, err
	}
	if len(consulted) > 0 {
		if revs, err = w.wiki.Search(ctx, req.Query, limit); err != nil {
			return SearchResponse{}, err
		}
	}
	if consulted == nil {
		consulted = []string{} // wire shape: always a JSON array
	}
	return SearchResponse{Revisions: revs, ConsultedRelays: consulted}, nil
}

// handleByDTag answers a wikilink tap: every locally-held article under
// the d-tag, one row per article. Deliberately local-only — no widen —
// because the link's target is expected already-known (the article that
// linked to it held both), and a network miss on an unknown link is the
// d-tag search screen's own honest empty, not a fetch the reader never
// asked for.
func (w *Wiki) handleByDTag(ctx context.Context, req ByDTagRequest) (ByDTagResponse, error) {
	if req.DTag == "" {
		return ByDTagResponse{}, fmt.Errorf("wiki: dTag is required")
	}
	revs, err := w.wiki.ListByDTag(ctx, req.DTag)
	if err != nil {
		return ByDTagResponse{}, err
	}
	if revs == nil {
		revs = []repository.WikiRevision{} // wire shape: always a JSON array
	}
	return ByDTagResponse{Revisions: revs}, nil
}

// widenThinSearch is ticket 20's routing half for search: a keyword
// search with no local matches asks the relays adopted from trusted
// peers' kind:30002 signals for the query's most salient word (a
// lowercase, alnum-word stand-in for "the topic this search is about" —
// a full query-to-tag semantic mapping is out of scope) and ingests the
// revisions that come back through the module's own event→revision
// conversion, the same one the subscription path uses.
//
// Best-effort like post's widenThinTagFeed: a failed fan-in still
// reports the attempted relays, and an engine without the network host
// or a query with no adoptable tag is the exact pre-ticket-20 behaviour.
func (w *Wiki) widenThinSearch(ctx context.Context, query string, local []repository.WikiRevision) ([]string, error) {
	if len(local) > 0 || w.conn == nil {
		return nil, nil
	}
	tag := queryTag(query)
	if tag == "" {
		return nil, nil
	}
	return w.widenFromDiscovered(ctx, tag, KindRevision)
}

// widenFromDiscovered is the shared fetch-and-ingest behind
// widenThinSearch and widenThinTrending: query the relays the Rendezvous
// planner selects for tag (which unions discovered relays in), save every
// returned revision through revisionFromEvent, and report the discovered
// relays that were consulted. Errors from the fan-in itself are swallowed
// (the routing decision — attempted — is the observable; the local
// results stand), while storage failures of ingested revisions surface.
func (w *Wiki) widenFromDiscovered(ctx context.Context, tag string, kind int) ([]string, error) {
	group, err := w.acceptedTagGroup(ctx, tag)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	consulted := []string{}
	for _, member := range group {
		ids, err := w.widenFromLiteralDiscovered(ctx, member, kind)
		if err != nil {
			return consulted, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				consulted = append(consulted, id)
			}
		}
	}
	return consulted, nil
}

func (w *Wiki) widenFromLiteralDiscovered(ctx context.Context, tag string, kind int) ([]string, error) {
	consulted := w.consultedRelayIDs(tag)
	if len(consulted) == 0 {
		return nil, nil
	}
	notes, err := w.conn.Query(network.Filter{
		Tags:  []string{tag},
		Kinds: []int{kind},
		Mode:  network.QueryRecent,
	})
	if err != nil {
		return consulted, nil // dialed but failed: report the attempt
	}
	for i := range notes {
		if notes[i].Kind != kind || len(notes[i].Raw) == 0 {
			continue
		}
		var evt nostr.Event
		if err := json.Unmarshal(notes[i].Raw, &evt); err != nil {
			continue // not a wire event we can re-derive; skip
		}
		rev := revisionFromEvent(evt)
		if rev.DTag == "" {
			continue
		}
		if err := w.wiki.SaveRevision(ctx, rev); err != nil {
			if repository.IsRetainSkip(err) {
				continue
			}
			return nil, fmt.Errorf("wiki: ingest fetched revisions: %w", err)
		}
	}
	return consulted, nil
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
	consulted, err := w.widenThinTrending(ctx, articles)
	if err != nil {
		return TrendingResponse{}, err
	}
	if len(consulted) > 0 {
		if articles, err = w.wiki.Trending(ctx, limit); err != nil {
			return TrendingResponse{}, err
		}
	}
	if consulted == nil {
		consulted = []string{} // wire shape: always a JSON array
	}
	return TrendingResponse{Articles: articles, ConsultedRelays: consulted}, nil
}

// widenThinTrending is ticket 20's routing half for trending: an empty
// local trending list asks the discovered relays of the node's first
// signalled tag (sorted for determinism — trending itself carries no
// tag dimension, so any discovered tag's relays stand in for "the
// topics this node cares about") and surfaces whatever comes back.
func (w *Wiki) widenThinTrending(ctx context.Context, local []repository.WikiArticleSummary) ([]string, error) {
	if len(local) > 0 || w.conn == nil {
		return nil, nil
	}
	for _, tag := range w.discoveredTags() {
		consulted, err := w.widenFromDiscovered(ctx, tag, KindRevision)
		if err != nil || len(consulted) > 0 {
			return consulted, err
		}
	}
	return nil, nil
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

// handleEndorse signs and publishes a kind:8820 verdict on one revision,
// then saves it locally — the same sign-save-publish shape handlePublish
// uses, and the same "publish failure is a successful-but-unpublished
// result" rule every write op in this module carries.
func (w *Wiki) handleEndorse(ctx context.Context, req EndorseRequest) (EndorseResponse, error) {
	if req.RevisionID == "" {
		return EndorseResponse{}, fmt.Errorf("wiki: revisionId is required")
	}
	if req.Verdict != "endorse" && req.Verdict != "debunk" {
		return EndorseResponse{}, fmt.Errorf("wiki: verdict must be endorse or debunk, got %q", req.Verdict)
	}
	rev, err := w.wiki.GetRevision(ctx, req.RevisionID)
	if err != nil {
		return EndorseResponse{}, fmt.Errorf("wiki: look up revision %q: %w", req.RevisionID, err)
	}
	blame, err := BlameRevision(ctx, w.wiki, req.RevisionID, req.StartLine, req.EndLine)
	if err != nil {
		return EndorseResponse{}, fmt.Errorf("wiki: validate endorsement scope: %w", err)
	}
	if !blame.Complete {
		return EndorseResponse{}, fmt.Errorf("wiki: endorsement requires complete revision ancestry")
	}
	if (req.StartLine != 0 || req.EndLine != 0) && len(blame.Lines) == 0 {
		return EndorseResponse{}, fmt.Errorf("wiki: endorsement passage must select at least one line")
	}

	payload, err := json.Marshal(wireEndorsement{
		Verdict: req.Verdict, Reason: req.Reason,
		StartLine: req.StartLine, EndLine: req.EndLine,
	})
	if err != nil {
		return EndorseResponse{}, fmt.Errorf("wiki: marshal endorsement: %w", err)
	}
	evt := nostr.Event{
		PubKey:    w.self,
		Kind:      KindEndorsement,
		Content:   string(payload),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", rev.ID}, {"p", rev.AuthorPubkey}},
	}
	if err := w.identity.Sign(&evt); err != nil {
		return EndorseResponse{}, fmt.Errorf("wiki: sign: %w", err)
	}

	e := endorsementFromEvent(evt)
	if err := w.wiki.SaveEndorsement(ctx, e); err != nil {
		return EndorseResponse{}, fmt.Errorf("wiki: save endorsement: %w", err)
	}
	if err := w.applyEndorsementAccrual(ctx, evt, wikiEditingEvidenceFor(e.Verdict)); err != nil {
		return EndorseResponse{}, err
	}
	if err := w.publish.Publish(ctx, evt); err != nil {
		return EndorseResponse{Endorsement: e, Published: false}, nil
	}
	return EndorseResponse{Endorsement: e, Published: true}, nil
}

func (w *Wiki) handleViewerEndorsement(ctx context.Context, req ViewerEndorsementRequest) (ViewerEndorsementResponse, error) {
	if req.RevisionID == "" {
		return ViewerEndorsementResponse{}, fmt.Errorf("wiki: revisionId is required")
	}
	e, err := w.wiki.Endorsement(ctx, req.RevisionID, w.self)
	if errors.Is(err, repository.ErrNotFound) {
		return ViewerEndorsementResponse{Found: false}, nil
	}
	if err != nil {
		return ViewerEndorsementResponse{}, err
	}
	return ViewerEndorsementResponse{Found: true, Endorsement: &e}, nil
}

// applyEndorsementAccrual applies one endorse/debunk event's effects
// locally (ticket 13, subjective-logic): current-line contributors'
// wiki-editing standing accrues proportionally on the global axis and,
// when the article carries a tag, the per-tag axis — community.go's
// applyCheckVote/adjustCheckTrust shape, ported. delta is the evidence
// this node credits the endorsement with: full unit mass for this
// node's own endorsement (handleEndorse), discounted by this node's
// trust opinion of the endorser for a foreign one (the
// wiki-endorsements subscription below). On the endorser's own node the
// endorser also accrues wikiEditingSkillMass of positive testimony
// (endorsing is practice; the penalty side of a verdict stays on the
// content contributors). resolveCurrent is never touched by this — it reads
// the endorsement rows directly and stays a pure read, per design.
//
// A revision this node doesn't hold yet (the same backfill-ordering gap
// endorsement storage itself already tolerates) has nothing to accrue
// onto and is silently skipped rather than erroring — it is not
// retroactively accrued once the revision arrives later, a known, minor
// limitation consistent with every other read path here that only
// renders what it holds.
func (w *Wiki) applyEndorsementAccrual(ctx context.Context, evt nostr.Event, delta wot.Evidence) error {
	e := endorsementFromEvent(evt)
	if e.RevisionID == "" || e.LabelerPubkey == "" {
		return nil // malformed, nothing usable
	}
	rev, err := w.wiki.GetRevision(ctx, e.RevisionID)
	if err != nil {
		return nil // revision not held locally yet
	}

	articleTag := primaryTag(rev.Tags)
	globalTag, perTagTag := wot.ExpertiseTags(wikiEditingAxis, articleTag)
	blame, err := BlameRevision(ctx, w.wiki, rev.ID, e.StartLine, e.EndLine)
	if errors.Is(err, repository.ErrNotFound) {
		return nil // the target disappeared between the lookup and blame
	}
	if errors.Is(err, errInvalidBlameRange) {
		return nil // retain delivery, but never accrue an invalid foreign passage
	}
	if err != nil {
		return err
	}
	// Incomplete ancestry cannot support an honest contributor split. Withhold
	// the content verdict rather than attributing inherited work to the latest
	// signer; casting the verdict still counts as the endorser's own practice.
	if blame.Complete && len(blame.Lines) > 0 {
		for _, contribution := range lineContributions(blame.Lines) {
			share := delta.Scale(float64(contribution.lines) / float64(len(blame.Lines)))
			if err := w.adjustEditingTrust(ctx, contribution.authorPubkey, globalTag, share); err != nil {
				return err
			}
			if articleTag != "" {
				if err := w.adjustEditingTrust(ctx, contribution.authorPubkey, perTagTag, share); err != nil {
					return err
				}
			}
		}
	}
	// The endorser's own accrual, on the endorser's node only — a
	// foreign node records what it thinks of the content contributors, never
	// skill on the endorser's behalf.
	if evt.PubKey == w.self {
		skill := wot.Evidence{R: wikiEditingSkillMass}
		if err := w.adjustEditingTrust(ctx, evt.PubKey, globalTag, skill); err != nil {
			return err
		}
		if articleTag != "" {
			if err := w.adjustEditingTrust(ctx, evt.PubKey, perTagTag, skill); err != nil {
				return err
			}
		}
	}
	return nil
}

// adjustEditingTrust adds one endorsement's evidence to one wiki-editing
// axis and persists it in the WoT self vector — Dirichlet accrual,
// community.go's adjustCheckTrust copied for wiki's axis: an
// endorse-then-debunk history reads honestly contested ({r, w} both
// real), never a clamped-zero absence. The write routes through
// rating's live evidence seam when the sibling is provisioned, so the
// movement reaches friends through the ordinary trust share; without
// rating, the direct store write keeps accrual working locally.
func (w *Wiki) adjustEditingTrust(ctx context.Context, target, tag string, delta wot.Evidence) error {
	if w.wotStore == nil || delta.Mass() == 0 {
		return nil
	}
	engine, err := wot.Rehydrate(ctx, w.wotStore)
	if err != nil {
		return fmt.Errorf("wiki: rehydrate trust graph: %w", err)
	}
	current, _ := engine.GetSelfEvidence(tag, target)
	next := current.Add(delta)
	if w.trust != nil {
		return w.trust.ApplyTaggedEvidence(ctx, tag, target, next)
	}
	return w.wotStore.SaveSelfRating(ctx, tag, target, next, time.Now())
}

// wikiEditingEvidenceFor is one endorse/debunk's testimony shape:
// endorsing is r-evidence on the content contributors, debunking is
// w-evidence to the same mass — community.go's checkVoteEvidenceFor
// shape, re-cut with wiki's own constant.
func wikiEditingEvidenceFor(verdict string) wot.Evidence {
	if verdict == "endorse" {
		return wot.Evidence{R: wikiEditingEvidenceMass}
	}
	return wot.Evidence{W: wikiEditingEvidenceMass}
}

// primaryTag resolves an article's per-tag accrual domain from its
// revision's own tags — community.go's postPrimaryTag shape, re-cut:
// the first tag is the article's primary one, "" when untagged.
func primaryTag(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return tags[0]
}

// handleBacklinks is a purely local read: fork and wikilink references
// are derived from revisions this node already has, never fetched on
// demand.
func (w *Wiki) handleBacklinks(ctx context.Context, req BacklinksRequest) (BacklinksResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return BacklinksResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	links, err := w.wiki.Backlinks(ctx, req.AuthorPubkey, req.DTag)
	if err != nil {
		return BacklinksResponse{}, err
	}
	if links == nil {
		links = []repository.WikiBacklink{} // wire shape: always a JSON array
	}
	return BacklinksResponse{Backlinks: links}, nil
}

// handleDag assembles one page of the article's revision DAG: its own
// revisions plus fork descendants, each node carrying the current
// endorsement tallies and this node's overall WoT score for its author,
// and edges carrying the fork lineage plus the implicit per-author
// revision chains (an edit of one's own article has no lineage tag —
// without an inferred edge, every such revision would be an isolated
// node and the author's own history would disappear from the graph).
//
// Each page is oldest-first internally, so the implicit revision chain is a
// single forward pass. A continuation also emits the connector into the
// preceding page, keeping the chain whole when a client appends pages.
// wotScore is computed from a
// freshly rehydrated engine per call, the topic module's per-read rule:
// a trust change takes effect on the next dag call without any
// invalidation plumbing.
func (w *Wiki) handleDag(ctx context.Context, req DagRequest) (DagResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return DagResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	limit, revisionOffset := normalizeWikiPage(req.Limit, req.RevisionOffset)
	_, forkOffset := normalizeWikiPage(req.Limit, req.ForkOffset)
	_, resolutionOffset := normalizeWikiPage(req.Limit, req.ResolutionOffset)
	revisionRows, err := w.wiki.ListRevisions(ctx, req.AuthorPubkey, req.DTag, limit+1, revisionOffset)
	if err != nil {
		return DagResponse{}, err
	}
	revisions, hasMoreRevisions := trimWikiPage(revisionRows, limit)
	reverseWikiRevisions(revisions)
	forkRows, err := w.wiki.ForkDescendants(ctx, req.AuthorPubkey, req.DTag, limit+1, forkOffset)
	if err != nil {
		return DagResponse{}, err
	}
	forks, hasMoreForks := trimWikiPage(forkRows, limit)
	reverseWikiRevisions(forks)

	// wot.Rehydrate on every call is the topic module's own cold-path
	// shape: the DAG page is a bounded read, and re-reading the persisted
	// trust graph per call buys live trust without invalidation state.
	engine, err := wot.Rehydrate(ctx, w.wotStore)
	if err != nil {
		return DagResponse{}, fmt.Errorf("wiki: rehydrate trust graph: %w", err)
	}

	nodes := make([]DagNode, 0, len(revisions)+len(forks))
	edges := []DagEdge{}
	authorScores := map[string]float64{}
	lastByAuthor := map[string]string{}
	// A self-fork back into the same dTag shows up in both lists — it
	// is one of the article's own revisions (ListRevisions) and a fork
	// descendant (ForkDescendants) — so each revision is emitted once,
	// keyed by ID. Which half renders it doesn't matter: both feed the
	// same addNode, which classifies the edge from the revision's own
	// ForkOf (fork) or its position in the author's chain (revision).
	emitted := map[string]bool{}

	addNode := func(rev repository.WikiRevision) error {
		if emitted[rev.ID] {
			return nil
		}
		emitted[rev.ID] = true
		score, seen := authorScores[rev.AuthorPubkey]
		if !seen {
			score, _ = engine.GetScore("", rev.AuthorPubkey)
			authorScores[rev.AuthorPubkey] = score
		}
		counts, err := w.wiki.EndorsementCounts(ctx, rev.ID)
		if err != nil {
			return err
		}
		nodes = append(nodes, DagNode{
			Revision:     rev,
			WotScore:     score,
			EndorseCount: counts.Endorse,
			DebunkCount:  counts.Debunk,
		})
		switch {
		case rev.ForkOf != "":
			edges = append(edges, DagEdge{From: rev.ForkOf, To: rev.ID, Kind: "fork"})
		default:
			// An author's own consecutive revisions of the same article
			// chain together implicitly — see the handler's doc comment.
			if prev, ok := lastByAuthor[rev.AuthorPubkey]; ok {
				edges = append(edges, DagEdge{From: prev, To: rev.ID, Kind: "revision"})
			}
		}
		lastByAuthor[rev.AuthorPubkey] = rev.ID
		return nil
	}

	for _, rev := range revisions {
		if err := addNode(rev); err != nil {
			return DagResponse{}, err
		}
	}
	if revisionOffset > 0 && len(revisions) > 0 {
		// The newest row in this older page immediately precedes the oldest
		// row in the already-loaded newer page. Emit that cross-page edge
		// without adding the boundary node a second time.
		boundaryRows, err := w.wiki.ListRevisions(ctx, req.AuthorPubkey, req.DTag, 1, revisionOffset-1)
		if err != nil {
			return DagResponse{}, err
		}
		if len(boundaryRows) == 1 && boundaryRows[0].ForkOf == "" {
			if previous, ok := lastByAuthor[boundaryRows[0].AuthorPubkey]; ok {
				edges = append(edges, DagEdge{From: previous, To: boundaryRows[0].ID, Kind: "revision"})
			}
		}
	}
	for _, rev := range forks {
		if err := addNode(rev); err != nil {
			return DagResponse{}, err
		}
	}
	resolutionRows, err := w.wiki.ListResolutionsByArticle(ctx, req.AuthorPubkey, req.DTag, limit+1, resolutionOffset)
	if err != nil {
		return DagResponse{}, err
	}
	resolutions, hasMoreResolutions := trimWikiPage(resolutionRows, limit)
	dagRes := make([]DagResolution, 0, len(resolutions))
	for _, res := range resolutions {
		dagRes = append(dagRes, DagResolution{
			ResolverPubkey: res.ResolverPubkey,
			RevisionID:     res.RevisionID,
			ResolvedAt:     res.ResolvedAt,
		})
	}
	return DagResponse{
		Nodes: nodes, Edges: edges, Resolutions: dagRes,
		HasMoreRevisions: hasMoreRevisions, HasMoreForks: hasMoreForks,
		HasMoreResolutions: hasMoreResolutions,
		RevisionCount:      len(revisions), ForkCount: len(forks),
	}, nil
}

// handleAcceptVersion records the reader's own preference for one
// revision as their current view of the article, as a direct trust
// score for the revision's author (the pre-v3 semantics: score 1-5
// maps to (score-1)/4, an overall-trust bump with no per-tag category
// — the ticket's criterion is a local, read-side computation affecting
// future WoT-weighted reads, not a mutation of the article).
func (w *Wiki) handleAcceptVersion(ctx context.Context, req AcceptVersionRequest) (AcceptVersionResponse, error) {
	if req.RevisionID == "" {
		return AcceptVersionResponse{}, fmt.Errorf("wiki: revisionId is required")
	}
	if req.Score < 1 || req.Score > 5 {
		return AcceptVersionResponse{}, fmt.Errorf("wiki: score must be between 1 and 5, got %d", req.Score)
	}
	rev, err := w.wiki.GetRevision(ctx, req.RevisionID)
	if err != nil {
		return AcceptVersionResponse{}, fmt.Errorf("wiki: look up revision %q: %w", req.RevisionID, err)
	}

	trust := float64(req.Score-1) / 4.0
	if w.ratingAccept != nil {
		if err := w.ratingAccept(ctx, rev.AuthorPubkey, trust); err != nil {
			return AcceptVersionResponse{}, fmt.Errorf("wiki: apply trust: %w", err)
		}
	} else if w.wotStore != nil {
		// No rating module: write the persisted vector directly. The
		// live engine (if any other module holds one) picks it up on
		// its next rehydrate — acceptVersion still works, just without
		// an immediate recalculation or broadcast. Same pseudo-evidence
		// convention the live path uses (ADR 0039): the mapped lean at
		// the override strength.
		if err := w.wotStore.SaveSelfRating(ctx, "", rev.AuthorPubkey, wot.FromLean(trust, wot.OverrideMass), time.Now()); err != nil {
			return AcceptVersionResponse{}, fmt.Errorf("wiki: save trust: %w", err)
		}
	}
	return AcceptVersionResponse{Accepted: true, Trust: trust}, nil
}

// handleResolveCurrent answers "which revision of this article should
// I see" with the viewer's own trust graph (ADR 0034, re-shaped by
// ticket 07): each endorsement is one unit of testimony — belief mass
// for endorse, disbelief mass for debunk — discounted by the viewer's
// overall trust opinion of the endorser (Def 14.6 via
// wot.DiscountOpinion; the viewer's own word is a full undiscounted
// assertion, an endorser the viewer has no trust position on
// contributes exactly nothing — forty strangers' clicks are not fifty
// times a friend's word, the raw-net-count defect this replaces).
// The per-revision evidence fuses by count addition (Thm 12.2) and
// revisions rank by projected probability P:
//
//   - the two best-supported belief-backed revisions within each
//     other's uncertainty → "contested": the sources the viewer
//     trusts disagree between them, surface both (the same principle
//     as the friends-split badge, map.md decision 8/12);
//   - otherwise the top revision at or above the applied bar →
//     "trusted-endorsement";
//   - otherwise endorse-vs-debunk conflict on the top revision itself
//     (both masses real, the interval still spanning the base rate) →
//     "contested" against the runner-up or the newest fallback;
//   - otherwise "newest": no trusted testimony, or none that clears
//     honest doubt — the old no-opinion default, minus revisions the
//     viewer's trustees net-debunk, exactly its pre-fusion content
//     (a debunk-only newest is never the viewer's current while an
//     older non-debunked one exists).
//
// The trustEndorseFloor existential and the raw net counts die here:
// the discount prices endorser strength continuously, and conflict is
// a representable verdict rather than a cancellation.
//
// The trust engine is rehydrated per call — handleDag's own per-read
// rule — so a trust change takes effect on the next resolve without
// any invalidation plumbing.
func (w *Wiki) handleResolveCurrent(ctx context.Context, req ResolveCurrentRequest) (ResolveCurrentResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return ResolveCurrentResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	revisions, err := readAllRevisions(ctx, w.wiki, req.AuthorPubkey, req.DTag)
	if err != nil {
		return ResolveCurrentResponse{}, err
	}
	if len(revisions) == 0 {
		return ResolveCurrentResponse{}, fmt.Errorf("wiki: no revisions held for article %s/%s", req.AuthorPubkey, req.DTag)
	}
	endorsements, err := readAllEndorsements(ctx, w.wiki, req.AuthorPubkey, req.DTag)
	if err != nil {
		return ResolveCurrentResponse{}, err
	}
	engine, err := wot.Rehydrate(ctx, w.wotStore)
	if err != nil {
		return ResolveCurrentResponse{}, fmt.Errorf("wiki: rehydrate trust graph: %w", err)
	}

	evidence := map[string]wot.Evidence{}
	for _, e := range endorsements {
		var unit wot.Evidence
		switch e.Verdict {
		case "endorse":
			unit = wot.Evidence{R: endorsementEvidenceMass}
		case "debunk":
			unit = wot.Evidence{W: endorsementEvidenceMass}
		default:
			continue
		}
		if e.LabelerPubkey == w.self {
			evidence[e.RevisionID] = evidence[e.RevisionID].Add(unit)
			continue
		}
		p, u, found := engine.GetOpinion("", e.LabelerPubkey)
		if !found {
			continue
		}
		b := p - wot.BaseRate*u // P = b + a·u under the engine's base rate
		evidence[e.RevisionID] = evidence[e.RevisionID].Add(wot.DiscountOpinion(b, 1-b-u, u, unit))
	}

	// readAllRevisions returns globally oldest-first history; walking backward
	// gives newest-first candidates, so a strict-> argmax keeps newer ties.
	var cands []resolvedCandidate
	for i := len(revisions) - 1; i >= 0; i-- {
		if ev := evidence[revisions[i].ID]; ev.Mass() > 0 {
			cands = append(cands, resolvedCandidate{rev: revisions[i], ev: ev})
		}
	}

	var chosen repository.WikiRevision
	var basis string
	var contestedWith *repository.WikiRevision
	if len(cands) == 0 {
		// Nobody the viewer trusts said anything: the no-opinion
		// default — newest overall, something must render.
		chosen, basis = revisions[len(revisions)-1], "newest"
	} else {
		top := cands[0]
		for _, c := range cands[1:] {
			if c.ev.P() > top.ev.P() {
				top = c
			}
		}
		var runnerUp *resolvedCandidate
		for i := range cands {
			if cands[i].rev.ID != top.rev.ID && (runnerUp == nil || cands[i].ev.P() > runnerUp.ev.P()) {
				runnerUp = &cands[i]
			}
		}
		pTop, uTop := top.ev.P(), opinionU(top.ev)
		switch {
		case runnerUp != nil && runnerUp.ev.R > 0 && top.ev.R > 0 &&
			pTop-runnerUp.ev.P() <= uTop+opinionU(runnerUp.ev):
			// Two belief-backed revisions within each other's
			// uncertainty: trusted readers split between them.
			basis, chosen = "contested", top.rev
			contestedWith = &runnerUp.rev
		case pTop >= resolveApplyP:
			basis, chosen = "trusted-endorsement", top.rev
		case top.ev.R > 0 && top.ev.W > 0 && pTop-uTop <= wot.BaseRate:
			// Endorse-vs-debunk conflict on the revision itself —
			// real mass on both horns, the verdict unresolved. The
			// second surface is the runner-up's evidence when there
			// is one, else what the fallback would render.
			basis, chosen = "contested", top.rev
			if runnerUp != nil {
				contestedWith = &runnerUp.rev
			} else if fb := fallbackPick(revisions, evidence, top.rev.ID); fb.ID != top.rev.ID {
				contestedWith = &fb
			}
		default:
			// Below the bar with no honest contest: the no-opinion
			// default, minus revisions the viewer's trustees
			// net-debunk.
			basis, chosen = "newest", fallbackPick(revisions, evidence, "")
		}
	}

	// Publish-on-change (ADR 0034): the honored version is public, but
	// only a change publishes — re-resolving the same revision is
	// silent. The row goes through the same guarded upsert the
	// subscription uses, so the event's own echo back through ingest
	// is a no-op rather than a second write.
	published := false
	last, err := w.wiki.GetResolution(ctx, w.self, req.AuthorPubkey, req.DTag)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return ResolveCurrentResponse{}, fmt.Errorf("wiki: look up own resolution: %w", err)
	}
	changed := errors.Is(err, repository.ErrNotFound) || last.RevisionID != chosen.ID
	// Flood-control ticket 01: publish-on-change already stops a stable
	// resolution from republishing every render, but a resolution that
	// flaps between two close-evidence revisions across renders would
	// still re-publish on every flap. Self-throttled the same way an
	// unknown sender's resolutions are capped on ingest (above) — our
	// own identity has no "trust of self" to classify, so the unknown
	// tier is the honest one to hold ourselves to.
	if changed && w.emission != nil && !w.emission.Allow(w.self, KindResolution, network.VerdictUnknown, network.EmissionBudgetSocialSignal) {
		changed = false
	}
	if changed {
		evt := nostr.Event{
			PubKey:    w.self,
			Kind:      KindResolution,
			CreatedAt: nostr.Now(),
			Tags:      nostr.Tags{{"e", chosen.ID}, {"p", req.AuthorPubkey}, {"d", req.DTag}},
		}
		if err := w.identity.Sign(&evt); err != nil {
			return ResolveCurrentResponse{}, fmt.Errorf("wiki: sign resolution: %w", err)
		}
		if err := w.wiki.SaveResolution(ctx, resolutionFromEvent(evt)); err != nil {
			return ResolveCurrentResponse{}, fmt.Errorf("wiki: save resolution: %w", err)
		}
		published = w.publish.Publish(ctx, evt) == nil
	}

	// The changed-since badge, resolved-vs-read. A resolve never marks
	// read — only a get does — so the badge survives until the viewer
	// actually opens the new revision.
	changedSinceRead, lastRead := false, ""
	if read, err := w.wiki.GetRead(ctx, w.self, req.AuthorPubkey, req.DTag); err == nil {
		lastRead = read.RevisionID
		changedSinceRead = read.RevisionID != chosen.ID
	} else if !errors.Is(err, repository.ErrNotFound) {
		return ResolveCurrentResponse{}, fmt.Errorf("wiki: look up own read: %w", err)
	}
	return ResolveCurrentResponse{
		Revision:           chosen,
		Basis:              basis,
		ContestedWith:      contestedWith,
		Published:          published,
		ChangedSinceRead:   changedSinceRead,
		LastReadRevisionID: lastRead,
	}, nil
}

// opinionU reads an evidence value's uncertainty (the engine's shared
// prior makes Opinion's b/d/u the exact inverse of the counts).
func opinionU(ev wot.Evidence) float64 { _, _, u := ev.Opinion(); return u }

// resolvedCandidate is one revision with the endorsement evidence the
// viewer's trusted readers fused onto it — mass > 0 by construction.
type resolvedCandidate struct {
	rev repository.WikiRevision
	ev  wot.Evidence
}

// fallbackPick is the no-opinion default's choice: the newest revision
// the viewer's trustees did not net-debunk (untouched revisions count
// as non-debunked — a debunk-only newest is never current while an
// older non-debunked one exists), newest overall when every revision
// is net-debunked, because something must render. exclude drops one
// revision from consideration so the contested basis can ask "what
// would otherwise render".
func fallbackPick(revisions []repository.WikiRevision, evidence map[string]wot.Evidence, exclude string) repository.WikiRevision {
	for i := len(revisions) - 1; i >= 0; i-- {
		if revisions[i].ID == exclude {
			continue
		}
		if ev := evidence[revisions[i].ID]; ev.W <= ev.R {
			return revisions[i]
		}
	}
	return revisions[len(revisions)-1]
}

// handleRespondMerge signs and publishes the target author's verdict on
// a merge request as a kind:8824 event, then saves it locally — the same
// sign-save-publish shape every write op in this module uses. Only the
// merge request's target author may respond: the engine's identity is
// the responder, and a request targeting someone else's article is
// rejected rather than recorded as if it were authoritative.
//
// Adopting the proposed content is deliberately a separate, explicit
// choice (Adopt=true, the pre-v3 UI's own "Apply to my article" step):
// the verdict alone never changes article content. Everything the
// verdict needs is validated before any mutation runs, so an adoption
// failure can never return an error that hides an already-recorded
// verdict — it is reported in AdoptionError instead.
func (w *Wiki) handleRespondMerge(ctx context.Context, req RespondMergeRequest) (RespondMergeResponse, error) {
	if req.MergeRequestID == "" {
		return RespondMergeResponse{}, fmt.Errorf("wiki: mergeRequestId is required")
	}
	if req.Verdict != "accept" && req.Verdict != "reject" {
		return RespondMergeResponse{}, fmt.Errorf("wiki: verdict must be accept or reject, got %q", req.Verdict)
	}
	mr, err := w.wiki.GetMergeRequest(ctx, req.MergeRequestID)
	if err != nil {
		return RespondMergeResponse{}, fmt.Errorf("wiki: look up merge request %q: %w", req.MergeRequestID, err)
	}
	if mr.TargetAuthorPubkey != w.self {
		return RespondMergeResponse{}, fmt.Errorf("wiki: merge request %q targets %s's article, not the caller's", req.MergeRequestID, mr.TargetAuthorPubkey)
	}
	// Pre-fetch the proposed revision before any mutation: an accept-with-
	// adopt whose proposed revision is missing must fail cleanly, before
	// the verdict is saved, rather than half-way through.
	var proposed *repository.WikiRevision
	if req.Verdict == "accept" && req.Adopt {
		p, err := w.wiki.GetRevision(ctx, mr.ProposedRevisionID)
		if err != nil {
			return RespondMergeResponse{}, fmt.Errorf("wiki: look up proposed revision %q: %w", mr.ProposedRevisionID, err)
		}
		proposed = &p
	}

	evt := nostr.Event{
		PubKey:    w.self,
		Kind:      KindMergeResponse,
		Content:   req.Verdict,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"e", mr.ID},
			{"p", mr.ProposerPubkey},
		},
	}
	if err := w.identity.Sign(&evt); err != nil {
		return RespondMergeResponse{}, fmt.Errorf("wiki: sign: %w", err)
	}
	resp := repository.WikiMergeResponse{
		MergeRequestID:  mr.ID,
		ResponderPubkey: w.self,
		Verdict:         req.Verdict,
		CreatedAt:       int64(evt.CreatedAt),
	}
	if err := w.wiki.SaveMergeResponse(ctx, resp); err != nil {
		return RespondMergeResponse{}, fmt.Errorf("wiki: save response: %w", err)
	}

	out := RespondMergeResponse{Response: resp}
	out.Published = w.publish.Publish(ctx, evt) == nil

	if proposed != nil {
		rev, err := w.publishAdoptedRevision(ctx, *proposed, mr)
		if err != nil {
			// The verdict stands — saved and reported above. The adoption
			// is the part that failed, and it is surfaced as data on the
			// response, never as an op error that would discard the
			// verdict payload (module.Op never delivers a response
			// alongside an error).
			out.AdoptionError = err.Error()
			return out, nil
		}
		out.AcceptedRevision = &rev
		out.AdoptionPublished = true
	}
	return out, nil
}

// publishAdoptedRevision saves and publishes the proposed revision's
// content as the target author's own next revision of the target
// article — the "apply" half of an accepted merge. The new revision
// carries an e-tag pointing at the proposed revision (marker "adopted")
// so the lineage of every adopted revision stays queryable, mirroring
// handleFork's "fork" marker.
func (w *Wiki) publishAdoptedRevision(ctx context.Context, proposed repository.WikiRevision, mr repository.WikiMergeRequest) (repository.WikiRevision, error) {
	evt := nostr.Event{
		PubKey:    w.self,
		Kind:      KindRevision,
		Content:   proposed.Content,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"d", mr.TargetDTag},
			{"title", proposed.Title},
			{"e", proposed.ID, "", "adopted"},
		},
	}
	for _, tag := range normalizeTags(proposed.Tags) {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := w.identity.Sign(&evt); err != nil {
		return repository.WikiRevision{}, fmt.Errorf("wiki: sign adopted revision: %w", err)
	}
	rev := revisionFromEvent(evt)
	if err := w.wiki.SaveRevision(ctx, rev); err != nil {
		return repository.WikiRevision{}, fmt.Errorf("wiki: save adopted revision: %w", err)
	}
	// A failed publish is not an adoption failure: the revision is saved
	// and surfaces in every local read, exactly like an unpublished
	// publish/fork. The caller learns the network fate from
	// AdoptionPublished.
	_ = w.publish.Publish(ctx, evt)
	return rev, nil
}

// handleMergeInbox answers "what are MY merge requests" in both
// directions — proposals against the caller's articles (incoming) and
// proposals the caller sent (outgoing) — the one query the screen's
// two-tab layout needs, instead of the per-article listMergeRequests
// which cannot enumerate an author's articles. Each entry carries the
// base and proposed revisions this node has (nil fields when it doesn't
// — backfill ordering, same reasoning as the library's Revision nil) and
// the current verdict: "pending" when the target author hasn't
// responded, else their stored verdict. Only the target author's
// response counts; any other responder's kind:8824 is stored but never
// surfaces here.
func (w *Wiki) handleMergeInbox(ctx context.Context, req MergeInboxRequest) (MergeInboxResponse, error) {
	limit, incomingOffset := normalizeWikiPage(req.Limit, req.IncomingOffset)
	_, outgoingOffset := normalizeWikiPage(req.Limit, req.OutgoingOffset)
	incomingRows, err := w.wiki.ListMergeRequestsTargetingAuthor(ctx, w.self, limit+1, incomingOffset)
	if err != nil {
		return MergeInboxResponse{}, err
	}
	incomingReqs, incomingHasMore := trimWikiPage(incomingRows, limit)
	outgoingRows, err := w.wiki.ListMergeRequestsByProposer(ctx, w.self, limit+1, outgoingOffset)
	if err != nil {
		return MergeInboxResponse{}, err
	}
	outgoingReqs, outgoingHasMore := trimWikiPage(outgoingRows, limit)

	buildEntry := func(mr repository.WikiMergeRequest) (MergeInboxEntry, error) {
		entry := MergeInboxEntry{MergeRequest: mr, Verdict: "pending"}
		// ErrNotFound means this node hasn't fetched the revision yet
		// (backfill ordering) and renders as the bare reference; any
		// other error is a real storage failure the caller must see.
		if base, err := w.wiki.GetRevision(ctx, mr.BaseRevisionID); err == nil {
			entry.Base = &base
		} else if !errors.Is(err, repository.ErrNotFound) {
			return entry, err
		}
		if proposed, err := w.wiki.GetRevision(ctx, mr.ProposedRevisionID); err == nil {
			entry.Proposed = &proposed
		} else if !errors.Is(err, repository.ErrNotFound) {
			return entry, err
		}
		if resp, err := w.wiki.MergeResponse(ctx, mr.ID, mr.TargetAuthorPubkey); err == nil {
			entry.Verdict = resp.Verdict
		} else if !errors.Is(err, repository.ErrNotFound) {
			return entry, err
		}
		return entry, nil
	}

	incoming := make([]MergeInboxEntry, 0, len(incomingReqs))
	for _, mr := range incomingReqs {
		entry, err := buildEntry(mr)
		if err != nil {
			return MergeInboxResponse{}, err
		}
		incoming = append(incoming, entry)
	}
	outgoing := make([]MergeInboxEntry, 0, len(outgoingReqs))
	for _, mr := range outgoingReqs {
		entry, err := buildEntry(mr)
		if err != nil {
			return MergeInboxResponse{}, err
		}
		outgoing = append(outgoing, entry)
	}
	return MergeInboxResponse{
		Incoming: incoming, Outgoing: outgoing,
		IncomingHasMore: incomingHasMore, OutgoingHasMore: outgoingHasMore,
	}, nil
}

// handleSeedFromPost is a read, not a write: it hands the editor the
// post's content/author/tags to pre-fill a draft with (ticket 27's
// escalation), and the resulting article lands through wiki.publish once
// the author has actually authored it — no automatic synthesis, ever
// (the glossary's escalation definition). Reading the post needs the
// notes repository, which wiki does not otherwise hold: it is resolved
// from the same ctx.Store the rest of Provision captures, captured once
// here per call through the module context's store — the same
// optional-handle pattern the wiki module's Provision already uses.
func (w *Wiki) handleSeedFromPost(ctx context.Context, req SeedFromPostRequest) (SeedFromPostResponse, error) {
	if req.PostID == "" {
		return SeedFromPostResponse{}, fmt.Errorf("wiki: postId is required")
	}
	if w.notes == nil {
		return SeedFromPostResponse{}, fmt.Errorf("wiki: no note store configured")
	}
	note, err := w.notes.Get(ctx, req.PostID)
	if err != nil {
		return SeedFromPostResponse{}, fmt.Errorf("wiki: look up post %q: %w", req.PostID, err)
	}
	tags := make([]string, 0, len(note.Tags))
	tags = append(tags, note.Tags...)
	return SeedFromPostResponse{
		PostID:           note.ID,
		PostContent:      note.Content,
		PostAuthorPubkey: note.Author.Node.Pubkey,
		PostTimestamp:    note.Timestamp.Unix(),
		Tags:             tags,
	}, nil
}

// handleMute sets the article's two node-local switches (ADR 0034):
// muteRevisions suppresses wiki.revised for it, hideAttachments drops
// its teaser from post context lists this node renders. Never
// federated, never a social signal — the same privacy rule the
// personal mute set carries. A pure preference write: no event is
// signed, nothing is published, and the row is the whole state.
func (w *Wiki) handleMute(ctx context.Context, req MuteRequest) (MuteResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return MuteResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	mute := repository.WikiMute{
		AuthorPubkey:    req.AuthorPubkey,
		DTag:            req.DTag,
		MuteRevisions:   req.MuteRevisions,
		HideAttachments: req.HideAttachments,
	}
	if err := w.wiki.SaveMute(ctx, mute); err != nil {
		return MuteResponse{}, err
	}
	return MuteResponse{Mute: mute}, nil
}

// handleUnmute clears both switches at once — the delete, not the
// all-false upsert, so the mutes list keeps only articles with some
// switch still set.
func (w *Wiki) handleUnmute(ctx context.Context, req UnmuteRequest) (UnmuteResponse, error) {
	if req.AuthorPubkey == "" || req.DTag == "" {
		return UnmuteResponse{}, fmt.Errorf("wiki: authorPubkey and dTag are both required")
	}
	if err := w.wiki.DeleteMute(ctx, req.AuthorPubkey, req.DTag); err != nil {
		return UnmuteResponse{}, err
	}
	return UnmuteResponse{Muted: false}, nil
}

// handleMutes lists every muted article with both switches.
func (w *Wiki) handleMutes(ctx context.Context, _ MutesRequest) (MutesResponse, error) {
	mutes, err := w.wiki.ListMutes(ctx)
	if err != nil {
		return MutesResponse{}, err
	}
	return MutesResponse{Mutes: mutes}, nil
}

// emissionAllowed is flood-control ticket 01's shared gate for every
// subscription below: rehydrates the trust graph (the module's own
// per-call cold-path rule, same as the DAG/resolve reads) and checks
// the sender against the social-signal budget. A nil wotStore or
// limiter never blocks — the same "cannot tell" posture every optional
// dependency in this module takes, not a silent allow-everyone bug.
func (w *Wiki) emissionAllowed(ctx context.Context, pubkey string, kind int) (bool, error) {
	if w.emission == nil || w.wotStore == nil {
		return true, nil
	}
	engine, err := wot.Rehydrate(ctx, w.wotStore)
	if err != nil {
		return false, fmt.Errorf("wiki: rehydrate trust graph: %w", err)
	}
	score, _, known := engine.GetOpinion("", pubkey)
	return w.emission.Allow(pubkey, kind, network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal), nil
}

// Subscriptions ingests every kind:8818 revision and kind:8819 merge
// request this node's engine sees — its own (echoed back, redundantly
// with the handlers' own save, which SaveRevision/SaveMergeRequest's
// insert-or-ignore makes harmless) and everyone else's.
//
// Every subscription below is volume-gated on the emitter side
// (flood-control ticket 01, emissionAllowed): an unknown-trust sender's
// revisions/merge-requests/responses/endorsements/resolutions are
// capped per EmissionWindow before they're ever stored — the fix for
// what used to be this module's own unbounded, unpaginated ingestion.
func (w *Wiki) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "wiki-revisions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRevision}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if ok, err := w.emissionAllowed(ctx, evt.PubKey, evt.Kind); err != nil {
					return err
				} else if !ok {
					return nil
				}
				return ingestRevision(ctx, evt)
			},
		},
		{
			Name: "wiki-merge-requests",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindMergeRequest}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if ok, err := w.emissionAllowed(ctx, evt.PubKey, evt.Kind); err != nil {
					return err
				} else if !ok {
					return nil
				}
				return ingestMergeRequest(ctx, evt)
			},
		},
		{
			// Merge responses are latest-per-(merge request, responder):
			// the UpsertWikiMergeResponse guard ignores a stale replay,
			// so ingestion needs no ordering of its own. Any responder's
			// well-formed kind:8824 is stored — the read side (the inbox)
			// only ever asks for the target author's verdict, so a
			// third-party response is recorded but never rendered as
			// authoritative. A response naming a merge request this node
			// doesn't hold is still stored (backfill ordering, the same
			// reasoning as endorsements).
			Name: "wiki-merge-responses",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindMergeResponse}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if ok, err := w.emissionAllowed(ctx, evt.PubKey, evt.Kind); err != nil {
					return err
				} else if !ok {
					return nil
				}
				r := mergeResponseFromEvent(*evt)
				if r.MergeRequestID == "" || r.ResponderPubkey == "" {
					return nil // no target or no responder, nothing usable
				}
				if err := ctx.Store.Wiki().SaveMergeResponse(ctx, r); err != nil {
					return err
				}
				// The proposal's author wants to hear that their merge
				// request was answered (ticket 32's Notifier surface).
				// A response naming a merge request this node doesn't
				// hold notifies nobody: we can't know the proposer from
				// the response alone, and a fabricated "for" would be a
				// lie. Emissions live in ingest (never the local actor's
				// own write op), so our own response echoes back as an
				// event whose responder is us and whose For is the
				// proposer — if we happen to be the proposer too, the
				// For check below simply doesn't match anyone else.
				if mr, err := ctx.Store.Wiki().GetMergeRequest(ctx, r.MergeRequestID); err == nil && mr.ProposerPubkey != "" {
					if mr.ProposerPubkey == evt.PubKey {
						// Our own response echoed back — the responder
						// already knows their own verdict.
						return nil
					}
					return ctx.Notify.Notify(ctx, module.Notification{
						Type: "merge.response.received",
						For:  mr.ProposerPubkey,
						Payload: struct {
							MergeRequestID string `json:"mergeRequestId"`
							Verdict        string `json:"verdict"`
						}{MergeRequestID: r.MergeRequestID, Verdict: r.Verdict},
					})
				}
				return nil
			},
		},
		{
			// Endorsements are latest-per-(revision, labeler): the
			// UpsertWikiEndorsement guard ignores a stale replay of an
			// older verdict, so ingestion needs no ordering of its own —
			// and a first-seen verdict the local node has no revision
			// for yet is still stored (like a saved library article:
			// counts only ever render on revisions this node has, via
			// the DAG).
			Name: "wiki-endorsements",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindEndorsement}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if ok, err := w.emissionAllowed(ctx, evt.PubKey, evt.Kind); err != nil {
					return err
				} else if !ok {
					return nil
				}
				e := endorsementFromEvent(*evt)
				if e.RevisionID == "" || e.LabelerPubkey == "" {
					return nil // no target or no labeler, nothing usable
				}
				if err := ctx.Store.Wiki().SaveEndorsement(ctx, e); err != nil {
					return err
				}
				if evt.PubKey == ctx.Identity.Pubkey() {
					return nil // own endorsement, already accrued by handleEndorse
				}
				if ctx.Store.WoT() == nil {
					return nil
				}
				engine, err := wot.Rehydrate(ctx, ctx.Store.WoT())
				if err != nil {
					return err
				}
				// Discounting is community.go's community-check-votes
				// shape, ported: a stranger contributes exactly nothing
				// and a barely trusted endorser's record lands
				// proportionally thin — no explicit floor, the engine's
				// own mass prune drops whatever stays below real mass. A
				// pure-distrust endorser is dropped outright: no skill
				// row, no accrual.
				p, u, found := engine.GetOpinion("", evt.PubKey)
				if !found {
					return nil
				}
				bT := p - wot.BaseRate*u
				delta := wot.DiscountOpinion(bT, 1-u-bT, u, wikiEditingEvidenceFor(e.Verdict))
				if delta.Mass() == 0 {
					return nil
				}
				return w.applyEndorsementAccrual(ctx, *evt, delta)
			},
		},
		{
			// Resolutions are latest-per-(resolver, article) with the
			// change guard on the write: a stale replay — same revision,
			// or older than what is stored — is a no-op, so ingestion
			// needs no ordering of its own. A resolution naming a
			// revision this node doesn't hold yet is still stored (the
			// same backfill ordering as endorsements); the DAG renders
			// only what it holds revisions for.
			Name: "wiki-resolutions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindResolution}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if ok, err := w.emissionAllowed(ctx, evt.PubKey, evt.Kind); err != nil {
					return err
				} else if !ok {
					return nil
				}
				res := resolutionFromEvent(*evt)
				if res.RevisionID == "" || res.AuthorPubkey == "" || res.DTag == "" {
					return nil // no revision or no article, nothing usable
				}
				return ctx.Store.Wiki().SaveResolution(ctx, res)
			},
		},
	}
}

func ingestRevision(ctx module.Context, evt *nostr.Event) error {
	rev := revisionFromEvent(*evt)
	if rev.DTag == "" {
		return nil // no article identity, nothing usable to record
	}
	if err := ctx.Store.Wiki().SaveRevision(ctx, rev); err != nil {
		if repository.IsRetainSkip(err) {
			return nil
		}
		return err
	}
	// wiki.revised (ADR 0034): the local user hears about a revision of
	// an article they hold a stake in — saved it, authored or proposed
	// on it, commented on it, or attached it to a post. Endorsement
	// deliberately does not subscribe (an upvote is not a
	// relationship). Our own publish echoes back with us as the
	// signer, and the author already knows their own revision.
	if evt.PubKey == ctx.Identity.Pubkey() {
		return nil
	}
	stake, err := ctx.Store.Wiki().HasArticleStake(ctx, ctx.Identity.Pubkey(), rev.AuthorPubkey, rev.DTag)
	if err != nil {
		return err
	}
	if !stake {
		return nil
	}
	// The muteRevisions switch (ADR 0034): a stakeholder who asked not
	// to hear about this article anymore stays a stakeholder — the
	// switch only quiets the notification, it never unmakes the stake.
	if mute, err := ctx.Store.Wiki().GetMute(ctx, rev.AuthorPubkey, rev.DTag); err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return err
		}
	} else if mute.MuteRevisions {
		return nil
	}
	return ctx.Notify.Notify(ctx, module.Notification{
		Type: "wiki.revised",
		For:  ctx.Identity.Pubkey(),
		Payload: struct {
			AuthorPubkey string `json:"authorPubkey"`
			DTag         string `json:"dTag"`
			RevisionID   string `json:"revisionId"`
			Title        string `json:"title"`
		}{AuthorPubkey: rev.AuthorPubkey, DTag: rev.DTag, RevisionID: rev.ID, Title: rev.Title},
	})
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
		if err := ctx.Store.Wiki().SaveMergeRequest(ctx, mr); err != nil {
			return err
		}
		// The target author is the one who can act on a proposal (ticket
		// 32's Notifier surface). Our own proposals echo back with us as
		// the signer, so the self-check keeps the originator from
		// notifying themselves.
		if mr.TargetAuthorPubkey == evt.PubKey {
			return nil
		}
		return ctx.Notify.Notify(ctx, module.Notification{
			Type: "merge.request.received",
			For:  mr.TargetAuthorPubkey,
			Payload: struct {
				MergeRequestID string `json:"mergeRequestId"`
				ProposerPubkey string `json:"proposerPubkey"`
				TargetDTag     string `json:"targetDTag"`
			}{MergeRequestID: mr.ID, ProposerPubkey: mr.ProposerPubkey, TargetDTag: mr.TargetDTag},
		})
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

	lineage, err := readAllRevisions(ctx, wiki, proposed.AuthorPubkey, proposed.DTag)
	if err != nil {
		return err
	}
	if len(lineage) == 0 || lineage[0].ForkOf != baseRevisionID {
		return fmt.Errorf("%w: (%s, %s) does not descend from base revision %q",
			errMergeProposedNotDescendedFromBase, proposed.AuthorPubkey, proposed.DTag, baseRevisionID)
	}
	return nil
}

// wireEndorsement is a kind:8820 event's content payload.
type wireEndorsement struct {
	Verdict   string `json:"verdict"`
	Reason    string `json:"reason"`
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
}

func validEndorsementScope(startLine, endLine int) bool {
	if startLine == 0 || endLine == 0 {
		return startLine == 0 && endLine == 0
	}
	return startLine > 0 && startLine <= endLine
}

// endorsementFromEvent builds the local storage representation of a
// signed kind:8820 event — the endorsement twin of revisionFromEvent,
// shared by handleEndorse (this node's own) and Subscriptions' Handle
// (everyone else's) so the two paths can never drift apart on how a
// field is derived. A verdict outside {endorse, debunk} yields a record
// with an empty RevisionID, which the subscription's Handle treats as
// nothing-to-record and the handler never produces.
func endorsementFromEvent(evt nostr.Event) repository.WikiEndorsement {
	e := repository.WikiEndorsement{
		RevisionID:    "",
		LabelerPubkey: evt.PubKey,
		CreatedAt:     int64(evt.CreatedAt),
	}
	var target string
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			target = tag[1] // last e tag wins, revisionFromEvent's rule
		}
	}
	var wire wireEndorsement
	if err := json.Unmarshal([]byte(evt.Content), &wire); err != nil {
		return e
	}
	if target == "" || (wire.Verdict != "endorse" && wire.Verdict != "debunk") || !validEndorsementScope(wire.StartLine, wire.EndLine) {
		return e
	}
	e.RevisionID, e.Verdict, e.Reason = target, wire.Verdict, wire.Reason
	e.StartLine, e.EndLine = wire.StartLine, wire.EndLine
	return e
}

// resolutionFromEvent builds the local storage representation of a signed
// kind:8822 event. Last-occurrence-wins on every tag, revisionFromEvent's
// rule. A record missing its revision, author, or article is treated by
// the subscription's Handle as nothing-to-record; the handler never
// produces one.
func resolutionFromEvent(evt nostr.Event) repository.WikiResolution {
	res := repository.WikiResolution{
		ResolverPubkey: evt.PubKey,
		ResolvedAt:     int64(evt.CreatedAt),
	}
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			res.RevisionID = tag[1]
		case "p":
			res.AuthorPubkey = tag[1]
		case "d":
			res.DTag = tag[1]
		}
	}
	return res
}

// revisionFromEvent builds the local storage representation of a signed
// kind:8818 event. Resolved via a full loop rather than nostr.Tags.Find,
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

// mergeResponseFromEvent builds the local storage representation of a
// signed kind:8824 event — shared by handleRespondMerge and Subscriptions'
// Handle, the same reasoning revisionFromEvent carries. A verdict outside
// {accept, reject} yields a record with an empty MergeRequestID, which the
// subscription's Handle treats as nothing-to-record and the handler never
// produces. The e tag names the merge request (last one wins, the same
// rule revisionFromEvent applies to d tags).
func mergeResponseFromEvent(evt nostr.Event) repository.WikiMergeResponse {
	r := repository.WikiMergeResponse{
		MergeRequestID:  "",
		ResponderPubkey: evt.PubKey,
		CreatedAt:       int64(evt.CreatedAt),
	}
	var target string
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "e" {
			target = tag[1]
		}
	}
	if target == "" || (evt.Content != "accept" && evt.Content != "reject") {
		return r
	}
	r.MergeRequestID, r.Verdict = target, evt.Content
	return r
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

// queryTag reduces a free-text search query to the single lowercase
// alnum word most likely to be a tag: the longest word of at least four
// letters, lowercased. A query with no such word (empty, or all short
// stopwords) yields "" and no routing happens — search then answers from
// local storage exactly as it did before ticket 20.
func queryTag(query string) string {
	best := ""
	for _, word := range strings.Fields(strings.ToLower(query)) {
		word = strings.Trim(word, ".,!?;:'\"()[]")
		if len(word) < 4 {
			continue
		}
		if !isAlnumWord(word) {
			continue
		}
		if len(word) > len(best) {
			best = word
		}
	}
	return best
}

// normalizeTag applies the "basic normalization" ADR 0010 sanctions —
// trim + lowercase — and nothing more, the same rule post.go's own
// normalizeTag applies (duplicated rather than shared: each module owns
// this tiny piece, avoiding a cross-module dependency for three lines).
func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// isAlnumWord reports whether s is entirely ASCII letters/digits — a
// naive "could plausibly be a tag" filter, keeping punctuation-heavy or
// non-ASCII fragments out of tag routing.
func isAlnumWord(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// consultedRelayIDs lists the discovered relays adopted for tag, capped
// the same way post's feed routing caps them, most-trusted first.
func (w *Wiki) consultedRelayIDs(tag string) []string {
	// An explicit empty slice, not nil — the wire shape must always be a
	// JSON array; see the post module's own consultedRelayIDs.
	out := []string{}
	if w.view == nil {
		return out
	}
	for _, r := range w.view.DiscoveredRelaysByTag(tag, maxConsultedRelays) {
		out = append(out, r.ID)
	}
	return out
}

// discoveredTags enumerates the node's discovered-relay tags, sorted —
// the fallback order trending consults them in.
func (w *Wiki) discoveredTags() []string {
	if w.view == nil {
		return nil
	}
	return w.view.DiscoveredRelayTags()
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
