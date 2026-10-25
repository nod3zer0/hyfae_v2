// Package moderation implements trust-weighted flagging (ticket 14,
// then wayfinder ticket 02's vote tally): one flagging mechanism on
// kind:1985 NIP-32 labels (built and parsed by pkg/v3/labels, the
// extraction the ticket decided), weighted by whoever's doing the
// flagging the same way any other trust signal is — flags from people
// you trust affect what you see, flags from strangers don't.
//
// The tally is weighted, not counted. A labeler at or above
// flagThreshold applies a label outright (the pre-ticket-02 behavior);
// below it, labels accumulate per (post, value) with weight, and the
// accumulated tally decides the tier: applied (at/above
// flagThreshold), prompt (at/above promptThreshold — the middle tier,
// rendered as the agree/disagree question with the flag count), or
// invisible. Weight is the flagger's overall WoT trust plus their
// accrued flagging-trust (this node's own and its trusted friends'
// agree/disagree votes on their past flags, the distributed
// collaborative scoring the ticket decided), plus benefit of the doubt:
// unscored people inside the follow graph get a small nonzero weight
// scaled by graph distance (closer = heavier — a lone friend-of-friend
// flag never applies a label, three of them reach the prompt tier).
//
// The personal mute set (block-and-report ticket 01, mute.go) rides
// this module: moderation.mute/unmute/mutes ops over a
// local-authoritative blocked_people table, mirrored to the wire as a
// NIP-51 kind:10000 replaceable list for backup and portability — a
// mute is this device's reading choice (the spec's whole framing),
// never a wire-visible verdict about the muted person.
//
// Votes are published kind:8805 events, never device-local: agreeing
// casts a signed vote that applies the label for the voter AND raises
// the flagger's flagging-trust; disagreeing lowers both — which is
// also the undo semantics, distributed rather than client-local (the
// ticket's explicit decision, overriding the both-ways draft).
//
// Effects are value-based (the extensible base set): spam and nsfw
// hide the post from the trusting viewer's feed (reach decay — the
// stakeholder promotion of ticket 02's hide-behind-reveal pair to the
// engine itself, ADR 0030), cw-* warnings keep it visible but blurred,
// off-topic/<tag> detaches the tag from the post at read time (the post
// leaves that tag's feed — the strongest effect, it edits what the tag
// is). The post module consumes all three through the FeedEffects
// sibling seam, so every verdict is per-viewer, weighted, and computed
// once per read. Unknown values stay badges. Poster self-labels are
// allowed for own-content values (nsfw, spoiler, ...), never
// off-topic. A settings kill-switch (moderation.effects) turns the
// acting effects off, leaving badges only.
//
// There is deliberately no separate track for "illegal" content with
// special handling, and no "report to operator" path: relay operators
// are not moderators here (ADR 0022). A flag only ever filters or
// collapses content in a viewer's own feed; nothing in this package
// deletes a post, and no mechanism anywhere makes a removal apply
// network-wide — a permanent architectural boundary, not a scope
// decision. The intended real enforcement is a user choosing to reduce
// their own trust in someone acting badly, which the friend-flags
// surface exists to prompt.
package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Moderation{})
}

// KindLabel is NIP-32's label kind — shared, like all NIP-32 usage,
// with any other label consumer, disambiguated by the L namespace tag.
// Deliberately reused rather than a custom kind (ADR 0011's
// reuse-by-default): a flag is a label, and standard clients can render
// it as one. Alias of labels.Kind now that the construction lives there.
const KindLabel = labels.Kind

// KindVote is the flag-vote kind (wayfinder ticket 02): a published
// agree/disagree verdict on one flagger's label, the distributed
// collaborative-scoring half of the vote tally. 8805 continues rating's
// 8801-8804 local-signal family — a vote is this node's own trust
// signal, never a network-wide moderation act.
const KindVote = 8805

// The three namespaces a flag carries (the mechanism-level severity,
// ADR 0022 as amended): a warning, a neutral note, or a positive
// signal. Exactly these three — the namespace is a closed set, unlike
// the values under it. Aliases of the labels package's constants, kept
// so existing call sites and tests read moderation.Namespace*.
const (
	NamespaceUGC          = labels.NamespaceUGC
	NamespaceAnnotation   = labels.NamespaceAnnotation
	NamespaceAppreciation = labels.NamespaceAppreciation
)

func validNamespace(ns string) bool {
	return labels.ValidNamespace(ns)
}

// flagThreshold is the trust score at and above which a labeler's flag
// counts as trusted for this node's reads: the same 0.1 the WoT engine
// itself uses to prune negligible edges (wot.DefaultConfig's Threshold),
// so a flag from someone the engine already considers noise is noise
// here too. A single flag at or above it applies a label outright — the
// pre-ticket-02 rule, preserved.
const flagThreshold = 0.1

// promptThreshold is the weighted-tally floor of the middle tier: a
// (post, value) tally below flagThreshold but at or above this surfaces
// as the interactive agree/disagree prompt. Sits between one
// friend-of-friend flag (graphDistanceWeight/2 = 0.015, invisible) and
// three of them (0.045, prompted) — the two anchors the ticket's
// benefit-of-the-doubt decision names.
const promptThreshold = 0.03

// graphDistanceWeight is the benefit-of-the-doubt weight a wholly
// unscored flagger inside the follow graph contributes per flag,
// divided by their graph distance (1 = direct follow, 2 =
// friend-of-friend). One direct follow's lone flag (0.03) reaches the
// prompt tier; one friend-of-friend's (0.015) stays invisible; three
// friend-of-friends (0.045) prompt.
const graphDistanceWeight = 0.03

// voteTrustStep is how far one agree/disagree vote moves the flagger's
// accrued flagging-trust, clamped to [0, 1]. A flagger starts unscored
// (0, pruned by the WoT engine's own threshold rule); two agrees put
// them at 0.4, past flagThreshold on the accrual axis alone.
const voteTrustStep = 0.2

// voteSkillStep is how far one cast vote accrues to the VOTER's own
// judgment-skill axes: voting is practice and practice earns — the
// "everyone who votes accrues judgment skill, skill and not
// reputation" rule made arithmetical (ADR 0030). Positive-only, always
// agree or disagree alike: a wrong call costs nothing but the missing
// upside, so dissent is never punished twice, and the penalty side of
// a verdict stays where it belongs — on the flagger's score.
const voteSkillStep = 0.1

// domainBlendWeight is how much the post-tag domain axis counts when
// the tally blends a flagger's general weight with their topical
// position (wot.Blend's shrinkage weight — softer than the value
// axis's 0.7 on purpose: a post's primary tag is one coarse signal
// about which domain a flag exercised judgment in, so it discounts the
// general figure rather than overwriting it).
const domainBlendWeight = 0.5

// foreignVoteScale scales a foreign voter's word on this node's
// accrual of the flagger's trust. The existing gate decides whether
// the vote counts at all (a voter below flagThreshold is noise,
// discarded); this decides how far a counted vote moves the needle —
// a barely-trusted friend's verdict lands half a step, a fully
// trusted one's the whole step. A stranger's consensus never outranks
// the node's own reading of the flagger.
func foreignVoteScale(voterTrust float64) float64 {
	if voterTrust > 1 {
		voterTrust = 1
	}
	if voterTrust < 0 {
		voterTrust = 0
	}
	return 0.5 + voterTrust/2
}

// The flagging-trust axes, persisted in the WoT self vector under
// reserved tags so no schema migration is needed (the ticket's minimal
// viable schema, extended by the domain leg): per (viewer, flagger),
// per (viewer, flagger, value), and per (viewer, flagger, post tag).
// trustTag scores a flagger's judgment overall; valueTrustFmt scores
// their judgment on one label value specifically; tagAxisFmt scores it
// in one topical domain — "wrong about spiders, sharp about politics"
// is representable, which is the whole point of per-domain distrust
// (ADR 0030). All are local — every node accrues its own view from the
// votes it sees.
const (
	trustTag      = "flag"
	valueTrustFmt = "flag:%s"
	tagAxisFmt    = "flag:tag/%s"
)

// tagAxis names one topical domain's judgment axis, spelled from the
// moderated post's primary tag. The "tag/" segment keeps it disjoint
// from the value axes: flag:spam scores judgment about spam,
// flag:tag/spam scores judgment inside the spam topic.
func tagAxis(tag string) string { return fmt.Sprintf(tagAxisFmt, tag) }

// effectsSetting is the settings key holding the kill-switch JSON
// ({"enabled":true} by default). When disabled, the acting effects
// (detach) stop applying and the wire reports applied labels with
// EffectsEnabled=false so the frontend keeps to badges only.
const effectsSetting = "moderation.effects"

// offTopicPrefix is the value encoding of the strongest effect: an
// "off-topic/<tag>" label detaches <tag> from the labelled post at read
// time — the post leaves that tag's feed. The tag rides in the value
// rather than a new table column because the ticket decided against
// widening the label table; the value stays open vocabulary and this is
// one structured spelling under it.
const offTopicPrefix = "off-topic/"

// The effect kinds FeedEffects decides per post, for the viewer asking.
// hidden drops the post from that viewer's feed outright (the author's
// reach decays in this one viewer's eyes — per-viewer, never
// network-wide, ADR 0022's boundary intact); blurred keeps it in the
// list flagged for warning rendering; detached tags never reach the
// feed's tag filters; badge is the no-action rest state the wire
// already carries via postLabels.
const (
	EffectHide   = "hide"
	EffectBlur   = "blur"
	EffectDetach = "detach"
	EffectBadge  = "badge"
)

// effectFor is the value→effect base set (ticket 02's resolved table,
// promoted into the engine), keyed on the label VALUE alone and not on
// an enumerated vocabulary: ADR 0022's namespaces sort severity, not
// meaning, and the frontend's local table already reads values this
// way — the same value carries the same effect whichever namespace it
// arrives under. spam and nsfw hide, off-topic/<tag> detaches, cw-*
// blurs, and the family grows with tomorrow's coinages; everything
// else — well-sourced, spoiler, unknown values — badges. nsfw hides
// rather than blurs per the stakeholder's ticket-02 review (the
// frontend's local table still blurs it; ADR 0030 records the pending
// convergence — while both exist, the feed's hide subsumes the
// client's blur).
func effectFor(value string) string {
	switch {
	case strings.HasPrefix(value, offTopicPrefix):
		return EffectDetach
	case value == "spam", value == "nsfw":
		return EffectHide
	case strings.HasPrefix(value, "cw-"):
		return EffectBlur
	default:
		return EffectBadge
	}
}

// Moderation is the module. All state is captured once, at Provision,
// from module.Context — nothing here is constructed or resolved on its
// own.
type Moderation struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	friend   repository.FriendshipRepository
	wotStore repository.WoTRepository
	// wiki backs the revision-rooted half of the flag lookup (ui-rework
	// ticket 09's whole-article labels): a wiki revision lives in the
	// wiki store, never in notes, so a flag against it must be resolved
	// there or the op fails "post not found" on a perfectly real target.
	// Nil in an engine that provisions moderation without the wiki
	// module; revision-rooted flags then fail the same way they did
	// before the bridge existed.
	wiki repository.WikiRepository
	// follows backs the benefit-of-the-doubt term: unscored flaggers
	// inside the follow graph still carry small weight, and graph
	// distance needs the edges. Nil in an engine without the follow
	// module's edges; those flaggers then weight at their WoT score alone.
	follows repository.FollowRepository
	// settings backs the effects kill-switch.
	settings repository.SettingsRepository
	// muteMu serializes the mute op's read-merge-commit (its own
	// field rather than a package var so tests never share it):
	// two concurrent mutes would both read the same baseline set
	// and the second's edition would silently drop the first's
	// target (follow.mu's own reasoning, one replaceable list
	// over).
	muteMu sync.Mutex
	// mutes backs the personal mute set (block-and-report ticket 01):
	// the local-authoritative hide-this-person list whose wire mirror
	// is the kind:10000 replaceable edition (mute.go).
	mutes repository.MuteRepository
	// now stamps the mute list's commits (follow's module clock): the
	// ReplaceAll version and the wire edition's created_at both read
	// it once, at commit time, never at send time.
	now  func() time.Time
	self string
	// trust is rating's live-write seam (see trustSharer): flagging-
	// trust accrual routes through it so a vote's trust movement
	// reaches the wire the way a rating's does, instead of sitting
	// unrouted in the store. Nil in an engine without rating — the
	// pre-seam direct write then applies, and accrual still works,
	// it just travels with whatever broadcast comes next.
	trust trustSharer
}

// trustSharer is rating's exported cross-module write path (its
// ApplyTaggedTrust — the ApplyLocalTrust pattern, widened to carry the
// axis): a self-vector row written through it lands in rating's live
// engine, the store, and the debounced whole-vector trust share.
// Resolved as a sibling, asserted to this local interface, so
// moderation never imports rating's package (post's labelDetacher and
// aliasQuerier seams' pattern).
type trustSharer interface {
	ApplyTaggedTrust(ctx context.Context, tag, target string, score float64) error
}

func (*Moderation) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "moderation",
		New: func() module.Module { return &Moderation{} },
	}
}

var (
	_ module.Provisioner = (*Moderation)(nil)
	_ module.Validator   = (*Moderation)(nil)
	_ module.Handler     = (*Moderation)(nil)
	_ module.Subscriber  = (*Moderation)(nil)
)

// wikiKindRevision mirrors wiki.KindRevision (8818) — see the field
// comment on Moderation.wiki for why this is a constant here rather
// than an import.
const wikiKindRevision = 8818

func (m *Moderation) Provision(ctx module.Context) error {
	m.publish = ctx.Publish
	m.notes, m.friend, m.wotStore, m.wiki, m.follows, m.settings = nil, nil, nil, nil, nil, nil
	m.mutes = nil
	if ctx.Store != nil {
		m.notes = ctx.Store.Notes()
		m.friend = ctx.Store.Friendship()
		m.wotStore = ctx.Store.WoT()
		m.wiki = ctx.Store.Wiki()
		m.follows = ctx.Store.Follows()
		m.settings = ctx.Store.Settings()
		m.mutes = ctx.Store.Mutes()
	}
	m.now = ctx.Now // never nil: NewContext defaults time.Now
	m.identity = ctx.Identity
	m.self = ""
	if ctx.Identity != nil {
		m.self = ctx.Identity.Pubkey()
	}
	// The live-seam sibling, resolved the way post resolves rating's
	// aliasQuerier: optional-by-design, asserted to the local
	// interface, never an import of rating's package.
	m.trust = nil
	if anyMod, err := ctx.Module("rating"); err == nil {
		if t, ok := anyMod.(trustSharer); ok {
			m.trust = t
		}
	}
	return nil
}

// Validate rejects a configuration that could never actually flag a
// post, before any module's background work begins.
func (m *Moderation) Validate() error {
	if m.self == "" {
		return fmt.Errorf("moderation: no identity configured")
	}
	if m.notes == nil {
		return fmt.Errorf("moderation: no store configured")
	}
	if m.publish == nil {
		return fmt.Errorf("moderation: no publisher configured")
	}
	return nil
}

// FlagRequest labels one post (ticket 14). Namespace is exactly one of
// "ugc", "annotation", "appreciation" (the severity); Value is
// open-vocabulary — any string is valid under a known namespace, with
// the documented starter set (spam, cw-violence, well-sourced, ...) as
// the interoperable core. Reason is optional prose.
type FlagRequest struct {
	PostID string `json:"postId"`
	// Namespace is "ugc", "annotation", or "appreciation".
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
}

// FlagResponse echoes the persisted label and whether it reached the
// wire — the standard successful-but-unpublished result every write op
// here carries when the network send fails.
type FlagResponse struct {
	Label     repository.PostLabel `json:"label"`
	Published bool                 `json:"published"`
}

// PostLabelsRequest asks how this node should see one post's labels:
// which count for this viewer (trusted) and which don't (untrusted),
// plus the weighted tally's tier classification per (namespace, value).
type PostLabelsRequest struct {
	PostID string `json:"postId"`
}

// TrustedLabel is one label as this viewer sees it: the label itself
// plus the flagger's trust score that decided which side of the line it
// lands on (0 for a stranger — never negative, trust is not blame).
type TrustedLabel struct {
	repository.PostLabel
	// FlaggerTrust is this node's overall trust in the labeler at read
	// time, 0 when unrated.
	FlaggerTrust float64 `json:"flaggerTrust"`
	// Weight is the flagger's full label weight this read computed: the
	// overall trust, the accrued flagging-trust axes, and the follow
	// graph's benefit of the doubt. The raw material behind the tally.
	Weight float64 `json:"weight"`
}

// AppliedLabel is one (namespace, value) tally as this viewer sees it:
// every labeler currently carrying that value on this post, summed by
// full weight, classified into a tier. The render tiers (wayfinder
// ticket 02): applied labels act (blur, hide, detach, badge); prompt
// labels surface the agree/disagree question with the flag count; a
// tally below promptThreshold is invisible and never appears here.
type AppliedLabel struct {
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	// Tally is the sum of every carrier's weight.
	Tally float64 `json:"tally"`
	// FlagCount is how many labelers currently carry this value.
	FlagCount int `json:"flagCount"`
	// SelfLabel is true when the post's own author is a carrier — their
	// own-content claim (nsfw, spoiler), weighted at 1 by the
	// self-label rule, never off-topic.
	SelfLabel bool `json:"selfLabel"`
}

// PostLabelsResponse splits one post's labels by whether the viewer
// trusts the labeler (the legacy split the badge row reads) and adds
// the weighted tally's tier classification: which (namespace, value)
// pairs applied, which prompted. Filter-or-collapse decisions consume
// the applied half; which posts get collapsed is the frontend's call —
// the one backend-side exception is DetachedTags, the applied-tier
// off-topic effect that removes a post from that tag's feed at read
// time (and sits behind the effects kill-switch like every acting
// effect).
type PostLabelsResponse struct {
	Trusted   []TrustedLabel `json:"trusted"`
	Untrusted []TrustedLabel `json:"untrusted"`
	Applied   []AppliedLabel `json:"applied"`
	Prompt    []AppliedLabel `json:"prompt"`
	// EffectsEnabled reports the kill-switch: false means the acting
	// effects (blur, hide, detach) must not render — badges only.
	EffectsEnabled bool `json:"effectsEnabled"`
}

// PostLabelsBatchRequest asks for many posts' tier classification in
// ONE call — the report sweep's shape: a caller with a whole ground
// set of posts must not pay the per-call overhead (worst of all the
// trust-graph rehydration) once per post.
type PostLabelsBatchRequest struct {
	PostIDs []string `json:"postIds"`
}

// PostLabelsBatchItem is one post's classification: the applied and
// prompt tiers exactly as postLabels would report them. An unknown
// post id is empty tiers, not an error (the postAuthor two-leg rule:
// neither note nor wiki revision); Err is reserved for a store-level
// read failure on that one post — one bad post never fails the batch.
type PostLabelsBatchItem struct {
	PostID  string         `json:"postId"`
	Applied []AppliedLabel `json:"applied"`
	Prompt  []AppliedLabel `json:"prompt"`
	Err     string         `json:"err,omitempty"`
}

// PostLabelsBatchResponse carries one item per requested post, in
// request order.
type PostLabelsBatchResponse struct {
	Posts []PostLabelsBatchItem `json:"posts"`
}

// FriendFlagsRequest asks which direct friends have been flagged by
// people this node trusts — the surface that prompts the user's own
// trust decision (ADR 0022: enforcement is personal responsibility).
type FriendFlagsRequest struct{}

// FriendFlag is one trusted flag against one direct friend's post.
type FriendFlag struct {
	FriendPubkey string `json:"friendPubkey"`
	// LabelerPubkey is who flagged — a person this node trusts, whose
	// flag the user is being prompted to act on.
	LabelerPubkey string               `json:"labelerPubkey"`
	Label         repository.PostLabel `json:"label"`
}

// FriendFlagsResponse lists every current flag on a direct friend's
// posts by labelers this node trusts.
type FriendFlagsResponse struct {
	Flags []FriendFlag `json:"flags"`
}

// VoteRequest is the middle tier's answer: the viewer's agree or
// disagree on one flagger's label (wayfinder ticket 02). Agreeing casts
// a signed vote that applies the label for the voter and raises the
// flagger's flagging-trust (overall and for this value); disagreeing
// lowers both — the distributed undo, never a client-local dismissal.
type VoteRequest struct {
	PostID  string `json:"postId"`
	Labeler string `json:"labeler"`
	// Namespace and Value name the label being voted on: the flagger's
	// current label this tally classified.
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Agree     bool   `json:"agree"`
}

// VoteResponse echoes the vote's wire fate and the flagger's accrued
// flagging-trust after the adjustment.
type VoteResponse struct {
	Published    bool    `json:"published"`
	FlaggerTrust float64 `json:"flaggerTrust"`
}

// EffectsRequest reads the kill-switch.
type EffectsRequest struct{}

// EffectsResponse reports whether the acting effects (blur, hide,
// detach) apply. Badge rendering is never switched off — a label a
// viewer trusted always stays visible as a badge.
type EffectsResponse struct {
	Enabled bool `json:"enabled"`
}

// SetEffectsRequest writes the kill-switch.
type SetEffectsRequest struct {
	Enabled bool `json:"enabled"`
}

func (m *Moderation) Operations() []module.Operation {
	return []module.Operation{
		module.Op("flag", m.handleFlag),
		module.Op("postLabels", m.handlePostLabels),
		module.Op("postLabelsBatch", m.handlePostLabelsBatch),
		module.Op("friendFlags", m.handleFriendFlags),
		module.Op("vote", m.handleVote),
		module.Op("getEffects", m.handleGetEffects),
		module.Op("setEffects", m.handleSetEffects),
		module.Op("mute", m.handleMute),
		module.Op("unmute", m.handleUnmute),
		module.Op("mutes", m.handleMutes),
		module.Op("flagPerson", m.handleFlagPerson),
		module.Op("personFlags", m.handlePersonFlags),
	}
}

// handleFlag signs and publishes a kind:1985 NIP-32 label — one
// flagging mechanism, never a local-only action, never a removal. The
// event is built by labels.Build (the extracted shared construction),
// so the wire shape can never drift from what labels.Parse reads back.
//
// Poster self-labels are allowed for own-content values (nsfw, spoiler,
// the cw-* starter set) and rejected for off-topic — the author
// untagging their own post is the off-topic mechanism for their own
// content, so an author's off-topic flag is meaningless, not merely
// untrusted.
func (m *Moderation) handleFlag(ctx context.Context, req FlagRequest) (FlagResponse, error) {
	if req.PostID == "" {
		return FlagResponse{}, fmt.Errorf("moderation: postId is required")
	}
	if !validNamespace(req.Namespace) {
		return FlagResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Value == "" {
		return FlagResponse{}, fmt.Errorf("moderation: value is required (open vocabulary: any string is valid)")
	}
	if err := m.rootExists(ctx, req.PostID); err != nil {
		return FlagResponse{}, err
	}
	if err := m.checkSelfLabel(ctx, req); err != nil {
		return FlagResponse{}, err
	}

	evt := labels.Build(m.self, req.PostID, req.Namespace, req.Value, req.Reason, time.Now())
	if err := m.identity.Sign(&evt); err != nil {
		return FlagResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}

	label := labelFromEvent(labels.Parse(evt))
	if err := m.notes.SaveLabel(ctx, label); err != nil {
		return FlagResponse{}, fmt.Errorf("moderation: save label: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return FlagResponse{Label: label, Published: false}, nil
	}
	return FlagResponse{Label: label, Published: true}, nil
}

// checkSelfLabel enforces the poster self-label rule: when the flagger
// is the flagged post's own author, only own-content values (nsfw,
// spoiler, the cw-* starter set) are valid — never off-topic (which for
// the author is just an untag they can do directly) and never the
// community-verdict values (spam, illegal): those describe how OTHER
// people judge the content, so an author asserting them about their
// own post is not a warning but a claim nobody made. A self-label from
// anyone else's post is an ordinary flag judged by the tally like any
// other.
func (m *Moderation) checkSelfLabel(ctx context.Context, req FlagRequest) error {
	author, err := m.postAuthor(ctx, req.PostID)
	if err != nil {
		// A genuine store failure (postAuthor resolves notes AND wiki
		// revisions; an id held nowhere comes back as "", nil, the
		// no-author-rule case below). Failing closed here: swallowing
		// the error would silently skip the author exemption on a
		// store outage and admit a flag the rule should have rejected.
		return fmt.Errorf("moderation: self-label check: %w", err)
	}
	if author != m.self {
		return nil
	}
	if isOffTopicValue(req.Value) {
		return fmt.Errorf("moderation: off-topic is not a self-label - untag your own post instead")
	}
	if isCommunityVerdictValue(req.Value) {
		return fmt.Errorf("moderation: %q is a community verdict, not an own-content warning - self-labels are for nsfw, spoiler, and cw-* values", req.Value)
	}
	return nil
}

// isCommunityVerdictValue reports whether value describes how other
// people judge content (the report vocabulary) rather than what the
// content itself is. Self-labels are the author warning about their
// own content; verdicts are earned from flaggers.
func isCommunityVerdictValue(value string) bool {
	return value == "spam" || value == "illegal"
}

// isOffTopicValue reports whether value is the off-topic/<tag> spelling.
func isOffTopicValue(value string) bool {
	return strings.HasPrefix(value, offTopicPrefix)
}

// OffTopicTag splits an off-topic/<tag> value into its tag; ok is false
// for any other value (the plain badge case).
func OffTopicTag(value string) (tag string, ok bool) {
	if !isOffTopicValue(value) {
		return "", false
	}
	tag = strings.TrimPrefix(value, offTopicPrefix)
	if tag == "" {
		return "", false
	}
	return tag, true
}

// postAuthor resolves the author of a note this node holds, empty (with
// no error) when the id is neither a held note nor a held wiki
// revision. The revision leg keeps the self-label rule honest for
// whole-article labels (ui-rework ticket 09): without it, a revision's
// author fell through to "no author rule applies" and could detach-
// label their own revision with off-topic/community-verdict values —
// the exact assertion the note-side guard exists to forbid.
func (m *Moderation) postAuthor(ctx context.Context, postID string) (string, error) {
	n, err := m.notes.Get(ctx, postID)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return "", fmt.Errorf("moderation: look up post %q: %w", postID, err)
		}
		// Not a note; a wiki revision (rootExists' own two-leg rule).
		if m.wiki != nil {
			if rev, err := m.wiki.GetRevision(ctx, postID); err == nil {
				return rev.AuthorPubkey, nil
			} else if !errors.Is(err, repository.ErrNotFound) {
				return "", fmt.Errorf("moderation: look up revision %q: %w", postID, err)
			}
		}
		return "", nil
	}
	return n.Author.Node.Pubkey, nil
}

// rootExists proves the flagged target is real before anything is
// signed: a note first (a post, a comment, anything the notes store
// holds), then — the wiki bridge comment's own resolveRoot inspired — a
// wiki revision by event id, since revisions live in their own store.
// Whole-article labels (ticket 09) flag the revision id the reader is
// viewing; without this half, that flag fails as "post not found" on a
// perfectly real target.
func (m *Moderation) rootExists(ctx context.Context, postID string) error {
	if _, err := m.notes.Get(ctx, postID); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("moderation: look up post %q: %w", postID, err)
	}
	if m.wiki != nil {
		if _, err := m.wiki.GetRevision(ctx, postID); err == nil {
			return nil
		} else if !errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("moderation: look up revision %q: %w", postID, err)
		}
	}
	return fmt.Errorf("moderation: look up post %q: %w", postID, repository.ErrNotFound)
}

// handlePostLabels is the read that makes a flag's effect WoT-weighted:
// each labeler's flag lands on the trusted or untrusted side of the
// line by this node's own overall trust in them, so a stranger's flag
// has no effect on what this viewer sees. Trust comes from a freshly
// rehydrated engine (the topic module's per-read rule): a trust change
// takes effect on the next read, no invalidation plumbing.
//
// On top of the legacy split, the weighted tally (wayfinder ticket 02):
// per (namespace, value), every carrier's full weight — overall WoT
// trust, accrued flagging-trust, and the follow graph's benefit of the
// doubt — sums into a tally classified into tiers. Applied-tier labels
// act (the render side decides how); prompt-tier labels surface the
// agree/disagree question; below that, invisible.
func (m *Moderation) handlePostLabels(ctx context.Context, req PostLabelsRequest) (PostLabelsResponse, error) {
	if req.PostID == "" {
		return PostLabelsResponse{}, fmt.Errorf("moderation: postId is required")
	}
	tallies, trusted, untrusted, err := m.tallyLabels(ctx, req.PostID)
	if err != nil {
		return PostLabelsResponse{}, err
	}
	out := PostLabelsResponse{
		Trusted:        trusted,
		Untrusted:      untrusted,
		Applied:        []AppliedLabel{},
		Prompt:         []AppliedLabel{},
		EffectsEnabled: m.effectsEnabled(ctx),
	}
	for _, row := range tallies {
		if appliesTally(row) {
			out.Applied = append(out.Applied, row.applied)
		} else if row.applied.Tally >= promptThreshold {
			out.Prompt = append(out.Prompt, row.applied)
		}
	}
	return out, nil
}

// handlePostLabelsBatch classifies many posts' labels in one call: the
// trust graph is rehydrated ONCE and reused for every post (the cost
// that made the fame5/fame6 report sweeps time out was the per-post
// rehydration, not the tallying), and a post that fails to read
// carries its Err instead of failing the batch — the caller decides
// whether a missing post matters. The tiers are the same
// postLabels classification; the trusted/untrusted split is omitted
// (a batch consumer wants verdicts, not carrier detail).
func (m *Moderation) handlePostLabelsBatch(ctx context.Context, req PostLabelsBatchRequest) (PostLabelsBatchResponse, error) {
	out := PostLabelsBatchResponse{Posts: make([]PostLabelsBatchItem, 0, len(req.PostIDs))}
	if len(req.PostIDs) == 0 {
		return out, nil
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return PostLabelsBatchResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	for _, id := range req.PostIDs {
		item := PostLabelsBatchItem{PostID: id, Applied: []AppliedLabel{}, Prompt: []AppliedLabel{}}
		tallies, _, _, err := m.tallyLabelsWith(ctx, engine, id)
		if err != nil {
			item.Err = err.Error()
		} else {
			for _, row := range tallies {
				if appliesTally(row) {
					item.Applied = append(item.Applied, row.applied)
				} else if row.applied.Tally >= promptThreshold {
					item.Prompt = append(item.Prompt, row.applied)
				}
			}
		}
		out.Posts = append(out.Posts, item)
	}
	return out, nil
}

// tallyRow accumulates one (namespace, value) pair's weighted vote: the
// tally total, the flag count, the author's self-label marker, and
// whether any carrier cleared flagThreshold on raw trust (the outright
// apply of the preserved pre-ticket-02 rule).
type tallyRow struct {
	applied           AppliedLabel
	anyTrustedCarrier bool
}

// appliesTally is the apply rule — the one decision point every reader
// shares, so the wire and the feed can never disagree about what
// "applied" means: a single trusted carrier applies outright (the
// pre-ticket-02 rule, preserved), else the accumulated weighted vote
// must itself reach flagThreshold. A poster's own-content claim applies
// without trust — the content-warning use is the author marking their
// own work, not a moderation judgment.
func appliesTally(row *tallyRow) bool {
	return row.anyTrustedCarrier || row.applied.Tally >= flagThreshold || row.applied.SelfLabel
}

// tallyLabels is the single weighted-vote pass both readers share —
// handlePostLabels (the wire) and FeedEffects (the feed) classify the
// same tallies, never two passes that could drift. Returns one row per
// (namespace, value) plus the legacy trusted/untrusted label split.
func (m *Moderation) tallyLabels(ctx context.Context, postID string) (map[[2]string]*tallyRow, []TrustedLabel, []TrustedLabel, error) {
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	return m.tallyLabelsWith(ctx, engine, postID)
}

// tallyLabelsWith is tallyLabels over a caller-rehydrated engine — the
// batch read's seam: one Rehydrate per BATCH, not per post (the
// fame5/fame6 report sweep rehydrated the trust graph 210K times and
// timed out measuring verdicts that existed on disk all along).
func (m *Moderation) tallyLabelsWith(ctx context.Context, engine *wot.WoTEngine, postID string) (map[[2]string]*tallyRow, []TrustedLabel, []TrustedLabel, error) {
	rows, err := m.notes.ListLabels(ctx, postID)
	if err != nil {
		return nil, nil, nil, err
	}
	author, err := m.postAuthor(ctx, postID)
	if err != nil {
		return nil, nil, nil, err
	}
	graph := m.followGraph(ctx)
	// The moderated post's topical domain, resolved once per read:
	// labelWeight's domain leg prices the flagger's judgment in it.
	postTag := m.postPrimaryTag(ctx, postID)

	trusted, untrusted := []TrustedLabel{}, []TrustedLabel{}
	// One tally row per (namespace, value), keyed by the pair the wire
	// reports. The per-row labelers keep their own TrustedLabel shape so
	// the legacy split and the tally read from one pass.
	tallies := map[[2]string]*tallyRow{}

	for _, l := range rows {
		// This node's own labels are trusted outright: the WoT engine
		// tracks trust in others, never a self-edge, and the viewer's own
		// flags are by definition inputs to their own filtering.
		var score float64
		if l.LabelerPubkey != m.self {
			score, _ = engine.GetScore("", l.LabelerPubkey)
		} else {
			score = 1
		}
		weight := m.labelWeight(engine, graph, l, score, author, postTag)
		tl := TrustedLabel{PostLabel: l, FlaggerTrust: score, Weight: weight}
		if score >= flagThreshold {
			trusted = append(trusted, tl)
		} else {
			untrusted = append(untrusted, tl)
		}

		key := [2]string{l.Namespace, l.Value}
		row := tallies[key]
		if row == nil {
			row = &tallyRow{applied: AppliedLabel{Namespace: l.Namespace, Value: l.Value}}
			tallies[key] = row
		}
		row.applied.Tally += weight
		row.applied.FlagCount++
		if l.LabelerPubkey == author && author != "" {
			row.applied.SelfLabel = true
		}
		if score >= flagThreshold {
			row.anyTrustedCarrier = true
		}
	}
	return tallies, trusted, untrusted, nil
}

// postPrimaryTag resolves the moderated post's topical domain: its
// first hashtag, the same tag the feed's tag filters key on. Empty for
// anything the note store cannot resolve (a wiki-revision label target,
// a pruned post, an untagged note) — the domain leg goes quiet there
// rather than guessing a domain.
func (m *Moderation) postPrimaryTag(ctx context.Context, postID string) string {
	if m.notes == nil {
		return ""
	}
	n, err := m.notes.Get(ctx, postID)
	if err != nil || len(n.Tags) == 0 {
		return ""
	}
	return n.Tags[0]
}

// labelWeight is one labeler's full weight for one label: the maximum
// of their overall WoT trust and their accrued flagging-trust (this
// node's own and its trusted friends' past votes on their flags),
// blended — not stacked — with their value-specific flagging-trust via
// the same Bayesian shrinkage wot.Blend gives the fn: expertise axes
// (ticket 05's answer 2, the refinement ticket 02's raw add was waiting
// for: specific value evidence pulls the weight toward itself at 0.7,
// the global flagging-trust prior carries as value evidence thins,
// and neither can double-count the other), blended again — at the
// softer domainBlendWeight — with their judgment in the moderated
// post's topical domain (the flag:tag/<tag> axis: agreement with a
// flagger discounts later dissent in that domain, disagreement
// discounts later agreement, absence leaves the general figure alone
// — per-domain distrust made arithmetical, ADR 0030's "skill and not
// reputation"), plus the follow graph's benefit of the doubt for a
// wholly unscored in-graph flagger — graph distance scaled, closer
// heavier. The viewer's own labels weight at 1, and the post author's
// own-content claims weight at 1 (the self-label rule); everything is
// clamped to [0, 1] so no combination of boosts can manufacture more
// than one person's full trust.
func (m *Moderation) labelWeight(engine *wot.WoTEngine, graph map[string]int, l repository.PostLabel, overall float64, author, postTag string) float64 {
	if l.LabelerPubkey == m.self {
		return 1
	}
	// The author self-labeling their own post: weight 1 for the
	// own-content values, whatever a viewer thinks of them — the
	// content-warning use. (Off-topic self-labels never reach here;
	// handleFlag rejects them at write time.)
	if author != "" && l.LabelerPubkey == author {
		return 1
	}
	// The global position: overall WoT trust, or accrued flagging-trust
	// when that is higher — the max the tally has always taken. Present
	// when either scale actually scored this flagger (the flag axis
	// reports absence for a wholly unscored flagger; overall trust of 0
	// from a scored vouch is a real opinion of "noise").
	global, globalFound := overall, overall > 0
	if flagTrust, ok := engine.GetScore(trustTag, l.LabelerPubkey); ok {
		globalFound = true
		if flagTrust > global {
			global = flagTrust
		}
	}
	// The shrinkage blend with the value-specific axis: the ticket's
	// answer 2 names the flag / flag:<value> pair as the two scales the
	// blend combines (0.7 on the specific side, mirroring
	// wot.ExpertiseScore's own weight).
	valueTrust, valueFound := engine.GetScore(fmt.Sprintf(valueTrustFmt, l.Value), l.LabelerPubkey)
	w, wFound := wot.Blend(global, globalFound, valueTrust, valueFound, 0.7)
	// The domain leg: judgment is topical. The flagger's accrued
	// standing in the moderated post's domain shrinks (or carries) the
	// general figure — a flagger voted down about spiders keeps full
	// weight on politics. No row for this domain leaves the general
	// figure untouched; the graph-distance fallback below only fires
	// when the blend holds no evidence at all.
	if postTag != "" {
		if domainTrust, ok := engine.GetScore(tagAxis(postTag), l.LabelerPubkey); ok {
			w, wFound = wot.Blend(w, wFound, domainTrust, true, domainBlendWeight)
		}
	}
	if w == 0 {
		// Benefit of the doubt: an unscored flagger inside the follow
		// graph still carries small weight, heavier the closer they are.
		if dist, in := graph[l.LabelerPubkey]; in && dist > 0 {
			w = graphDistanceWeight / float64(dist)
		}
	}
	if w < 0 {
		w = 0
	}
	if w > 1 {
		w = 1
	}
	return w
}

// followGraph computes the viewer's follow graph distances out to two
// hops: 1 for a direct follow, 2 for a friend-of-friend. The
// benefit-of-the-doubt term's whole world — beyond two hops the weight
// (0.03/3) is below anything the prompt tier could ever see from
// realistic flag counts, so the walk stops there.
func (m *Moderation) followGraph(ctx context.Context) map[string]int {
	if m.follows == nil {
		return nil
	}
	graph := map[string]int{}
	first, err := m.follows.List(ctx, m.self)
	if err != nil {
		return nil
	}
	for _, f := range first {
		graph[f] = 1
	}
	for _, f := range first {
		second, err := m.follows.List(ctx, f)
		if err != nil {
			continue // one follow list failing must not fail the read
		}
		for _, g := range second {
			if _, seen := graph[g]; !seen {
				graph[g] = 2
			}
		}
	}
	return graph
}

// handleFriendFlags lists flags on direct friends' posts by labelers
// this node trusts — ADR 0022's prompt surface: the intended real
// enforcement is the user choosing to reduce their own trust in
// whoever vouches for or posts bad content, and this is what surfaces
// that choice. Per-friend iteration over the label table (the
// no-IN-list idiom), trust-weighted in Go, never in SQL.
func (m *Moderation) handleFriendFlags(ctx context.Context, req FriendFlagsRequest) (FriendFlagsResponse, error) {
	friends, err := m.friend.ListByStatus(ctx, repository.FriendshipAccepted)
	if err != nil {
		return FriendFlagsResponse{}, err
	}
	if len(friends) == 0 {
		return FriendFlagsResponse{Flags: []FriendFlag{}}, nil
	}

	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return FriendFlagsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}

	out := FriendFlagsResponse{Flags: []FriendFlag{}}
	// One labels-by-post-author lookup per friend (the no-IN-list
	// idiom), trust-weighted here rather than in SQL: a friend's
	// labelled-post set is small by construction — a label exists only
	// for posts a labeler this node has heard from bothered to flag.
	for _, f := range friends {
		labels, err := m.notes.ListLabelsByPostAuthor(ctx, f.PeerPubkey)
		if err != nil {
			return FriendFlagsResponse{}, err
		}
		for _, l := range labels {
			// No self-labeler special-case here, unlike handlePostLabels:
			// this surface exists to prompt a trust decision the viewer
			// hasn't made yet, and their own flag is a decision they
			// already made — it prompts nothing.
			if l.LabelerPubkey == m.self {
				continue
			}
			score, found := engine.GetScore("", l.LabelerPubkey)
			if !found || score < flagThreshold {
				continue // a stranger's or distrusted labeler's flag never surfaces here
			}
			out.Flags = append(out.Flags, FriendFlag{
				FriendPubkey:  f.PeerPubkey,
				LabelerPubkey: l.LabelerPubkey,
				Label:         l,
			})
		}
	}
	return out, nil
}

// handleVote answers the middle tier's question (wayfinder ticket 02):
// a signed, published kind:8805 agree/disagree verdict on one flagger's
// label. Agreeing also applies the label for this voter — their own
// label row is written locally, which the tally then counts at weight 1
// (a self label) — and raises the flagger's flagging-trust on both axes;
// disagreeing lowers both. This is also the undo semantics: distributed
// by construction, never a client-local dismissal.
func (m *Moderation) handleVote(ctx context.Context, req VoteRequest) (VoteResponse, error) {
	if req.PostID == "" || req.Labeler == "" {
		return VoteResponse{}, fmt.Errorf("moderation: postId and labeler are required")
	}
	if !validNamespace(req.Namespace) {
		return VoteResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Value == "" {
		return VoteResponse{}, fmt.Errorf("moderation: value is required")
	}
	if req.Labeler == m.self {
		return VoteResponse{}, fmt.Errorf("moderation: cannot vote on your own flag (re-flag the post instead)")
	}
	// The flag being voted on must be the labeler's current label on
	// this post, or the vote names a label this node cannot see — the
	// tally would drift from what the prompt actually asked about.
	current := false
	rows, err := m.notes.ListLabels(ctx, req.PostID)
	if err != nil {
		return VoteResponse{}, err
	}
	for _, l := range rows {
		if l.LabelerPubkey == req.Labeler && l.Namespace == req.Namespace && l.Value == req.Value {
			current = true
			break
		}
	}
	if !current {
		return VoteResponse{}, fmt.Errorf("moderation: no current %q label by that labeler on this post", req.Value)
	}

	payload, err := json.Marshal(voteVerdict{Agree: req.Agree})
	if err != nil {
		return VoteResponse{}, fmt.Errorf("moderation: marshal vote: %w", err)
	}
	evt := nostr.Event{
		PubKey:    m.self,
		Kind:      KindVote,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Tags: nostr.Tags{
			{"e", req.PostID},
			{"p", req.Labeler},
			{"L", req.Namespace},
			{"l", req.Value, req.Namespace},
		},
	}
	if err := m.identity.Sign(&evt); err != nil {
		return VoteResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		// The vote still counts locally — publish failure never discards
		// the user's decision, the same successful-but-unpublished rule
		// every write op here carries.
		if err := m.applyVote(ctx, evt, 1); err != nil {
			return VoteResponse{}, err
		}
		return VoteResponse{Published: false, FlaggerTrust: m.currentFlagTrust(ctx, req.Labeler)}, nil
	}
	if err := m.applyVote(ctx, evt, 1); err != nil {
		return VoteResponse{}, err
	}
	return VoteResponse{Published: true, FlaggerTrust: m.currentFlagTrust(ctx, req.Labeler)}, nil
}

// voteVerdict is the kind:8805 event's content JSON.
type voteVerdict struct {
	Agree bool `json:"agree"`
}

// applyVote applies one vote event's effects locally: the flagger's
// flagging-trust moves on all three axes — overall, value, and the
// moderated post's topical domain (per-domain distrust: being voted
// down about spiders prices one's spider judgment, not one's politics)
// — and on agree the voter's own label row lands too (the label applies
// for the voter). The voter accrues judgment skill on their own axes on
// their own node: every vote cast, agree or disagree alike, lifts the
// voter's flag / flag:<value> / flag:tag/<tag> standing a voteSkillStep
// (positive-only — voting is practice, and practice earns; the penalty
// side of a verdict stays on the flagger). Shared by handleVote (this
// node's own vote, applied unconditionally at scale 1) and the vote
// subscription (a foreign vote, applied only when this node trusts the
// voter, scaled by that trust — the distributed half: every node
// accrues its own flagging-trust view from the votes it sees, gated
// and weighted by its own trust in the voter, the same gatekeeping
// philosophy IngestBulk applies to trust gossip).
func (m *Moderation) applyVote(ctx context.Context, evt nostr.Event, scale float64) error {
	var verdict voteVerdict
	if err := json.Unmarshal([]byte(evt.Content), &verdict); err != nil {
		return fmt.Errorf("moderation: parse vote: %w", err)
	}
	var postID, labeler, namespace, value string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			postID = tag[1]
		case "p":
			labeler = tag[1]
		case "l":
			value = tag[1]
		case "L":
			namespace = tag[1]
		}
	}
	if postID == "" || labeler == "" || value == "" {
		return nil // malformed, nothing usable
	}

	step := voteTrustStep * scale
	if !verdict.Agree {
		step = -step
	}
	if err := m.adjustFlagTrust(ctx, labeler, trustTag, step); err != nil {
		return err
	}
	if err := m.adjustFlagTrust(ctx, labeler, fmt.Sprintf(valueTrustFmt, value), step); err != nil {
		return err
	}
	// The domain leg of the flagger's accrual, keyed to the moderated
	// post's primary tag — the axis labelWeight's domain blend reads.
	postTag := m.postPrimaryTag(ctx, postID)
	if postTag != "" {
		if err := m.adjustFlagTrust(ctx, labeler, tagAxis(postTag), step); err != nil {
			return err
		}
	}
	// The voter's own accrual, on the voter's node only: a foreign node
	// records what it thinks of the flagger, never judgment skill on
	// the voter's behalf. Ships outward later through the ordinary
	// self-vector share, so a well-calibrated voter's word about a
	// domain gains weight where they are trusted.
	if evt.PubKey == m.self {
		if err := m.adjustFlagTrust(ctx, evt.PubKey, trustTag, voteSkillStep); err != nil {
			return err
		}
		if err := m.adjustFlagTrust(ctx, evt.PubKey, fmt.Sprintf(valueTrustFmt, value), voteSkillStep); err != nil {
			return err
		}
		if postTag != "" {
			if err := m.adjustFlagTrust(ctx, evt.PubKey, tagAxis(postTag), voteSkillStep); err != nil {
				return err
			}
		}
	}

	if verdict.Agree {
		// The label applies for the voter: their own current label row.
		// A disagree never writes a label — the tally already had it
		// below the apply line, and the trust drop is the undo.
		label := repository.PostLabel{
			PostID:        postID,
			LabelerPubkey: evt.PubKey,
			Namespace:     namespace,
			Value:         value,
			Reason:        "applied by agree vote",
			CreatedAt:     int64(evt.CreatedAt),
		}
		if err := m.notes.SaveLabel(ctx, label); err != nil {
			return fmt.Errorf("moderation: save agreed label: %w", err)
		}
	}
	return nil
}

// adjustFlagTrust moves one flagging-trust axis by step, clamped to
// [0, 1] and persisted in the WoT self vector so it survives restarts
// and rehydrates into every read. Since ADR 0038 a positive lean is
// pseudo-evidence at the override strength; a step that drains the
// lean to 0 writes zero mass — absence, matching the old engine's
// own sub-threshold prune. The write itself routes through rating's live
// seam when the sibling is provisioned (trustSharer): the live engine
// stays in sync and the debounced trust-share broadcast fires, so a
// vote's movement reaches friends and followers the way a rating's
// does (the broadcast is change-triggered only — accrual written off
// the live path would sit unrouted in the store until some unrelated
// change re-fires it). Without rating, the direct store write keeps
// accrual working locally, unshipped until the next broadcast.
func (m *Moderation) adjustFlagTrust(ctx context.Context, flagger, tag string, step float64) error {
	if m.wotStore == nil {
		return nil
	}
	current := 0.0
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	// Steps accrue against the stored evidence's LEAN, never the fused
	// score: a +step followed by −step must land back exactly where it
	// started, and the projected P is shrunk toward the base rate by the
	// prior, which would leak into every subsequent step (ticket 05
	// retunes the whole accrual on real counts).
	if ev, ok := engine.GetSelfEvidence(tag, flagger); ok && ev.Mass() > 0 {
		current = ev.R / ev.Mass()
	}
	next := math.Max(0, math.Min(1, current+step))
	if next == 0 {
		// A step drained the lean entirely: zero evidence, not zero-
		// lean testimony — clamping a negative lean back to 0 is the
		// absence of standing, and only zero mass states that honestly
		// (writing w-only mass here would fabricate distrust the votes
		// never delivered; see ticket 05 for real accrual on w).
		if m.trust != nil {
			return m.trust.ApplyTaggedTrust(ctx, tag, flagger, 0)
		}
		return m.wotStore.SaveSelfRating(ctx, tag, flagger, wot.Evidence{})
	}
	if m.trust != nil {
		return m.trust.ApplyTaggedTrust(ctx, tag, flagger, next)
	}
	// Same pseudo-evidence convention ApplyTaggedTrust uses (ADR 0038):
	// the adjusted lean is written at the override strength.
	return m.wotStore.SaveSelfRating(ctx, tag, flagger, wot.FromLean(next, wot.OverrideMass))
}

// currentFlagTrust reads the flagger's overall flagging-trust axis.
func (m *Moderation) currentFlagTrust(ctx context.Context, flagger string) float64 {
	if m.wotStore == nil {
		return 0
	}
	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return 0
	}
	score, _ := engine.GetScore(trustTag, flagger)
	return score
}

// effectsEnabled reads the kill-switch; enabled by default.
func (m *Moderation) effectsEnabled(ctx context.Context) bool {
	if m.settings == nil {
		return true
	}
	raw, err := m.settings.Get(ctx, effectsSetting)
	if err != nil {
		return true // absent (or unreadable): default on
	}
	var cfg struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return true // malformed: default on, never a silent off
	}
	return cfg.Enabled
}

// handleGetEffects reads the kill-switch.
func (m *Moderation) handleGetEffects(ctx context.Context, _ EffectsRequest) (EffectsResponse, error) {
	return EffectsResponse{Enabled: m.effectsEnabled(ctx)}, nil
}

// handleSetEffects writes the kill-switch.
func (m *Moderation) handleSetEffects(ctx context.Context, req SetEffectsRequest) (EffectsResponse, error) {
	if m.settings == nil {
		return EffectsResponse{}, fmt.Errorf("moderation: no store configured")
	}
	raw, err := json.Marshal(struct {
		Enabled bool `json:"enabled"`
	}{Enabled: req.Enabled})
	if err != nil {
		return EffectsResponse{}, fmt.Errorf("moderation: marshal effects setting: %w", err)
	}
	if err := m.settings.Save(ctx, effectsSetting, string(raw)); err != nil {
		return EffectsResponse{}, fmt.Errorf("moderation: save effects setting: %w", err)
	}
	return EffectsResponse{Enabled: req.Enabled}, nil
}

// FeedEffects is the per-viewer effect seam the feed assembly consults:
// one weighted-vote pass over the post's labels decides, for the asking
// viewer only, whether the post is hidden from their feed, blurred in
// it, and which tags read-time assembly must detach from it. Same pass,
// same apply rule, same kill-switch as the wire read — a viewer's feed
// and their flag UI can never disagree about what their trust
// concluded. Hidden means hidden *here*: the post rides every other
// viewer's feed untouched (ADR 0022's no-network-wide-removal boundary,
// this time enforced in the reader). Feed modules consume this through
// their feedEffects sibling seam (the post-resolves-rating's-TrustApplier
// pattern — post never imports moderation's package). All-zero with an
// empty detach set when the effects kill-switch is off.
func (m *Moderation) FeedEffects(ctx context.Context, postID string) (hidden, blurred bool, detached map[string]bool) {
	detached = map[string]bool{}
	if !m.effectsEnabled(ctx) {
		return false, false, detached
	}
	tallies, _, _, err := m.tallyLabels(ctx, postID)
	if err != nil {
		return false, false, detached
	}
	for key, row := range tallies {
		if !appliesTally(row) {
			continue
		}
		switch effectFor(key[1]) {
		case EffectHide:
			hidden = true
		case EffectBlur:
			blurred = true
		case EffectDetach:
			if tag, ok := OffTopicTag(key[1]); ok {
				detached[tag] = true
			}
		}
	}
	return hidden, blurred, detached
}

// DetachedTags reports which tags read-time assembly should detach from
// one post: every applied-tier off-topic/<tag> label's tag. The
// dedicated entry point for readers that only untag (the wiki render
// path); the feed takes the full verdict from FeedEffects, of which
// this is the detach leg. Empty when the effects kill-switch is off.
func (m *Moderation) DetachedTags(ctx context.Context, postID string) map[string]bool {
	_, _, detached := m.FeedEffects(ctx, postID)
	return detached
}

// Subscriptions ingests every kind:1985 label this node's engine sees —
// its own (echoed back, redundantly with handleFlag's own save, which
// SaveLabel's created_at guard makes harmless) and everyone else's —
// into local storage, latest-per-(post, labeler) for e-targeted labels
// and latest-per-(subject, labeler) for p-targeted person labels
// (block-and-report ticket 02's routing, ingestedPersonLabel); and
// every kind:8805 vote, whose trust accrual applies only when this
// node trusts the voter (see applyVote's doc comment for the gate's
// reasoning).
//
// Known, deliberately deferred limitation, the same one carried by
// every broad-kind ingestion in this substrate (post's kind:1,
// comment's kind:1111, wiki's kind:8818): no trust/volume gate exists
// yet — see those modules' own doc comments for why building one here
// would preempt the project's dedicated WoT/anti-amplification work
// rather than extend it. The WoT weighting is applied on read
// (handlePostLabels), never on ingest, so an untrusted flood costs
// storage but never affects what anyone sees.
func (m *Moderation) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "moderation-labels",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindLabel}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				// Block-and-report ticket 02's routing: a p-targeted
				// label is a person label (person_labels); an
				// e-targeted one is a post label (post_labels). Parse
				// resolves a both-targets event to the post target
				// (the e-wins rule, recorded there), so exactly one
				// branch ever fires per event — one parse feeds both.
				parsed := labels.Parse(*evt)
				if pl, ok := ingestedPersonLabel(parsed); ok {
					return ctx.Store.Notes().SavePersonLabel(ctx, pl)
				}
				label := labelFromEvent(parsed)
				if label.PostID == "" || label.LabelerPubkey == "" || !validNamespace(label.Namespace) || label.Value == "" {
					return nil // malformed or foreign-shaped label, nothing usable to record
				}
				return ctx.Store.Notes().SaveLabel(ctx, label)
			},
		},
		{
			Name: "moderation-votes",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindVote}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				// This node's own votes are applied by handleVote itself;
				// the echo back here would double-count the step.
				if evt.PubKey == m.self {
					return nil
				}
				// A foreign vote's accrual is gated on this node's trust in
				// the voter — distributed collaborative scoring with local
				// trust gating, the IngestBulk philosophy — and scaled by
				// it once counted: a barely-trusted voter's verdict moves
				// the flagger half as far as a fully trusted one's.
				engine, err := wot.Rehydrate(ctx, m.wotStore)
				if err != nil {
					return err
				}
				score, ok := engine.GetScore("", evt.PubKey)
				if !ok || score < flagThreshold {
					return nil
				}
				return m.applyVote(ctx, *evt, foreignVoteScale(score))
			},
		},
		m.muteSubscription(),
	}
}

// labelFromEvent builds the local storage representation of a signed
// kind:1985 NIP-32 label — the one place a nostr.Event becomes a
// repository.PostLabel, shared by handleFlag (this node's own) and
// Subscriptions' Handle (everyone else's), so the two paths can never
// drift apart on how a field or tag is derived. The parse itself lives
// in pkg/v3/labels (the extraction the ticket decided); this is the
// thin adapter from labels.Label to the repository's storage shape.
func labelFromEvent(l labels.Label) repository.PostLabel {
	return repository.PostLabel{
		PostID:        l.TargetID,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
	}
}
