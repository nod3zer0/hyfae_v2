// Package moderation implements trust-weighted flagging (ticket 14,
// then wayfinder ticket 02's vote tally): one flagging mechanism on
// kind:1985 NIP-32 labels (built and parsed by pkg/v3/labels, the
// extraction the ticket decided), weighted by whoever's doing the
// flagging the same way any other trust signal is — flags from people
// you trust affect what you see, flags from strangers don't.
//
// The tally is fused evidence, not a weighted vote (ticket 05): one
// flag is one unit of testimony that the post carries the value,
// discounted by this node's trust opinion of the flagger (Def 14.6 —
// the overall/flagging-trust max shrunk with the per-value axis at 0.7
// and the moderated post's domain axis at 0.5, whole opinions mixed),
// fused across flaggers by Thm-12.2 count addition per (post, value).
// The fused opinion's projected probability decides the tier: applied
// (at/above labelApplyP — "confidently carries the value"), prompt
// (at/above labelPromptP — the middle tier, rendered as the
// agree/disagree question with the flag count), or invisible. The trust
// opinion is overall WoT trust or accrued flagging-trust (this node's
// own and its trusted friends' agree/disagree votes on their past
// flags, the distributed collaborative scoring the ticket decided),
// whichever carries more belief, plus benefit of the doubt: a wholly
// unscored flagger inside the follow graph contributes pseudo-evidence
// scaled by graph distance (closer = heavier — a lone friend-of-friend
// flag stays invisible, three of them reach the prompt tier). Strangers
// contribute nothing: consensus outside the graph never outranks this
// node's own reading.
//
// The personal mute set (block-and-report ticket 01, mute.go) rides
// this module: moderation.mute/unmute/mutes ops over a
// local-authoritative blocked_people table, mirrored to the wire as a
// NIP-51 kind:10000 replaceable list for backup and portability — a
// mute is this device's reading choice (the spec's whole framing),
// never a wire-visible verdict about the muted person.
//
// Votes are published kind:8825 events, never device-local: agreeing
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
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Moderation{})
}

// KindVote is the flag-vote kind (wayfinder ticket 02): a published
// agree/disagree verdict on one flagger's label, the distributed
// collaborative-scoring half of the vote tally. It moved to 8825 when shared
// tag aliasing claimed 8805 for declaration-specific signed withdrawals.
const KindVote = 8825

func validNamespace(ns string) bool {
	return labels.ValidNamespace(ns)
}

// The label tiers are two cuts on the fused opinion's projected
// probability (ticket 05's surviving knobs — the old flagThreshold,
// promptThreshold, graphDistanceWeight, voteTrustStep/voteSkillStep,
// and foreignVoteScale retired with the weighted tally).
const (
	// labelApplyP is the apply cut: the label is read as confidently
	// carrying the value. One strongly trusted flagger's discounted
	// flag lands exactly here (override-strength trust at lean 0.9,
	// ⟨bT 0.6, dT 1/15, uT 1/3⟩: the lone flag fuses to P = 0.6), and
	// corroborating weaker carriers reach it as evidence mass adds.
	labelApplyP = 0.6
	// corroborationFloor is the structure-scaled carrier rule's
	// corroboration threshold (moderation-standing ticket 03): the
	// row's mass minus its largest single non-vouch contribution must
	// reach it before an established target accepts a lone fast path.
	// It is the WoT engine's own materialisation floor (wot
	// Config.Threshold, 0.1) — "a second voice the engine itself would
	// materialise" — restated here so the tally reads one number, not a
	// config lookup per row. Keep in step with DefaultConfig().
	corroborationFloor = 0.1
	// labelPromptP is the interactive middle tier's floor. Anchored by
	// the ticket's benefit-of-the-doubt fixtures under fusion: one
	// unscored direct follow's flag (pseudo-evidence 0.3, P = 1.3/2.3 ≈
	// 0.565) prompts; one friend-of-friend's alone (0.15, P = 1.15/2.15
	// ≈ 0.535) stays invisible; three friends-of-friends (0.45, P =
	// 1.45/2.45 ≈ 0.592) prompt.
	labelPromptP = 0.55
	// benefitOfDoubtMass is the pseudo-evidence a wholly unscored
	// in-graph flagger's flag contributes per flag, divided by graph
	// distance (1 = direct follow, 2 = friend-of-friend) — the old
	// graphDistanceWeight as evidence mass, sized so the anchors on
	// labelPromptP survive Thm-12.2 accumulation. Fires only when NO
	// trust evidence about the flagger exists anywhere; a scored weak
	// opinion is real testimony and never gets floored up to this.
	benefitOfDoubtMass = 0.3
	// flagEvidenceMass is the testimony one flag carries — one
	// assertion, one evidence unit (ticket 01's per-rating unit, flag
	// side). Trusting a flagger fully cannot inflate it past a unit
	// (Def 14.6 never returns more mass than was reported), so "one
	// trusted flag applies" means the fused draft lands on the apply
	// cut, not on fabricated certainty.
	flagEvidenceMass = 1.0
	// voteEvidenceMass is the testimony one agree/disagree vote adds to
	// the flagger's accrual axes — Dirichlet accrual replaces the old
	// voteTrustStep lean steps. The marginal P gain per vote shrinks as
	// the mass grows (P = (n+1)/(n+2) for n straight agrees, so a wrong
	// early call costs real earned ground to undo), which is the
	// anti-gamification behavior the old [0,1] clamp faked.
	voteEvidenceMass = 1.0
	// voteRowUnit is the row-side testimony one vote contributes to the
	// (post, value) tally (ticket 09): a vote is an unpersisted
	// assertion and a flag a persisted one, and both enter the row
	// through the same Discount(trust, unit) rule — vote ≡ flag at
	// every trust level, direction set by agree/disagree. Re-cut from
	// flagEvidenceMass's value, never shared by reference.
	voteRowUnit = 1.0
	// implicitVoterAlignmentMass is the reduced testimony one implicit
	// alignment comparison accrues (ticket 09's M7 extension): scoring
	// a voter against a trust-derived verdict this node never cast is
	// weaker evidence than scoring against its own vote
	// (voterAlignmentMass). The echo reinforcement this manufactures
	// is an accepted tradeoff, on the record in moderation-ux ticket
	// 09; the network-resilience echo-chamber scenarios cover it.
	// Re-cut from voterAlignmentMass's value, not shared by reference.
	implicitVoterAlignmentMass = 0.25
	// labelHalfLifeDays is ticket 13's evidence aging: an assertion's
	// row-side evidence fades with a 180-day half-life, the
	// rating/decay.go convention re-cut. A stale flag loses force even
	// while its flagger's standing is fresh; self-labels apply outright
	// by the self-label rule, so their decay touches display weight
	// only. Decayed in whole days — a same-day assertion is full
	// strength, which also keeps the young-label pins exact.
	labelHalfLifeDays = 180.0
	// voterAlignmentMass is the testimony one (self-vote, other-vote)
	// comparison adds to the OTHER voter's own judgment-skill axes —
	// subjective-logic ticket 14's voter-accuracy scoring: a match with
	// this node's own eventual verdict on the same flag adds
	// r-evidence, a mismatch adds w-evidence, re-cut rather than shared
	// by reference (this codebase's "every module re-cuts its own
	// constants" convention) — half a flagged-side unit: the verdict's
	// weight stays with the flagger, voters only ever earn or spend a
	// softer currency. The implicit branch (ticket 09) scores at
	// implicitVoterAlignmentMass, half this again.
	voterAlignmentMass = 0.5
	// domainBlendWeight retired with ticket 10: the domain and value
	// legs now weigh by their own confidence (c = 1−u) in
	// composedFlaggingOpinion's normalized mixture — a fixed 0.5 blend
	// let one thin axis vote swing a strong flagger's weight as much as
	// thirty thick ones (the measured H2 defect).
)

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
	case strings.HasPrefix(value, cwPrefix):
		return EffectBlur
	default:
		return EffectBadge
	}
}

type Moderation struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	wotStore repository.WoTRepository
	// wotCache is the shared trust engine (ticket 16): one rehydrate
	// per (trust-write epoch, UTC day) instead of one per read. The
	// module's eleven per-call Rehydrate sites — every read-side
	// scorer, tally and roster walk — now answer from the cache; the
	// write-counter epoch guarantees a trust mutation (including the
	// deletions and retractions this module itself drives) rebuilds
	// before the next read serves.
	wotCache *wot.CachedEngine
	// emission is flood-control ticket 01's ingestion-side budget: an
	// unknown-trust sender flooding labels/votes now costs itself
	// headroom rather than every subscriber unbounded storage — open-
	// vocabulary label values in particular let one pubkey concentrate
	// unbounded rows on one post without this.
	emission *network.EmissionLimiter
	// follows backs the benefit-of-the-doubt term: unscored flaggers
	// inside the follow graph still carry small weight, and graph
	// distance needs the edges. Nil in an engine without the follow
	// module's edges; those flaggers then weight at their WoT score alone.
	follows repository.FollowRepository
	// settings backs the effects kill-switch.
	settings repository.SettingsRepository
	// log is the host's logger, captured at Provision the way the identity
	// module captures its own. It exists because an operation handler
	// receives a plain context.Context — the module.Context a subscription
	// handler is handed, with its Log field, is not reachable at that call
	// site — and the acts worth recording (a key declaring itself
	// compromised, a migration claim going out) are all operations.
	log *slog.Logger
	// mutes backs the personal mute set (block-and-report ticket 01):
	// the local-authoritative hide-this-person list, local-only since
	// moderation-ux ticket 08 ("we should not publish mutes") removed
	// the kind:10000 wire mirror.
	mutes repository.MuteRepository
	// exclusions backs the flagger-influence gate (moderation-ux ticket
	// 05): the local-authoritative, per-scope "this labeler's labels
	// weigh zero here" set. Deliberately never published — the mute
	// publication reversal's sibling — so unlike mutes there is no wire
	// mirror and no version anchor: the table is the whole truth.
	exclusions repository.FlaggerExclusionRepository
	// store is the whole-store handle, held beside the individual repos
	// above (moderation-standing ticket 04): the vouch layer's storage
	// is reached through it. Nil in a store-less engine; the policy read
	// then degrades to "no vouches".
	store repository.Store
	// vouches is the store-less test seam for the vouch storage: tests
	// construct Moderation directly without a full Store, and Provision
	// never fills both.
	vouches repository.VouchListRepository
	// artifacts stores signed curated-list revisions/proposals/decisions and
	// custom-label definitions (ADR 0060). Production discovers it as an
	// optional Store capability; direct test fixtures may inject it here.
	artifacts repository.ModerationArtifactRepository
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

	// graphCache memoizes followGraph's two-degree walk. The walk is
	// 1 + |follows| SQL queries per call, and the posts ingest leg calls
	// FeedAuthorsFlagBlocked once per delivered note — at a 1,000-author
	// roster that is 1,001 queries per note, ~1.5M in the world-scale
	// run's 80s profile. The cache invalidates on the follow module's
	// OnFollowsChanged (self's edges moved: the graph is stale) and
	// ages out on its own after graphCacheTTL, covering the path the
	// hook does not fire on: ingested other-party follow editions,
	// which change second-degree reach without a local add/remove.
	// Two fields under graphMu; a zero graphBuilt marks it empty.
	graphMu     sync.Mutex
	graphCache  map[string]int
	graphBuilt  time.Time
	followHooks []func()
}

// trustSharer is rating's exported cross-module write path (its
// ApplyTaggedTrust — the ApplyLocalTrust pattern, widened to carry the
// axis): a self-vector row written through it lands in rating's live
// engine, the store, and the debounced whole-vector trust share.
// Resolved as a sibling, asserted to this local interface, so
// moderation never imports rating's package (post's labelDetacher and
// aliasQuerier seams' pattern).
type trustSharer interface {
	// ApplyTaggedEvidence is the accrual write (ticket 05): moderation's
	// votes carry real (r, w) counts, and the live engine sync,
	// persistence, and debounced share keep riding the sibling seam.
	ApplyTaggedEvidence(ctx context.Context, tag, target string, ev wot.Evidence) error
}

func (*Moderation) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "moderation",
		New: func() module.Module { return &Moderation{} },
	}
}

// wotCacheOrInit lazy-inits the shared trust engine for hand-built
// module graphs (the contract tests) that skip Provision: first use
// constructs it, so the (epoch, day) validation applies everywhere.
func (m *Moderation) wotCacheOrInit() *wot.CachedEngine {
	if m.wotCache == nil {
		m.wotCache = wot.NewCachedEngine()
	}
	return m.wotCache
}

var (
	_ module.Provisioner = (*Moderation)(nil)
	_ module.Validator   = (*Moderation)(nil)
	_ module.Handler     = (*Moderation)(nil)
	_ module.Subscriber  = (*Moderation)(nil)
)

func (m *Moderation) Provision(ctx module.Context) error {
	m.publish = ctx.Publish
	m.wotCache = wot.NewCachedEngine()
	m.notes, m.wotStore, m.follows, m.settings = nil, nil, nil, nil
	m.mutes = nil
	if ctx.Store != nil {
		m.notes = ctx.Store.Notes()
		m.wotStore = ctx.Store.WoT()
		m.follows = ctx.Store.Follows()
		m.settings = ctx.Store.Settings()
		m.mutes = ctx.Store.Mutes()
		m.exclusions = ctx.Store.FlaggerExclusions()
		m.store = ctx.Store
	}
	m.now = ctx.Now // never nil: NewContext defaults time.Now
	m.emission = network.NewEmissionLimiter(func() time.Time { return m.now() })
	m.log = ctx.Log
	if m.log == nil {
		// The nil-guard is for a hand-built Context in a test harness, not
		// this module naming its own logger (identity's reason, same rule).
		m.log = slog.Default()
	}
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
	// The follow-graph cache's invalidation hook, resolved the same
	// sibling way: a follow add/remove moves the two-degree graph the
	// flagging tally reads, and the cached walk must not outlive the
	// edges it was built from. Optional-by-design (a harness without
	// the follow module just ages the cache on its TTL).
	m.invalidateFollowGraph()
	if anyMod, err := ctx.Module("follow"); err == nil {
		type followsChanged interface {
			OnFollowsChanged(func()) (unregister func())
		}
		if f, ok := anyMod.(followsChanged); ok {
			unregister := f.OnFollowsChanged(m.invalidateFollowGraph)
			m.followHooks = append(m.followHooks, unregister)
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
	// VoteEligible is false for the viewer's own label (including the
	// local label written by an earlier agree vote). The original flagger's
	// row remains eligible after application, so a verdict can be reversed.
	VoteEligible bool `json:"voteEligible"`
	// ViewerVote is this viewer's latest persisted verdict on this exact
	// flag: true = agree, false = disagree, nil = no verdict. It comes from
	// the append-only signed vote history's latest-per-voter projection,
	// never from local UI dismissal state.
	ViewerVote *bool `json:"viewerVote,omitempty"`
	// AgreeCount and DisagreeCount are the held verdicts on this exact
	// flag, latest-per-voter included. They make the social review
	// visible instead of leaving the reader to infer support from tally.
	AgreeCount    int `json:"agreeCount,omitempty"`
	DisagreeCount int `json:"disagreeCount,omitempty"`
}

// AppliedLabel is one (namespace, value) tally as this viewer sees it:
// every labeler currently carrying that value on this post, summed by
// full weight, classified into a tier. The render tiers (wayfinder
// ticket 02): applied labels act (blur, hide, detach, badge); prompt
// labels surface the agree/disagree question with the flag count; a
// tally below labelPromptP is invisible and never appears here.
type AppliedLabel struct {
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	// Tally is the fused label opinion's projected probability (P) —
	// was the sum of every carrier's weight, before ticket 05's fusion.
	Tally float64 `json:"tally"`
	// FlagCount is how many labelers currently carry this value.
	FlagCount int `json:"flagCount"`
	// DisagreeCount is how many distinct deduped voters cast a disagree
	// on this row (ticket 09): the dispute surface the prompt tier
	// renders so the viewer votes informed. Votes are evidence in the
	// row itself now, so the count is display, not weighting.
	DisagreeCount int `json:"disagreeCount"`
	// Suppressed is true when the viewer's own show-anyaway verdict
	// (ticket 12) stops this row's acting effects for them: the tally
	// still renders, the feed no longer hides/blurs/detaches on it.
	Suppressed bool `json:"suppressed"`
	// SelfLabel is true when the post's own author is a carrier — their
	// own-content claim (nsfw, spoiler), weighted at 1 by the
	// self-label rule, never off-topic.
	SelfLabel bool `json:"selfLabel"`
	// Effect is the viewer-resolved typed presentation policy (ADR 0060).
	// The frontend renders this rather than guessing from the label name.
	Effect string `json:"effect"`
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
	// CwBlur lists the cw categories the viewer's own settings have
	// demoted to blur (the flipped default: an unlisted category shows
	// unblurred). The frontend's card gate consults this set instead of
	// the old value→effect guess, so a post is blurred exactly when the
	// engine's FeedEffects would blur it — the two paths cannot
	// disagree about which warnings act.
	CwBlur []string `json:"cwBlur"`
}

// PostLabelsBatchRequest asks for many posts' tier classification in
// ONE call — the report sweep's shape: a caller with a whole ground
// set of posts must not pay the per-call overhead (worst of all the
// trust-graph rehydration) once per post.
type PostLabelsBatchRequest struct {
	PostIDs []string `json:"postIds"`
}

// PostLabelsBatchItem is one post's classification: the applied and
// prompt tiers exactly as postLabels would report them, plus the
// carrier rows (the sweep's ticket 11: the card tier's prompt row
// resolves the flagger it is voting on from the same read — without
// the carriers a prompt-tier card would fire a second per-post read
// the batch exists to prevent). An unknown post id is empty tiers, not
// an error (an unknown post id is not held); Err is reserved for a
// store-level read failure on that one post — one bad post never
// fails the batch.
type PostLabelsBatchItem struct {
	PostID    string         `json:"postId"`
	Trusted   []TrustedLabel `json:"trusted"`
	Untrusted []TrustedLabel `json:"untrusted"`
	Applied   []AppliedLabel `json:"applied"`
	Prompt    []AppliedLabel `json:"prompt"`
	Err       string         `json:"err,omitempty"`
}

// PostLabelsBatchResponse carries one item per requested post, in
// request order, plus the kill-switch: it is page-constant, so it rides
// the response once instead of per item (the frontend card tier reads
// acting effects from this response and must honor the same switch the
// per-post read honors).
type PostLabelsBatchResponse struct {
	Posts          []PostLabelsBatchItem `json:"posts"`
	EffectsEnabled bool                  `json:"effectsEnabled"`
	// CwBlur is the page-constant blur set (the per-post read's same
	// field): the categories the viewer's settings demoted to blur.
	CwBlur []string `json:"cwBlur"`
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
		module.Op("tagPost", m.handleTagPost),
		module.Op("postLabels", m.handlePostLabels),
		module.Op("postLabelsBatch", m.handlePostLabelsBatch),
		module.Op("friendFlags", m.handleFriendFlags),
		module.Op("vote", m.handleVote),
		module.Op("getEffects", m.handleGetEffects),
		module.Op("setEffects", m.handleSetEffects),
		// The viewer's cw blur selection (cw.go): which content-warning
		// categories blur for THIS reader.
		module.Op("cwSettings.get", m.handleGetCw),
		module.Op("cwCategories", m.handleCwCategories),
		module.Op("cwSettings.set", m.handleSetCw),
		module.Op("effectPrefs.get", m.handleGetEffectPrefs),
		module.Op("effectPrefs.set", m.handleSetEffectPrefs),
		module.Op("mute", m.handleMute),
		module.Op("unmute", m.handleUnmute),
		module.Op("mutes", m.handleMutes),
		module.Op("hiddenLog", m.handleHiddenLog),
		module.Op("setLabelSuppression", m.handleSetLabelSuppression),
		module.Op("unflag", m.handleUnflag),
		module.Op("flagPerson", m.handleFlagPerson),
		module.Op("personFlags", m.handlePersonFlags),
		module.Op("personFlagInbox", m.handlePersonFlagInbox),
		module.Op("votePerson", m.handleVotePerson),
		// Connected moderation (ADR 0060): one report thread, curated-list
		// curation over it, viewer-relative account context, and typed custom
		// label recommendations subordinate to local effect preferences.
		module.Op("networkContext", m.handleNetworkContext),
		module.Op("reportDetail", m.handleReportDetail),
		module.Op("reportResponse", m.handleReportResponse),
		module.Op("curatedList.save", m.handleCuratedListSave),
		module.Op("curatedList.index", m.handleCuratedListIndex),
		module.Op("curatedList.get", m.handleCuratedListGet),
		module.Op("curatedList.propose", m.handleCuratedListPropose),
		module.Op("curatedList.decide", m.handleCuratedListDecide),
		module.Op("curatedList.subscribe", m.handleCuratedListSubscribe),
		module.Op("curatedList.exception", m.handleCuratedListException),
		module.Op("labelDefinition.save", m.handleLabelDefinitionSave),
		module.Op("labelDefinition.list", m.handleLabelDefinitionList),
		// The flagger-influence gate and its management reads
		// (moderation-ux tickets 05/06): the local, per-scope disable
		// switch for one labeler's moderation influence, the roster of
		// every flagger this node holds labels from, and one flagger's
		// full cross-target flag detail.
		module.Op("setFlaggerExclusion", m.handleSetFlaggerExclusion),
		// The device-local role kv (moderation-standing ticket 04): the
		// wholesale exclusion set. Vouch rides the vouch_lists row
		// instead (moderation.setVouches, ticket 05).
		module.Op("flaggerPolicy.get", m.handleGetFlaggerPolicy),
		module.Op("flaggerPolicy.set", m.handleSetFlaggerPolicy),
		// The vouch edition (moderation-standing ticket 05): sign +
		// publish kind:11005 and upsert the SELF row. The read op
		// returns the same SELF row so the picker's state survives a
		// restart (a whole-set replace must never clobber an unseen
		// published list).
		module.Op("setVouches", m.handleSetVouches),
		module.Op("vouches.get", m.handleGetVouches),
		module.Op("flaggerRoster", m.handleFlaggerRoster),
		module.Op("flaggerDetail", m.handleFlaggerDetail),
		module.Op("flagMedia", m.handleFlagMedia),
		module.Op("mediaFlags", m.handleMediaFlags),
		// The URL half of the objects feature's label leg (grilling
		// Q10): the hash leg above already covers media objects.
		module.Op("flagObject", m.handleFlagObject),
		module.Op("objectFlags", m.handleObjectFlags),
		module.Op("mediaTagSuggestions", m.handleMediaTagSuggestions),
		// Identity state (ADR 0041): the compromise alarm, the migration
		// claim and its attestations, and the per-viewer derivation of all
		// three. See identity_state.go.
		module.Op("declareCompromised", m.handleDeclareCompromised),
		module.Op("claimMigration", m.handleClaimMigration),
		module.Op("attestMigration", m.handleAttestMigration),
		module.Op("identityStatus", m.handleIdentityStatus),
		module.Op("attestRealPerson", m.handleAttestRealPerson),
		module.Op("realPersonStanding", m.handleRealPersonStanding),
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

	label := labelFromEvent(labels.Parse(evt), evt.ID)
	if err := m.notes.SaveLabel(ctx, label); err != nil {
		return FlagResponse{}, fmt.Errorf("moderation: save label: %w", err)
	}
	// The authored-CW auto-activation (cw.go): the flagger's own cw-*
	// label on their own post registers the category as one their
	// reader shows unblurred — unless the settings map already names
	// it. A failed registration never fails the flag: the warning
	// exists either way, and the setting is a comfort preference.
	if author, err := m.postAuthor(ctx, req.PostID); err == nil && author == m.self {
		m.handleFlagCwAuthored(ctx, req.Value)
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
		// A genuine store failure (an id held nowhere comes back as
		// "", nil, the no-author-rule case below). Failing closed here: swallowing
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
// no error) when the id is not a held note.
func (m *Moderation) postAuthor(ctx context.Context, postID string) (string, error) {
	n, err := m.notes.Get(ctx, postID)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return "", fmt.Errorf("moderation: look up post %q: %w", postID, err)
		}
		return "", nil
	}
	return n.Author.Node.Pubkey, nil
}

// rootExists proves the flagged target is real before anything is
// signed: a note (a post, a comment, anything the notes store holds).
func (m *Moderation) rootExists(ctx context.Context, postID string) error {
	if _, err := m.notes.Get(ctx, postID); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("moderation: look up post %q: %w", postID, err)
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
	if err := m.attachViewerVotes(ctx, trusted); err != nil {
		return PostLabelsResponse{}, err
	}
	if err := m.attachViewerVotes(ctx, untrusted); err != nil {
		return PostLabelsResponse{}, err
	}
	out := PostLabelsResponse{
		Trusted:        trusted,
		Untrusted:      untrusted,
		Applied:        []AppliedLabel{},
		Prompt:         []AppliedLabel{},
		EffectsEnabled: m.effectsEnabled(ctx),
		CwBlur:         m.cwBlurList(ctx),
	}
	suppressed := m.labelSuppressionsFor(ctx, req.PostID)
	catalog := m.loadLabelPolicyCatalog(ctx)
	for key, row := range tallies {
		row.applied.Suppressed = suppressed[key]
		row.applied.Effect = catalog.resolve(key[1], LabelTargetPost).Effect
		if appliesTally(row) {
			out.Applied = append(out.Applied, row.applied)
		} else if row.applied.Tally >= labelPromptP {
			out.Prompt = append(out.Prompt, row.applied)
		}
	}
	return out, nil
}

// attachViewerVotes decorates only the detailed postLabels consumer read.
// FeedEffects and postLabelsBatch share tallyLabelsWith and deliberately do
// not pay one local vote lookup per carrier: they need tiers, not controls.
func (m *Moderation) attachViewerVotes(ctx context.Context, labels []TrustedLabel) error {
	for i := range labels {
		label := &labels[i]
		label.VoteEligible = label.LabelerPubkey != m.self
		if !label.VoteEligible {
			continue
		}
		votes, err := m.notes.ListFlagVotes(ctx, label.PostID, label.LabelerPubkey, label.Namespace, label.Value)
		if err != nil {
			return fmt.Errorf("moderation: list viewer flag votes: %w", err)
		}
		for _, vote := range votes {
			if vote.Agree {
				label.AgreeCount++
			} else {
				label.DisagreeCount++
			}
			if vote.VoterPubkey != m.self {
				continue
			}
			verdict := vote.Agree
			label.ViewerVote = &verdict
			break
		}
	}
	return nil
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
	out := PostLabelsBatchResponse{
		Posts:          make([]PostLabelsBatchItem, 0, len(req.PostIDs)),
		EffectsEnabled: m.effectsEnabled(ctx),
		CwBlur:         m.cwBlurList(ctx),
	}
	if len(req.PostIDs) == 0 {
		return out, nil
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return PostLabelsBatchResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	policy := m.loadFlaggerPolicy(ctx)
	catalog := m.loadLabelPolicyCatalog(ctx)
	// One follow graph and one pair memo per batch (the sweep's
	// performance H4/H5, tickets 09/10): the same hoist FeedEffectsBatch
	// uses — the frontend's per-page read pays each once, not per card.
	graph := m.followGraph(ctx)
	pairMemo := map[[2]string][2]int{}
	// The carrier rule's engine input (moderation-standing ticket 03):
	// the page's targets' structural facts, one first-seen pass per
	// batch. postAuthor resolved per post inside tallyLabelsWith would
	// re-read the note; the batch resolves its own author set up front.
	targets := make([]string, 0, len(req.PostIDs))
	for _, id := range req.PostIDs {
		if author, err := m.postAuthor(ctx, id); err == nil {
			targets = append(targets, author)
		}
	}
	m.loadStructuralFacts(ctx, engine, targets)
	for _, id := range req.PostIDs {
		item := PostLabelsBatchItem{PostID: id, Applied: []AppliedLabel{}, Prompt: []AppliedLabel{}}
		tallies, trusted, untrusted, err := m.tallyLabelsWithPolicy(ctx, policy, engine, graph, pairMemo, id)
		if err != nil {
			item.Err = err.Error()
		} else {
			// The carrier rows ride the item (the sweep's ticket 11):
			// the prompt row resolves its vote target from the same
			// read, with the viewer's votes attached exactly as the
			// per-post read attaches them.
			if err := m.attachViewerVotes(ctx, trusted); err != nil {
				item.Err = err.Error()
			} else if err := m.attachViewerVotes(ctx, untrusted); err != nil {
				item.Err = err.Error()
			} else {
				item.Trusted = trusted
				item.Untrusted = untrusted
				suppressed := m.labelSuppressionsFor(ctx, id)
				for key, row := range tallies {
					row.applied.Suppressed = suppressed[key]
					row.applied.Effect = catalog.resolve(key[1], LabelTargetPost).Effect
					if appliesTally(row) {
						item.Applied = append(item.Applied, row.applied)
					} else if row.applied.Tally >= labelPromptP {
						item.Prompt = append(item.Prompt, row.applied)
					}
				}
			}
		}
		out.Posts = append(out.Posts, item)
	}
	return out, nil
}

// tallyRow is one (namespace, value) tally: the fused label opinion's
// evidence counts the label loop accumulates, projected into the
// wire's Tally (P) when the read returns (ticket 05 — Tally was the
// sum of weights; it is the projected probability of the fused
// opinion now).
type tallyRow struct {
	applied  AppliedLabel
	evidence wot.Evidence
	// The cross-camp gate (network-resilience ticket 03): at least one
	// PAIR of scored believers whose pair history says they habitually
	// disagree with each other, or the viewer's own voice among them —
	// one camp's word must not act alone. crossCampBelievers carries
	// that verdict; viewerBeliever records the viewer's own flag in
	// the row (the viewer's eyes are their own gate).
	crossCampBelievers bool
	viewerBeliever     bool
	// Ticket 11's BoD accounting: evidence holds only SCORED testimony
	// during accumulation (the benefit-of-the-doubt pseudo-evidence is
	// parked directionally in bodR/bodW), so the finalize pass can cap
	// BoD at the scored mass — half the row's evidence, "beyond that
	// further unscored carriers add nothing" — before fusing. Pure-BoD
	// rows keep their mass (the prompt tier stays reachable alone) but
	// scoredBeliever stays false, and the apply rule refuses them: a
	// label applies only when at least one scored believer — a carrier
	// or agreeing voter whose trust opinion carries belief, or this
	// viewer's own testimony — backs the value.
	bodR, bodW     float64
	scoredBeliever bool
	// vouchedBeliever marks the vouch role among the row's voices
	// (moderation-standing ticket 04): the viewer vouches for one of
	// the carriers (or agreeing voters), and the role grant opens the
	// apply rule the way the viewer's own voice does — the role IS
	// borrowed judgment the viewer has already rendered. Never
	// evidence: it only ever opens gates, it adds no mass.
	vouchedBeliever bool
	// Ticket 03's structure-scaled carrier rule inputs, resolved at
	// finalize: the TARGET's structural standing (established targets
	// refuse the lone fast path) and the row's corroboration mass
	// (total evidence minus the single largest non-vouch carrier
	// contribution — the max voice, so a flagger's own agree-vote
	// cannot corroborate their own label).
	establishedTarget bool
	corroboratingMass float64
}

// appliesTally is the apply rule — the one decision point every reader
// shares, so the wire and the feed can never disagree about what
// "applied" means: the fused label opinion reads "confidently carries
// the value" — P at or above labelApplyP — AND at least one scored
// believer backs the row (ticket 11's believer gate: benefit-of-the-doubt
// mass alone, however large a follow-graph ring makes it, never applies
// a label; it can still prompt). A poster's own-content claim applies
// without trust — the content-warning use is the author marking their
// own work, not a moderation judgment.
func appliesTally(row *tallyRow) bool {
	// The cross-camp gate (network-resilience ticket 03): a label ACTS
	// only when its scored believers include a habitually-disagreeing
	// pair or the viewer's own voice - one camp's word tops out at
	// prompt. The viewer's own self-label is their own reading and
	// needs no gate.
	// Ticket 03's structure-scaled carrier rule: on an ESTABLISHED
	// target, a computed-trusted lone carrier does not apply outright.
	// The row acts when a vouch-role voice contributed (no floor), the
	// viewer's own voice is in it, a cross-camp pair stands behind it,
	// OR corroboration unlocked the ordinary arithmetic: the row's mass
	// minus its largest single non-vouch voice reaches the engine's
	// materialisation floor AND the fused P reaches the apply cut. One
	// voice alone never acts on an established target. Thin targets and
	// every rule above keep today's behavior verbatim.
	if row.establishedTarget && !(row.crossCampBelievers || row.viewerBeliever) {
		return row.applied.SelfLabel ||
			(row.applied.Tally >= labelApplyP && row.scoredBeliever && row.vouchedBeliever) ||
			(row.applied.Tally >= labelApplyP && row.scoredBeliever &&
				row.corroboratingMass >= corroborationFloor)
	}
	return row.applied.SelfLabel ||
		(row.applied.Tally >= labelApplyP && row.scoredBeliever &&
			(row.crossCampBelievers || row.viewerBeliever || row.vouchedBeliever))
}

// tallyLabels is the single weighted-vote pass both readers share —
// handlePostLabels (the wire) and FeedEffects (the feed) classify the
// same tallies, never two passes that could drift. Returns one row per
// (namespace, value) plus the legacy trusted/untrusted label split.
func (m *Moderation) tallyLabels(ctx context.Context, postID string) (map[[2]string]*tallyRow, []TrustedLabel, []TrustedLabel, error) {
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	return m.tallyLabelsWithPolicy(ctx, m.loadFlaggerPolicy(ctx), engine, m.followGraph(ctx), nil, postID)
}

// loadStructuralFacts feeds the engine's structure axis from the local
// first-seen record (moderation-standing ticket 03) — one bulk pass per
// read, never per candidate. The carrier rule reads the TARGET's
// structural standing, so the target set is what gets loaded here; a
// key the record never observed stays absent in the axis (honest
// absence, thin). Errors degrade silently: a first-seen read failure
// must never fail a moderation read.
func (m *Moderation) loadStructuralFacts(ctx context.Context, engine *wot.WoTEngine, targets []string) {
	if m.store == nil || engine == nil {
		return
	}
	for _, pk := range targets {
		if pk == "" {
			continue
		}
		firstSeen, lastSeen, kindCount, err := m.store.FirstSeen().StructuralFacts(ctx, pk)
		if err != nil {
			continue // never observed or unreadable: absent, thin
		}
		engine.SetStructuralFacts(pk, firstSeen, lastSeen, kindCount)
	}
}

// tallyLabelsWith is tallyLabels over a caller-rehydrated engine — the
// batch read's seam: one Rehydrate per BATCH, not per post (the
// fame5/fame6 report sweep rehydrated the trust graph 210K times and
// timed out measuring verdicts that existed on disk all along). The
// exclusion set rides the same seam: loaded once per batch by the
// caller, never re-queried per post (moderation-ux ticket 05).
//
// The follow graph and the CoFlagStats pair memo ride it too (the
// sweep's performance H4/H5, tickets 09/10): the graph is viewer-static
// for the whole page — rebuilding it per post cost 1 + follows queries
// per tally — and the pair memo keyed on flagger pairs is per-batch, so
// a co-flagging ring's stats are read once per page instead of once per
// post per row. A caller that wants per-call isolation passes a nil
// memo (one is allocated here) and builds its own graph.
func (m *Moderation) tallyLabelsWith(ctx context.Context, excl flaggerExclusions, engine *wot.WoTEngine, graph map[string]int, pairMemo map[[2]string][2]int, postID string) (map[[2]string]*tallyRow, []TrustedLabel, []TrustedLabel, error) {
	policy := flaggerPolicy{Excluded: excl}
	policy.Vouched = m.loadVouches(ctx)
	return m.tallyLabelsWithPolicy(ctx, policy, engine, graph, pairMemo, postID)
}

// tallyLabelsWithPolicy is tallyLabelsWith over a whole loaded role
// view (moderation-standing ticket 04): exclusions plus vouch. The
// excluded-form wrapper keeps every existing caller compiling while the
// policy-carrying form is what the batch callers migrate to.
func (m *Moderation) tallyLabelsWithPolicy(ctx context.Context, policy flaggerPolicy, engine *wot.WoTEngine, graph map[string]int, pairMemo map[[2]string][2]int, postID string) (map[[2]string]*tallyRow, []TrustedLabel, []TrustedLabel, error) {
	excl := policy.Excluded
	rows, err := m.notes.ListLabels(ctx, postID)
	if err != nil {
		return nil, nil, nil, err
	}
	// The vote fetch rides up with the label fetch (the sweep's
	// performance H3, ticket 08): rows can be born from votes alone — a
	// pure-dispute post — so the early exit needs BOTH empty, not just
	// the labels. The overwhelming majority of posts carry neither, and
	// the reads this saves (postAuthor, followGraph, postTags, plus the
	// tally walk itself) are the per-post floor every tally consumer
	// otherwise pays.
	votes, err := m.notes.ListFlagVotesForPost(ctx, postID)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(rows) == 0 && len(votes) == 0 {
		return map[[2]string]*tallyRow{}, []TrustedLabel{}, []TrustedLabel{}, nil
	}
	author, err := m.postAuthor(ctx, postID)
	if err != nil {
		return nil, nil, nil, err
	}
	// Structural facts are needed only once evidence exists. Loading them
	// before the empty check made every unflagged feed candidate pay two
	// author/fact reads in addition to its label and vote reads.
	m.loadStructuralFacts(ctx, engine, []string{author})
	if pairMemo == nil {
		// Per-call isolation: a fresh memo behaves exactly as the old
		// per-read one did (the sweep's performance H5, ticket 10).
		pairMemo = map[[2]string][2]int{}
	}
	// The moderated post's topical domains, resolved once per read:
	// the domain legs price the flagger's judgment in all of them
	// (ticket 10).
	postTags := m.postTags(ctx, postID)

	// One carrier record per label; the per-row fusion below orders and
	// discounts them (ticket 15).
	type labelCarrier struct {
		label    repository.PostLabel
		contrib  labelEvidence
		believer bool
		excluded bool
		// vouched marks the carrier role (moderation-standing ticket
		// 04): the viewer vouches for this flagger, so their label is
		// an outright carrier candidate. Role is consumer-side policy,
		// never evidence: it rides the row as a predicate input, it is
		// never added to the evidence.
		vouched bool
	}
	carrierRows := map[[2]string][]labelCarrier{}
	trusted, untrusted := []TrustedLabel{}, []TrustedLabel{}
	for _, l := range rows {
		// The gate (moderation-ux ticket 05): an excluded flagger's
		// label contributes zero evidence and lands on the untrusted
		// side no matter what the engine says — the switch means "this
		// person's moderation influence stops here", so their row still
		// renders (the reader sees what they flagged and weighs it
		// themselves) but it can no longer tip a tally or wear the
		// trusted badge. The viewer's own labels are exempt by
		// construction: the op refuses self-exclusion, so a self row
		// can never match the gate.
		excluded := excludedForAny(excl, l.LabelerPubkey, postTags)
		// The vouch role (moderation-standing ticket 04): an exclusion
		// and a vouch cannot both hold — exclusion wins, the zero-
		// weight switch is the louder verdict.
		vouched := !excluded && l.LabelerPubkey != m.self && policy.Vouched[l.LabelerPubkey]
		// This node's own labels are trusted outright: the WoT engine
		// tracks trust in others, never a self-edge, and the viewer's own
		// flags are by definition inputs to their own filtering.
		var score float64
		if l.LabelerPubkey != m.self {
			score, _ = engine.GetScore("", l.LabelerPubkey)
		} else {
			score = 1
		}
		contrib := labelEvidence{}
		if !excluded {
			contrib = m.labelEvidenceFor(excl, engine, graph, l, author, postTags)
			if vouched && contrib.ev.R == 0 && contrib.ev.W == 0 && contrib.bodMass == 0 {
				// The vouch role IS the endorsement (moderation-standing
				// ticket 04): a vouched flagger's label carries as a full
				// assertion even where the engine holds no opinion — the
				// viewer's own grant substitutes for the missing trust
				// evidence. It ages with the assertion like any flag.
				factor := m.labelAgeFactor(l.CreatedAt)
				contrib = labelEvidence{ev: wot.Evidence{R: flagEvidenceMass * factor}, weight: factor}
			}
		}
		// The trusted split's rule IS the believer rule (ticket 11): a
		// carrier whose opinion carries belief — or this viewer's own
		// label — is a scored believer for the row. A vouched flagger
		// counts too (ticket 04): the role grant carries the same
		// "this voice counts for me" meaning the belief check answers.
		believer := !excluded && (l.LabelerPubkey == m.self || policy.Vouched[l.LabelerPubkey] || flaggerCarriesBelief(engine, l.LabelerPubkey, l.Value, postTags))
		tl := TrustedLabel{PostLabel: l, FlaggerTrust: score, Weight: contrib.weight}
		if believer {
			trusted = append(trusted, tl)
		} else {
			untrusted = append(untrusted, tl)
		}
		carrierRows[[2]string{l.Namespace, l.Value}] = append(carrierRows[[2]string{l.Namespace, l.Value}],
			labelCarrier{label: l, contrib: contrib, believer: believer, excluded: excluded, vouched: vouched})
	}
	// The per-row carrier fusion (ticket 15): carriers in weight order,
	// each later carrier attenuated by the SMALLEST independence weight
	// against the carriers already counted — a ring that always flags
	// together counts as less than the sum of its voices, while a lone
	// carrier, a thin co-flag history (under the floor), and every row's
	// first voice are untouched (the owner's fast-response ruling: one
	// trusted flagger applies exactly as fast as before). Real testimony
	// only: self/author claims and BoD pseudo-evidence skip the discount
	// — self IS the viewer's own reading and BoD is the graph's
	// cold-start floor, capped separately (ticket 11).
	pairIndependence := func(a, b string) float64 {
		if a > b {
			a, b = b, a
		}
		pair := [2]string{a, b}
		if stats, ok := pairMemo[pair]; ok {
			return coFlagIndependenceWeight(stats[0], stats[1])
		}
		coRated, conflicts, err := m.notes.CoFlagStats(ctx, a, b)
		if err != nil {
			return 1 // a stats failure never silences a voice
		}
		pairMemo[pair] = [2]int{coRated, conflicts}
		return coFlagIndependenceWeight(coRated, conflicts)
	}
	// One tally row per (namespace, value), keyed by the pair the wire
	// reports. The per-row labelers keep their own TrustedLabel shape so
	// the legacy split and the tally read from one pass.
	tallies := map[[2]string]*tallyRow{}
	believerKeys := map[[2]string][]string{}
	for key, carriers := range carrierRows {
		row := &tallyRow{applied: AppliedLabel{Namespace: key[0], Value: key[1]}}
		tallies[key] = row
		for _, c := range carriers {
			if c.believer {
				believerKeys[key] = append(believerKeys[key], c.label.LabelerPubkey)
				if c.label.LabelerPubkey == m.self {
					row.viewerBeliever = true
				}
			}
		}
		sort.Slice(carriers, func(i, j int) bool {
			if carriers[i].contrib.weight != carriers[j].contrib.weight {
				return carriers[i].contrib.weight > carriers[j].contrib.weight
			}
			return carriers[i].label.LabelerPubkey < carriers[j].label.LabelerPubkey
		})
		counted := []string{}
		for _, c := range carriers {
			if c.contrib.bodMass == 0 && !c.excluded {
				isSelfOrAuthor := c.label.LabelerPubkey == m.self || (author != "" && c.label.LabelerPubkey == author)
				hasMass := c.contrib.ev.R > 0 || c.contrib.ev.W > 0
				if !isSelfOrAuthor && hasMass {
					// Ticket 15's rule: attenuate by the SMALLEST
					// independence weight against the carriers already
					// counted — not the product of them all. A ring that
					// always flags together counts as less than the sum of
					// its voices, but no worse than its weakest pairwise
					// independence.
					minW := 1.0
					for _, other := range counted {
						if w := pairIndependence(c.label.LabelerPubkey, other); w < minW {
							minW = w
						}
					}
					if minW < 1 {
						// The attenuation scales the whole
						// contribution; the display weight keeps
						// the labeler's own price.
						c.contrib.ev.R *= minW
						c.contrib.ev.W *= minW
					}
					counted = append(counted, c.label.LabelerPubkey)
				}
			}
			if c.believer {
				row.scoredBeliever = true
			}
			if c.vouched {
				row.vouchedBeliever = true
			}
			if c.contrib.bodMass > 0 {
				// BoD parks outside the row's scored evidence until the
				// finalize pass caps it (ticket 11).
				if c.contrib.ev.R > 0 {
					row.bodR += c.contrib.bodMass
				}
				if c.contrib.ev.W > 0 {
					row.bodW += c.contrib.bodMass
				}
			} else {
				row.evidence = row.evidence.Add(c.contrib.ev)
			}
			row.applied.FlagCount++
			// The author's own-content claim applies without trust — but it
			// is still one of the author's moderation acts, so the gate
			// switches it off with the rest of their influence (the
			// evidence contribution above is already zeroed for them; this
			// leg is what would otherwise have kept the label applying
			// anyway).
			if !c.excluded && c.label.LabelerPubkey == author && author != "" {
				row.applied.SelfLabel = true
			}
		}
	}
	// The vote join (ticket 09): every vote on the post contributes its
	// row-side evidence beside the labels — per voter latest-wins,
	// deduped across the flaggers of the same value, because one
	// voter's verdict is one unit no matter how many flags of that
	// value they voted on (SaveFlagVote keys on (flag, voter); the same
	// voter legitimately holds rows under several flaggers). A row can
	// now exist on votes alone — a pure-dispute row reads P below the
	// prior and never acts; FlagCount still counts labels only.
	// (the fetch itself rides up with the label fetch at the function
	// head — ticket 08.)
	type voteKey struct{ ns, value, voter string }
	latest := map[voteKey]repository.FlagVote{}
	for _, v := range votes {
		k := voteKey{v.Namespace, v.Value, v.VoterPubkey}
		if prior, ok := latest[k]; !ok || v.CreatedAt >= prior.CreatedAt {
			latest[k] = v
		}
	}
	disagrees := map[[2]string]map[string]bool{}
	for _, v := range latest {
		key := [2]string{v.Namespace, v.Value}
		row := tallies[key]
		if row == nil {
			row = &tallyRow{applied: AppliedLabel{Namespace: key[0], Value: key[1]}}
			tallies[key] = row
		}
		testimony := m.voteRowEvidence(excl, engine, graph, v, postTags)
		if testimony.bodMass > 0 {
			// BoD parks outside the row's scored evidence until the
			// finalize pass caps it (ticket 11).
			if testimony.ev.R > 0 {
				row.bodR += testimony.bodMass
			}
			if testimony.ev.W > 0 {
				row.bodW += testimony.bodMass
			}
		} else {
			row.evidence = row.evidence.Add(testimony.ev)
			if v.Agree && (v.VoterPubkey == m.self || policy.Vouched[v.VoterPubkey] || flaggerCarriesBelief(engine, v.VoterPubkey, v.Value, postTags)) {
				row.scoredBeliever = true
				if policy.Vouched[v.VoterPubkey] {
					row.vouchedBeliever = true
				}
				// The gate's own-voice leg (ticket 03): this viewer's
				// agree verdict IS their voice on the row — the same
				// rule the carrier loop applies to the viewer's own
				// label above. A stranger's agree never opens anything.
				if v.VoterPubkey == m.self {
					row.viewerBeliever = true
				}
			}
		}
		if !v.Agree && !excludedForAny(excl, v.VoterPubkey, postTags) {
			if disagrees[key] == nil {
				disagrees[key] = map[string]bool{}
			}
			disagrees[key][v.VoterPubkey] = true
		}
	}
	for _, row := range tallies {
		// The finalize pass (ticket 11): once real scored evidence
		// exists, BoD's share of the row is capped at that mass — half
		// the row's total evidence, "beyond that further unscored
		// carriers add nothing" — while a pure-BoD row keeps its mass
		// for the prompt tier and merely stays un-appliable (the
		// believer gate in appliesTally).
		if bod := row.bodR + row.bodW; bod > 0 {
			scored := row.evidence.R + row.evidence.W
			if scored > 0 && bod > scored {
				scale := scored / bod
				row.bodR *= scale
				row.bodW *= scale
			}
			row.evidence.R += row.bodR
			row.evidence.W += row.bodW
		}
		row.applied.Tally = row.evidence.P()
		row.applied.DisagreeCount = len(disagrees[[2]string{row.applied.Namespace, row.applied.Value}])
	}
	// The cross-camp gate (network-resilience ticket 03): a row acts
	// only when its scored believers include a pair whose pair history
	// says they habitually disagree with each other, or the viewer's
	// own voice is among them. One camp's word tops out at prompt -
	// the same bridge rule community's prominent tier runs, transposed
	// to flags (community/bridge.go's floors: a pair counts when their
	// co-rated history reaches five and the Laplace-smoothed conflict
	// rate reaches one half). The pair lookup consults only stats the
	// carrier fusion already memoized — exactly the pairs that shared
	// this row's evidence.
	m.crossCampGate(tallies, believerKeys, func(a, b string) ([2]int, bool) {
		stats, ok := pairMemo[[2]string{a, b}]
		return stats, ok
	})

	// The structure-scaled carrier rule's row inputs (moderation-
	// standing ticket 03): the target's standing, resolved once, and
	// each row's corroboration mass — the row's total evidence mass
	// minus its single largest non-vouch carrier contribution. The
	// carrier contributions are the pre-fusion per-carrier evidence
	// recorded in carrierRows (votes already joined the row's evidence
	// by here; the subtraction is over carrier voices only, so a
	// flagger's own agree-vote on their own label counts as THEIR
	// voice and is excluded from the corroboration sum whenever their
	// label IS the row's largest contribution).
	established, _ := engine.StructuralStanding(author)
	for _, row := range tallies {
		row.establishedTarget = established
		if !established {
			continue
		}
		carriers := carrierRows[[2]string{row.applied.Namespace, row.applied.Value}]
		largest := 0.0
		for _, c := range carriers {
			if c.excluded || c.vouched {
				continue // only non-vouch carrier voices compete as "the max voice"
			}
			if mass := c.contrib.ev.Mass(); mass > largest {
				largest = mass
			}
		}
		row.corroboratingMass = row.evidence.Mass() - largest
	}
	return tallies, trusted, untrusted, nil
}

// crossCampGate is the gate pass every tally builder shares: the
// viewer's own voice among a row's scored believers opens the gate
// outright; otherwise a pair of believers whose co-flag history shows
// habitual dissent does. lookup answers one labeler pair's
// (coRated, conflicts) stat — the post tally consults only pairs its
// carrier fusion memoized, while a builder that runs no carrier fusion
// (community tags) fetches the store stat on demand through the same
// seam.
func (m *Moderation) crossCampGate(tallies map[[2]string]*tallyRow, believers map[[2]string][]string, lookup func(a, b string) ([2]int, bool)) {
	for key, row := range tallies {
		pool := believers[key]
		if row.viewerBeliever {
			row.crossCampBelievers = true
			continue
		}
		gate := false
		for i, a := range pool {
			for _, b := range pool[i+1:] {
				lo, hi := a, b
				if lo > hi {
					lo, hi = hi, lo
				}
				stats, ok := lookup(lo, hi)
				if !ok {
					continue
				}
				coRated, conflicts := stats[0], stats[1]
				if coRated >= 5 && float64(conflicts+1)/float64(coRated+2) >= 0.5 {
					gate = true
					break
				}
			}
			if gate {
				break
			}
		}
		row.crossCampBelievers = gate
	}
}

// postTags resolves the moderated post's topical domains: every hashtag
// it carries (ticket 10's all-tag domain leg, not just the first
// hashtag the author happened to list). Empty for anything the note
// store cannot resolve (a wiki-revision label target, a pruned post, an
// untagged note) — the domain legs go quiet there rather than guessing
// domains.
func (m *Moderation) postTags(ctx context.Context, postID string) []string {
	if m.notes == nil {
		return nil
	}
	n, err := m.notes.Get(ctx, postID)
	if err != nil {
		return nil
	}
	return n.Tags
}

// composedFlaggingOpinion is one person's composed trust opinion for
// flagging judgment on one (value, domain tags) — ticket 10's
// confidence-weighted mixture over the legs that exist:
//
//   - the general leg: the more assertive of overall trust and the
//     accrued flag axis (an accrued standing overrides a weak general
//     read, never stacks with it);
//   - the value leg: their flag:<value> axis, when it exists;
//   - the domain legs: their flag:tag/<tag> axes for the moderated
//     post's tags — ALL of them now, not just the first hashtag — or,
//     for an off-topic/<tag> value, the flagged tag itself, which is
//     the domain the flag's own value names.
//
// Each present leg is weighted by its confidence c = 1−u and the
// mixture is componentwise-normalized: a thin opinion moves the figure
// as little as its evidence deserves, a thick specific position pulls
// as its mass thickens. The old fixed 0.7 value shrink and 0.5 domain
// blend let one thin axis vote swing a strong flagger's weight as much
// as thirty thick ones — the measured H2 defect this replaces. Absent
// legs stay whole; a single-leg composition is that leg unchanged,
// which is what keeps the apply-cut anchors (a lone strongly-trusted
// flag still lands on labelApplyP) and every ticket-09 pin alive.
// Shared by labelContribution and voteRowEvidence so a vote is
// discounted exactly like the flag it endorses — ticket 09's
// vote ≡ flag rule at every trust level.
func composedFlaggingOpinion(engine *wot.WoTEngine, who, value string, postTags []string) (b, d, u float64, found bool) {
	type leg struct {
		b, d, u, w float64
	}
	legs := []leg{}
	ob, od, ou, oFound := fusedOpinion(engine, "", who)
	gb, gd, gu, gFound := fusedOpinion(engine, trustTag, who)
	if gFound && (!oFound || gb+wot.BaseRate*gu > ob+wot.BaseRate*ou) {
		legs = append(legs, leg{gb, gd, gu, 1 - gu})
	} else if oFound {
		legs = append(legs, leg{ob, od, ou, 1 - ou})
	}
	if vb, vd, vu, vFound := fusedOpinion(engine, fmt.Sprintf(valueTrustFmt, value), who); vFound {
		legs = append(legs, leg{vb, vd, vu, 1 - vu})
	}
	domains := postTags
	if tag, ok := OffTopicTag(value); ok {
		domains = []string{tag}
	}
	for _, tag := range domains {
		if tag == "" {
			continue
		}
		if gb, gd, gu, gFound := fusedOpinion(engine, tagAxis(tag), who); gFound {
			legs = append(legs, leg{gb, gd, gu, 1 - gu})
		}
	}
	if len(legs) == 0 {
		return 0, 0, 0, false
	}
	total := 0.0
	for _, l := range legs {
		total += l.w
	}
	if total <= 0 {
		// Every leg fully uncertain (u = 1): the figure is honest
		// uncertainty, not a number worth blending.
		return 0, 0, 1, true
	}
	for _, l := range legs {
		b += l.b * l.w / total
		d += l.d * l.w / total
		u += l.u * l.w / total
	}
	return b, d, u, true
}

// flaggerCarriesBelief reports whether the person's COMPOSED flagging
// opinion for one (value, domain tags) carries belief mass — the
// trusted split's and the believer gate's rule after ticket 10: under
// the confidence mixture, a person's testimony counts when their
// composed opinion would move a read (bT > 0), which for the self is
// true by construction. An accrual-built flag axis (a flagger whose
// endorsements earned standing) is scored belief exactly like an
// overall opinion is.
func flaggerCarriesBelief(engine *wot.WoTEngine, who, value string, postTags []string) bool {
	bT, _, _, found := composedFlaggingOpinion(engine, who, value, postTags)
	return found && bT > 0
}

// labelAgeFactor is the evidence multiplier for one assertion's age
// (ticket 13): 0.5^(days/180) in whole days. A zero timestamp means a
// store that cannot supply the time — factor 1, never a fabricated
// epoch claim (the hidden log's own rule).
func (m *Moderation) labelAgeFactor(createdAt int64) float64 {
	if createdAt <= 0 {
		return 1
	}
	days := math.Floor(m.now().Sub(time.Unix(createdAt, 0)).Hours() / 24)
	if days <= 0 {
		return 1
	}
	return math.Pow(0.5, days/labelHalfLifeDays)
}

// labelEvidence is one carrier's classified contribution to a (post,
// value) row: the evidence itself, the display weight, and — when the
// evidence is the follow graph's benefit of the doubt rather than real
// discounted testimony — that pseudo-evidence's mass, so the tally can
// cap BoD's share of a row and gate the apply tier on scored belief
// (ticket 11).
type labelEvidence struct {
	ev      wot.Evidence
	weight  float64
	bodMass float64
}

// labelEvidenceFor is one labeler's classified evidence toward one
// (post, value) label: their flag — one flagEvidenceMass assertion that
// the post carries the value — discounted by this node's trust opinion
// of their flagging judgment (Def 14.6), with the returned weight kept
// for the mod panel's "how much did this labeler's word count" read.
// The trust opinion is composedFlaggingOpinion's confidence-weighted
// mixture (ticket 10). The viewer's own labels and the post author's
// own-content claims are full undiscounted assertions; a wholly
// unscored in-graph flagger gets the follow graph's benefit of the
// doubt as pseudo-evidence, heavier closer — flagged as bodMass so the
// row can cap it (ticket 11); outside the graph, nothing — consensus
// from strangers never outranks this node's own reading.
//
// The exclusion gate (moderation-ux ticket 05) sits above every leg:
// an excluded flagger weighs zero here, wherever their standing would
// otherwise have come from — overall trust, accrued flag axes, benefit
// of the doubt. The self and author branches above it stay: own labels
// are pre-gate by construction, and an excluded author's own-content
// claim is gated with the rest (the switch mutes the person's
// moderation voice, not just their third-party verdicts).
func (m *Moderation) labelEvidenceFor(excl flaggerExclusions, engine *wot.WoTEngine, graph map[string]int, l repository.PostLabel, author string, postTags []string) labelEvidence {
	if excludedForAny(excl, l.LabelerPubkey, postTags) {
		return labelEvidence{}
	}
	// The assertion ages (ticket 13): the row-side evidence fades on a
	// 180-day half-life whatever the flagger's standing — a stale flag
	// is a stale reading.
	factor := m.labelAgeFactor(l.CreatedAt)
	if l.LabelerPubkey == m.self || (author != "" && l.LabelerPubkey == author) {
		return labelEvidence{ev: wot.Evidence{R: flagEvidenceMass * factor}, weight: factor}
	}
	bT, dT, uT, found := composedFlaggingOpinion(engine, l.LabelerPubkey, l.Value, postTags)
	if !found {
		// Benefit of the doubt: an unscored flagger inside the follow
		// graph contributes small pseudo-evidence, heavier the closer —
		// real distrust evidence (a scored opinion of noise) never gets
		// floored up to this. It ages with the assertion like any other.
		if dist, in := graph[l.LabelerPubkey]; in && dist > 0 {
			mass := (benefitOfDoubtMass / float64(dist)) * factor
			return labelEvidence{ev: wot.Evidence{R: mass}, weight: mass, bodMass: mass}
		}
		return labelEvidence{}
	}
	return labelEvidence{ev: wot.DiscountOpinion(bT, dT, uT, wot.Evidence{R: flagEvidenceMass * factor}), weight: bT}
}

// voteRowEvidence is one vote's read-time testimony toward the (post,
// value) tally row (ticket 09): the same Discount(trust, unit) rule a
// flag goes through — vote ≡ flag at every trust level, direction set by
// agree/disagree, the same composed opinion (composedFlaggingOpinion)
// and the same benefit of the doubt for an unscored in-graph voter. The
// exclusion gate zeroes an excluded voter like an excluded flagger: the
// switch stops their moderation voice, votes included. This node's own
// vote is a full undiscounted unit either way — the viewer's own verdict
// is the one input to their own filtering that needs no trust
// mediation. The returned mass lands in the row's evidence untouched;
// direction is carried in the evidence itself (R for agree, W for
// disagree).
func (m *Moderation) voteRowEvidence(excl flaggerExclusions, engine *wot.WoTEngine, graph map[string]int, vote repository.FlagVote, postTags []string) labelEvidence {
	if excludedForAny(excl, vote.VoterPubkey, postTags) {
		return labelEvidence{}
	}
	// The verdict ages with its assertion (ticket 13): vote ≡ flag, so
	// a vote decays exactly like the flag it would have been.
	factor := m.labelAgeFactor(vote.CreatedAt)
	if vote.VoterPubkey == m.self {
		if vote.Agree {
			return labelEvidence{ev: wot.Evidence{R: voteRowUnit * factor}, weight: factor}
		}
		return labelEvidence{ev: wot.Evidence{W: voteRowUnit * factor}}
	}
	bT, dT, uT, found := composedFlaggingOpinion(engine, vote.VoterPubkey, vote.Value, postTags)
	if !found {
		if dist, in := graph[vote.VoterPubkey]; in && dist > 0 {
			// Benefit of the doubt, direction carried: an unscored
			// in-graph voter's vote weighs what their flag would.
			mass := (benefitOfDoubtMass / float64(dist)) * factor
			if vote.Agree {
				return labelEvidence{ev: wot.Evidence{R: mass}, weight: mass, bodMass: mass}
			}
			return labelEvidence{ev: wot.Evidence{W: mass}, weight: mass, bodMass: mass}
		}
		return labelEvidence{}
	}
	if vote.Agree {
		return labelEvidence{ev: wot.DiscountOpinion(bT, dT, uT, wot.Evidence{R: voteRowUnit * factor}), weight: bT}
	}
	return labelEvidence{ev: wot.DiscountOpinion(bT, dT, uT, wot.Evidence{W: voteRowUnit * factor}), weight: bT}
}

// fusedOpinion reads one (axis, target) position from the engine as a
// full opinion. GetOpinion's (P, u) recovers b exactly — P = b + a·u
// under the engine's single base rate — so nothing is lost by not
// exporting the counts.
func fusedOpinion(engine *wot.WoTEngine, tag, nodeID string) (b, d, u float64, found bool) {
	p, u, ok := engine.GetOpinion(tag, nodeID)
	if !ok {
		return 0, 0, 0, false
	}
	b = p - wot.BaseRate*u
	return b, 1 - u - b, u, true
}

// carriesBelief reports whether this node's fused overall opinion of
// nodeID holds any belief mass — the trusted/untrusted split's rule
// after ticket 05 retired flagThreshold: under fusion a labeler's flag
// counts at all exactly when bT > 0 (belief mass in the discount pulls
// the label above the base rate), and a stranger or pure-distrust
// opinion (bT = 0) never does.
func carriesBelief(engine *wot.WoTEngine, nodeID string) bool {
	p, u, found := engine.GetOpinion("", nodeID)
	return found && p > wot.BaseRate*u
}

// followGraph computes the viewer's follow graph distances out to two
// hops: 1 for a direct follow, 2 for a friend-of-friend. The
// benefit-of-the-doubt term's whole world — beyond two hops the weight
// (0.03/3) is below anything the prompt tier could ever see from
// realistic flag counts, so the walk stops there.
// graphCacheTTL bounds the followGraph cache's freshness on the path the
// OnFollowsChanged hook does not fire on: an ingested other-party follow
// edition changes second-degree reach without a local add/remove. One
// rebuild per window costs 1 + |follows| queries instead of that per
// note; a live flag arriving mid-window may see the graph one window
// stale, the same staleness every trust read's snapshot already carries.
var graphCacheTTL = 15 * time.Second

// followGraph returns the two-degree follow graph (self's follows at
// distance 1, their follows at distance 2) that the flagging-tally's
// benefit-of-the-doubt term and person-flag leg weight by. Memoized:
// the walk is 1 + |follows| SQL queries per call, and the posts ingest
// leg reaches it once per delivered note — uncached, a 1,000-author
// roster turns every ingested post into 1,001 queries (the world-scale
// run's profile: followGraph 6.5s CPU, ListFollowing 6.6s, on the
// ingest hot path). The cache invalidates on the follow module's
// OnFollowsChanged (wired in Provision) and ages out on graphCacheTTL.
func (m *Moderation) followGraph(ctx context.Context) map[string]int {
	if m.follows == nil {
		return nil
	}
	m.graphMu.Lock()
	if m.graphCache != nil && m.now().Sub(m.graphBuilt) < graphCacheTTL {
		g := m.graphCache
		m.graphMu.Unlock()
		return g
	}
	m.graphMu.Unlock()

	graph := m.buildFollowGraph(ctx)

	m.graphMu.Lock()
	// Store only if no invalidation landed while the walk ran: a
	// follow change mid-walk means the graph we just built is already
	// stale — leaving the cache empty makes the next caller rebuild
	// against the new edges.
	if m.graphCache == nil || m.graphBuilt.IsZero() || m.now().Sub(m.graphBuilt) < graphCacheTTL {
		m.graphCache = graph
		m.graphBuilt = m.now()
	}
	m.graphMu.Unlock()
	return graph
}

// buildFollowGraph is followGraph's uncached walk, the original shape:
// one List per first-degree edge, one per second-degree candidate, one
// failing read never fails the graph.
func (m *Moderation) buildFollowGraph(ctx context.Context) map[string]int {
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

// invalidateFollowGraph drops the cached two-degree graph: the follow
// module's OnFollowsChanged listener and Provision's teardown both call
// it, so the next flag read rebuilds against the current edges.
func (m *Moderation) invalidateFollowGraph() {
	m.graphMu.Lock()
	m.graphCache = nil
	m.graphBuilt = time.Time{}
	m.graphMu.Unlock()
}

// handleFriendFlags lists flags on followed authors' posts by labelers this
// node trusts. The legacy operation and response names stay wire-compatible;
// their relationship source is now self's public follow list. Iteration over
// the label table is weighted in Go, never in SQL.
func (m *Moderation) handleFriendFlags(ctx context.Context, req FriendFlagsRequest) (FriendFlagsResponse, error) {
	followed, err := m.follows.List(ctx, m.self)
	if err != nil {
		return FriendFlagsResponse{}, err
	}
	if len(followed) == 0 {
		return FriendFlagsResponse{Flags: []FriendFlag{}}, nil
	}

	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return FriendFlagsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}

	// The flagger-influence gate (moderation-ux ticket 05): an excluded
	// flagger's labels never surface here — this is the trusted-voices
	// prompt surface, and the switch means their verdicts stop moving
	// this viewer. The labels listed here span every post a followed
	// author wrote, so no single topical domain exists to consult:
	// only the everywhere scope can gate this surface (a per-tag
	// exclusion keeps the flags visible in the per-post reads where the
	// domain is known).
	excl := m.loadFlaggerExclusions(ctx)

	out := FriendFlagsResponse{Flags: []FriendFlag{}}
	// One labels-by-post-author lookup per followed author, trust-weighted
	// here rather than in SQL.
	for _, pubkey := range followed {
		labels, err := m.notes.ListLabelsByPostAuthor(ctx, pubkey)
		if err != nil {
			return FriendFlagsResponse{}, err
		}
		for _, l := range labels {
			if excl.excluded(l.LabelerPubkey, "") {
				continue
			}
			// No self-labeler special-case here, unlike handlePostLabels:
			// this surface exists to prompt a trust decision the viewer
			// hasn't made yet, and their own flag is a decision they
			// already made — it prompts nothing.
			if l.LabelerPubkey == m.self {
				continue
			}
			// A stranger's or distrusted labeler's flag never surfaces here
			// — belief mass in the viewer's fused opinion of the labeler is
			// exactly what lets their testimony move a read (ticket 05).
			if !carriesBelief(engine, l.LabelerPubkey) {
				continue
			}
			out.Flags = append(out.Flags, FriendFlag{
				FriendPubkey:  pubkey,
				LabelerPubkey: l.LabelerPubkey,
				Label:         l,
			})
		}
	}
	return out, nil
}

// handleVote answers the middle tier's question (wayfinder ticket 02):
// a signed, published kind:8825 agree/disagree verdict on one flagger's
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

	// Nostr timestamps have one-second resolution while a voter can reverse
	// twice in one second. SaveFlagVote correctly rejects stale events with
	// a strict created_at comparison, so make each new signed local verdict
	// strictly newer than the persisted one. This also survives a restart:
	// the ordering cursor is the delivered signed state, not a memory toggle.
	createdAt := m.now().Unix()
	priorVotes, err := m.notes.ListFlagVotes(ctx, req.PostID, req.Labeler, req.Namespace, req.Value)
	if err != nil {
		return VoteResponse{}, fmt.Errorf("moderation: list prior flag votes: %w", err)
	}
	for _, vote := range priorVotes {
		if vote.VoterPubkey == m.self && vote.CreatedAt >= createdAt {
			createdAt = vote.CreatedAt + 1
		}
	}

	payload, err := json.Marshal(voteVerdict{Agree: req.Agree})
	if err != nil {
		return VoteResponse{}, fmt.Errorf("moderation: marshal vote: %w", err)
	}
	evt := nostr.Event{
		PubKey:    m.self,
		Kind:      KindVote,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(createdAt),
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
	// Apply before publishing. The other order strands a vote: a successful
	// publish followed by a failed local apply leaves the kind:8825 on the
	// wire while the op errors — and own events are skipped on ingestion, so
	// the vote never materializes locally. Applying first keeps local
	// failure wire-silent; publish failure still counts the vote locally
	// and returns Published:false, the same successful-but-unpublished rule
	// every write op here carries.
	if err := m.applyVote(ctx, evt, voteEvidenceFor(req.Agree)); err != nil {
		return VoteResponse{}, err
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return VoteResponse{Published: false, FlaggerTrust: m.currentFlagTrust(ctx, req.Labeler)}, nil
	}
	return VoteResponse{Published: true, FlaggerTrust: m.currentFlagTrust(ctx, req.Labeler)}, nil
}

// voteVerdict is the kind:8825 event's content JSON.
type voteVerdict struct {
	Agree bool `json:"agree"`
}

// voteEvidenceFor is one vote's testimony shape (ticket 05): agreeing
// is r-evidence on the flagger, disagreeing is w-evidence to the same
// mass — real Dirichlet accrual replacing the old additive lean step.
func voteEvidenceFor(agree bool) wot.Evidence {
	if agree {
		return wot.Evidence{R: voteEvidenceMass}
	}
	return wot.Evidence{W: voteEvidenceMass}
}

// applyVote applies one vote event's effects locally: the flagger's
// flagging-trust accrues on all three axes — overall, value, and the
// moderated post's topical domain (per-domain distrust: being voted
// down about spiders prices one's spider judgment, not one's politics)
// — and on agree the voter's own label row lands too (the label applies
// for the voter). delta is the evidence this node credits the vote
// with: full voteEvidenceFor mass for this node's own vote, the vote
// discounted by this node's trust opinion of the voter for a foreign
// one (Def 14.6 — the old flagThreshold gate and foreignVoteScale
// curve retired; a stranger the discount zeroes never lands). The
// voter's own judgment-skill accrual is gone (ticket 09 / M7): standing
// now accrues only through scoreVoterAlignment's comparisons — explicit
// against this node's own vote, implicit against the trust-weighted
// direction of the other known votes.
func (m *Moderation) applyVote(ctx context.Context, evt nostr.Event, delta wot.Evidence) error {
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
	if labeler == evt.PubKey {
		// Voting on your own flag is not a verdict: the flagger's own
		// label already carries their full unit, and a self-agree would
		// double-count it in the row (ticket 09). votePerson refuses
		// self-votes the same way; a foreign node's self-vote event is
		// skipped rather than failed so ingest never loops on it.
		if evt.PubKey == m.self {
			return fmt.Errorf("moderation: cannot vote on your own flag")
		}
		return nil
	}

	// A kind-8825 event anchors either a post label or a person label.
	// Route the person form to its own vote store; treating its original
	// event id as a post id silently dropped every foreign person vote.
	if lookup, ok := m.notes.(repository.PersonLabelEventLookup); ok {
		if person, err := lookup.PersonLabelByEvent(ctx, postID); err == nil {
			return m.applyPersonVote(ctx, evt, person.SubjectPubkey, delta)
		}
	}

	// The exclusion gate rides the vote too (ticket 09): an excluded
	// voter's verdict accrues nothing on the flagger — the switch stops
	// their moderation voice, votes included. The vote itself is still
	// persisted (a fact), and scoreVoterAlignment skips an excluded
	// castVoter below; the row-side half of the gate lives in
	// voteRowEvidence. The domain accrual prices the flagger's judgment
	// in EVERY domain the post carries (ticket 10), matching the
	// all-tag legs the read blends.
	postTags := m.postTags(ctx, postID)
	if !excludedForAny(m.loadFlaggerExclusions(ctx), evt.PubKey, postTags) {
		if err := m.adjustFlagTrust(ctx, labeler, trustTag, delta); err != nil {
			return err
		}
		if err := m.adjustFlagTrust(ctx, labeler, fmt.Sprintf(valueTrustFmt, value), delta); err != nil {
			return err
		}
		for _, tag := range postTags {
			if err := m.adjustFlagTrust(ctx, labeler, tagAxis(tag), delta); err != nil {
				return err
			}
		}
	}
	// (Ticket 09 / M7 removed the voter's own judgment-skill accrual
	// from here: positive-only act-count evidence about the voter
	// themselves had no Jøsang grounding once the retired community and
	// wiki precedents were gone. Voter standing now accrues only
	// through scoreVoterAlignment's comparisons, explicit and implicit.)
	// The verdict itself persists (subjective-logic ticket 14): before
	// that ticket a vote only ever existed as the momentary WoT-evidence
	// write above, never as a queryable fact — there was no way to ask
	// "what did everyone vote on this flag" later. This is what makes
	// retroactive voter-accuracy scoring and the read-time vote-to-row
	// join possible.
	castVote := repository.FlagVote{
		PostID:        postID,
		LabelerPubkey: labeler,
		Namespace:     namespace,
		Value:         value,
		VoterPubkey:   evt.PubKey,
		Agree:         verdict.Agree,
		CreatedAt:     int64(evt.CreatedAt),
	}
	if err := m.notes.SaveFlagVote(ctx, castVote); err != nil {
		return fmt.Errorf("moderation: save flag vote: %w", err)
	}
	if err := m.scoreVoterAlignment(ctx, postID, labeler, namespace, value, postTags, evt.PubKey); err != nil {
		return err
	}

	// (Ticket 09 / M4 removed the agree label write: "the label applies
	// for the voter" was UI semantics, not a persisted own label row —
	// an agree endorsement is enough, and the write made endorse and
	// co-flag the same act at full strength. The vote's row-side mass
	// is computed at read time instead; see voteRowEvidence.)

	return nil
}

// scoreVoterAlignment is subjective-logic ticket 14's voter-accuracy fix:
// applyVote's existing skill accrual (voteSkillMass, above) rewards every
// cast vote equally, agree or disagree alike, with no regard for whether
// the vote was any good — a voter who always sides with a rival, or
// always rubber-stamps an ally, earns the identical judgment-skill as a
// careful one. This scores a voter's accuracy the one way ADR 0030
// allows: against THIS NODE'S OWN eventual vote on the same flag, never
// a network-wide majority (rating's "mechanism A" —
// EndorserAlignmentForTag / alignmentEvidence, endorsements.go — mirrored
// here on moderation's own axes and constant, not shared by reference).
//
// castVoter is whoever's vote just triggered this call (castVoter's own
// vote is already in the freshly-saved rows ListFlagVotes returns).
// Two cases, both reachable from the same two call sites applyVote
// already has (handleVote's own-vote path and the vote subscription's
// foreign-vote path):
//
//   - castVoter is this node itself: this node's own verdict on the flag
//     either just landed for the first time or just changed. Score every
//     OTHER currently known voter against it — this is the retroactive
//     leg: a voter who cast their vote before this node got around to
//     voting is not exempt, they are scored the moment a comparison
//     point exists.
//   - castVoter is someone else: score only that one arrival against
//     this node's already-cast vote (if any) — every other voter already
//     on file was scored when their own vote arrived (or will be, the
//     first case above, once this node votes), so re-scanning the whole
//     list here would double-count them for a vote they did not just
//     cast.
//
// If this node has not voted on the flag at all, the comparison point is
// the IMPLICIT verdict (ticket 09's M7 extension, which deliberately
// reverses ticket 14's no-implicit-verdicts ruling): the trust-weighted
// direction of the other known votes on the same flag, scored at
// implicitVoterAlignmentMass — weaker evidence than an explicit
// comparison, an accepted echo-reinforcement tradeoff recorded in
// moderation-ux ticket 09 and covered by the network-resilience
// echo-chamber scenarios. A thin or near-tied reference scores nothing.
func (m *Moderation) scoreVoterAlignment(ctx context.Context, postID, labeler, namespace, value string, postTags []string, castVoter string) error {
	votes, err := m.notes.ListFlagVotes(ctx, postID, labeler, namespace, value)
	if err != nil {
		return fmt.Errorf("moderation: list flag votes: %w", err)
	}
	var selfAgree bool
	selfVoted := false
	for _, v := range votes {
		if v.VoterPubkey == m.self {
			selfAgree, selfVoted = v.Agree, true
			break
		}
	}
	excl := m.loadFlaggerExclusions(ctx)
	if castVoter == m.self {
		if !selfVoted {
			return nil
		}
		for _, v := range votes {
			if v.VoterPubkey == m.self || v.VoterPubkey == "" {
				continue
			}
			if excludedForAny(excl, v.VoterPubkey, postTags) {
				continue // ticket 09: excluded voters contribute nothing, comparisons included
			}
			if err := m.applyVoterAlignment(ctx, v.VoterPubkey, value, postTags, v.Agree == selfAgree, voterAlignmentMass); err != nil {
				return err
			}
		}
		return nil
	}
	if selfVoted {
		for _, v := range votes {
			if v.VoterPubkey != castVoter {
				continue
			}
			if excludedForAny(excl, castVoter, postTags) {
				return nil // excluded castVoter: the row is recorded, but scores no comparison
			}
			return m.applyVoterAlignment(ctx, v.VoterPubkey, value, postTags, v.Agree == selfAgree, voterAlignmentMass)
		}
		return nil // castVoter's row vanished (shouldn't happen — just saved it)
	}
	return m.scoreImplicitAlignment(ctx, votes, value, postTags, castVoter)
}

// scoreImplicitAlignment scores one arriving voter against the implicit
// verdict: the trust-weighted direction of the other known votes on the
// same flag, each discounted the way the row assembly discounts votes
// (voteRowEvidence), with the same exclusion gate. Skipped when the
// reference is thin (less than one unit of total mass — a single vote is
// its own echo) or near-tied (no direction to compare against). Excluded
// voters contribute nothing in either role: the exclusion gate stops
// their moderation voice, votes included (ticket 09).
func (m *Moderation) scoreImplicitAlignment(ctx context.Context, votes []repository.FlagVote, value string, postTags []string, castVoter string) error {
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	excl := m.loadFlaggerExclusions(ctx)
	graph := m.followGraph(ctx)
	var reference wot.Evidence
	for _, v := range votes {
		if v.VoterPubkey == "" || v.VoterPubkey == castVoter {
			continue
		}
		reference = reference.Add(m.voteRowEvidence(excl, engine, graph, v, postTags).ev)
	}
	mass := reference.R + reference.W
	if mass < voteRowUnit || math.Abs(reference.R-reference.W) < 0.25*mass {
		return nil // thin or near-tied: no direction worth scoring against
	}
	implicitAgree := reference.R > reference.W
	var castVerdict *repository.FlagVote
	for i := range votes {
		if votes[i].VoterPubkey == castVoter {
			castVerdict = &votes[i]
			break
		}
	}
	if castVerdict == nil {
		return nil // castVoter's row vanished (shouldn't happen — just saved it)
	}
	if excludedForAny(excl, castVoter, postTags) {
		return nil // the gate stops their moderation voice entirely
	}
	return m.applyVoterAlignment(ctx, castVoter, value, postTags, castVerdict.Agree == implicitAgree, implicitVoterAlignmentMass)
}

// applyVoterAlignment writes one matched/mismatched comparison's evidence
// onto the voter's existing flag-family axes — the same legs
// adjustFlagTrust's callers already use (overall, value, and the post's
// topical domains, one axis per carried tag since ticket 10), so a
// voter's judgment skill is judged the same per-domain way a flagger's
// trustworthiness already is. mass is the comparison's testimony:
// voterAlignmentMass for an explicit comparison against this node's own
// vote, implicitVoterAlignmentMass for the trust-derived implicit one
// (ticket 09).
func (m *Moderation) applyVoterAlignment(ctx context.Context, voter, value string, postTags []string, matched bool, mass float64) error {
	ev := wot.Evidence{W: mass}
	if matched {
		ev = wot.Evidence{R: mass}
	}
	if err := m.adjustFlagTrust(ctx, voter, trustTag, ev); err != nil {
		return err
	}
	if err := m.adjustFlagTrust(ctx, voter, fmt.Sprintf(valueTrustFmt, value), ev); err != nil {
		return err
	}
	for _, tag := range postTags {
		if err := m.adjustFlagTrust(ctx, voter, tagAxis(tag), ev); err != nil {
			return err
		}
	}
	return nil
}

// adjustFlagTrust adds one vote's evidence to one flagging-trust axis
// and persists it in the WoT self vector so it survives restarts and
// rehydrates into every read. This is Dirichlet accrual (ticket 05),
// the old additive lean step retired: an agree's r and a disagree's w
// ADD to the stored counts, so the marginal P gain per vote shrinks as
// the mass thickens (the [0,1] clamp the old step needed is a property
// of the Beta lens now), and an agree-then-disagree history reads
// honestly contested — {r: 1, w: 1}, P at the base rate under real
// mass — never the clamped-zero "absence" the lean read fabricated.
// The write routes through rating's live evidence seam when the
// sibling is provisioned (trustSharer): the live engine stays in sync
// and the debounced trust-share broadcast fires, so a vote's movement
// reaches friends and followers the way a rating's does (the broadcast
// is change-triggered only — accrual written off the live path would
// sit unrouted in the store until some unrelated change re-fires it).
// Without rating, the direct store write keeps accrual working
// locally, unshipped until the next broadcast.
func (m *Moderation) adjustFlagTrust(ctx context.Context, flagger, tag string, delta wot.Evidence) error {
	if m.wotStore == nil || delta.Mass() == 0 {
		return nil
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}
	current, _ := engine.GetSelfEvidence(tag, flagger)
	next := current.Add(delta)
	if m.trust != nil {
		return m.trust.ApplyTaggedEvidence(ctx, tag, flagger, next)
	}
	return m.wotStore.SaveSelfRating(ctx, tag, flagger, next, time.Now())
}

// currentFlagTrust reads the flagger's overall flagging-trust axis.
func (m *Moderation) currentFlagTrust(ctx context.Context, flagger string) float64 {
	if m.wotStore == nil {
		return 0
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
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
// retractLabelByEvent retracts one label event this node holds, authored
// by retractor — the registry row first (the resurrect guard), then the
// row's deletion from whichever store held it. A label this node doesn't
// hold, or one authored by someone else, is a no-op: a deletion event is
// signed by its author and names their own labels (the rating
// ingestDeletion rule).
func (m *Moderation) retractLabelByEvent(ctx context.Context, eventID, retractor string, retractedAt int64) error {
	if m.notes == nil || eventID == "" {
		return nil
	}
	if err := m.notes.SaveRetractedLabel(ctx, eventID, retractor, retractedAt); err != nil {
		return fmt.Errorf("moderation: save retracted label: %w", err)
	}
	if _, err := m.notes.DeletePostLabelByEvent(ctx, eventID, retractor); err != nil {
		return fmt.Errorf("moderation: retract post label: %w", err)
	}
	if _, err := m.notes.DeleteMediaLabelByEvent(ctx, eventID, retractor); err != nil {
		return fmt.Errorf("moderation: retract media label: %w", err)
	}
	if _, err := m.notes.DeletePersonLabelByEvent(ctx, eventID, retractor); err != nil {
		return fmt.Errorf("moderation: retract person label: %w", err)
	}
	return nil
}

// UnflagRequest retracts the viewer's own label on one post (moderation-ux
// ticket 13): the signed kind:5 deletion names the original label event,
// the registry row lands, and the local row leaves the tally. A flag you
// cast is a reading of your feed, not a deletion of anyone's post.
type UnflagRequest struct {
	PostID    string `json:"postId"`
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
}

// UnflagResponse echoes the retraction's wire fate and whether a held
// row of the viewer's actually left (false for a flag this node never
// held — a retraction of nothing is not an error, unmute's rule).
type UnflagResponse struct {
	Published bool `json:"published"`
	Removed   bool `json:"removed"`
}

func (m *Moderation) handleUnflag(ctx context.Context, req UnflagRequest) (UnflagResponse, error) {
	if req.PostID == "" || req.Value == "" {
		return UnflagResponse{}, fmt.Errorf("moderation: postId and value are required")
	}
	if !validNamespace(req.Namespace) {
		return UnflagResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	rows, err := m.notes.ListLabels(ctx, req.PostID)
	if err != nil {
		return UnflagResponse{}, err
	}
	var own *repository.PostLabel
	for i := range rows {
		row := rows[i]
		if row.LabelerPubkey == m.self && row.Namespace == req.Namespace && row.Value == req.Value {
			own = &rows[i]
			break
		}
	}
	if own == nil {
		// Retracting nothing: the resulting set is the set the user
		// asked for either way (unmute's rule). Nothing to publish —
		// there is no event id to name.
		return UnflagResponse{Published: false, Removed: false}, nil
	}
	del := nostr.Event{
		PubKey:    m.self,
		Kind:      nostr.KindDeletion,
		CreatedAt: nostr.Timestamp(m.now().Unix()),
		Tags:      nostr.Tags{{"e", own.EventID}},
	}
	if err := m.identity.Sign(&del); err != nil {
		return UnflagResponse{}, fmt.Errorf("moderation: sign retraction: %w", err)
	}
	published := true
	if err := m.publish.Publish(ctx, del); err != nil {
		// The retraction still applies locally — the same
		// successful-but-unpublished rule every write op here carries.
		published = false
	}
	if err := m.retractLabelByEvent(ctx, own.EventID, m.self, m.now().Unix()); err != nil {
		return UnflagResponse{}, err
	}
	return UnflagResponse{Published: published, Removed: true}, nil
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
// pattern — post never imports moderation's package); the per-page
// batch lives beside it (FeedEffectsBatch, ticket 16's M8). All-zero
// with an empty detach set when the effects kill-switch is off.
func (m *Moderation) FeedEffects(ctx context.Context, postID string, mediaTagMode ...bool) (hidden, blurred, collapsed bool, detached map[string]bool) {
	tagMode := len(mediaTagMode) > 0 && mediaTagMode[0]
	detached = map[string]bool{}
	if !m.effectsEnabled(ctx) {
		return false, false, false, detached
	}
	tallies, _, _, err := m.tallyLabels(ctx, postID)
	if err != nil {
		return false, false, false, detached
	}
	note, err := m.notes.Get(ctx, postID)
	if err != nil {
		return false, false, false, detached
	}
	catalog := m.loadLabelPolicyCatalog(ctx)
	hidden, blurred, collapsed, detached = m.feedPresentationVerdicts(tallies, m.labelSuppressionsFor(ctx, postID), catalog, m.cwSelected(ctx), note)
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err == nil {
		hiddenByID := map[string]bool{postID: hidden}
		blurredByID := map[string]bool{postID: blurred}
		collapsedByID := map[string]bool{postID: collapsed}
		detachedByID := map[string]map[string]bool{postID: detached}
		m.connectedPresentationBatch(ctx, []network.Note{note}, engine, m.followGraph(ctx), m.loadFlaggerPolicy(ctx), catalog, hiddenByID, blurredByID, collapsedByID, detachedByID, tagMode)
		hidden, blurred, collapsed = hiddenByID[postID], blurredByID[postID], collapsedByID[postID]
	}
	return hidden, blurred, collapsed, detached
}

// FeedEffectsBatch is the per-page seam (moderation-ux ticket 16's M8):
// one trust-graph rehydration and one exclusion load for the whole
// page's worth of posts, with per-post verdicts that are IDENTICAL to
// the per-note path's (the same tally, the same apply rule, the same
// suppression and preference gates — feedVerdicts is the one core both
// read). The viewer-level settings also ride the page: one prefs read
// and one cw read per batch (ticket 02). Plain return types, the
// sibling-seam pattern: post never imports moderation's package. Posts
// whose tally fails read the zero verdict (render unfiltered), the
// per-note path's own failure shape.
func (m *Moderation) FeedEffectsBatch(ctx context.Context, postIDs []string, mediaTagMode ...bool) (map[string]bool, map[string]bool, map[string]bool, map[string]map[string]bool) {
	tagMode := len(mediaTagMode) > 0 && mediaTagMode[0]
	hidden := map[string]bool{}
	blurred := map[string]bool{}
	collapsed := map[string]bool{}
	detached := map[string]map[string]bool{}
	if !m.effectsEnabled(ctx) {
		return hidden, blurred, collapsed, detached
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return hidden, blurred, collapsed, detached
	}
	policy := m.loadFlaggerPolicy(ctx)
	catalog := m.loadLabelPolicyCatalog(ctx)
	cwVerdicts := m.cwSelected(ctx)
	graph := m.followGraph(ctx)
	pairMemo := map[[2]string][2]int{}
	labelRows, err := m.notes.ListLabelsForPosts(ctx, postIDs)
	if err != nil {
		return hidden, blurred, collapsed, detached
	}
	voteRows, err := m.notes.ListFlagVotesForPosts(ctx, postIDs)
	if err != nil {
		return hidden, blurred, collapsed, detached
	}
	hasEvidence := make(map[string]bool, len(labelRows)+len(voteRows))
	for _, row := range labelRows {
		hasEvidence[row.PostID] = true
	}
	for _, row := range voteRows {
		hasEvidence[row.PostID] = true
	}
	notes := make([]network.Note, 0, len(postIDs))
	for _, postID := range postIDs {
		if _, done := hidden[postID]; done {
			continue
		}
		note, noteErr := m.notes.Get(ctx, postID)
		if noteErr != nil {
			hidden[postID] = false
			blurred[postID] = false
			collapsed[postID] = false
			detached[postID] = map[string]bool{}
			continue
		}
		notes = append(notes, note)
		if !hasEvidence[postID] {
			hidden[postID] = false
			blurred[postID] = false
			collapsed[postID] = false
			detached[postID] = map[string]bool{}
			continue
		}
		tallies, _, _, err := m.tallyLabelsWithPolicy(ctx, policy, engine, graph, pairMemo, postID)
		if err != nil {
			hidden[postID] = false
			continue
		}
		if len(tallies) == 0 {
			hidden[postID] = false
			blurred[postID] = false
			collapsed[postID] = false
			detached[postID] = map[string]bool{}
			continue
		}
		h, b, c, d := m.feedPresentationVerdicts(tallies, m.labelSuppressionsFor(ctx, postID), catalog, cwVerdicts, note)
		hidden[postID] = h
		blurred[postID] = b
		collapsed[postID] = c
		detached[postID] = d
	}
	m.connectedPresentationBatch(ctx, notes, engine, graph, policy, catalog, hidden, blurred, collapsed, detached, tagMode)
	return hidden, blurred, collapsed, detached
}

// CommentEffects is the comment thread's read-side seam
// (comment-thread-curation.md): per-comment verdicts for the flags sort,
// identical in machinery to FeedEffects — the same tally, the same
// apply rule, the same suppression and preference gates — with one
// vocabulary difference: off-topic on a comment is a badge (a comment
// has no tag feed to detach from), so the detach tier folds into the
// marker set the caller renders. One trust rehydrate and one exclusion
// load per thread read, the batch path's own economics.
func (m *Moderation) CommentEffects(ctx context.Context, commentIDs []string) (map[string]bool, map[string]bool, map[string]string) {
	hidden := map[string]bool{}
	blurred := map[string]bool{}
	markers := map[string]string{}
	if !m.effectsEnabled(ctx) {
		return hidden, blurred, markers
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		return hidden, blurred, markers
	}
	policy := m.loadFlaggerPolicy(ctx)
	catalog := m.loadLabelPolicyCatalog(ctx)
	cwVerdicts := m.cwSelected(ctx)
	graph := m.followGraph(ctx)
	pairMemo := map[[2]string][2]int{}
	targets := make([]string, 0, len(commentIDs))
	for _, id := range commentIDs {
		if author, err := m.postAuthor(ctx, id); err == nil {
			targets = append(targets, author)
		}
	}
	m.loadStructuralFacts(ctx, engine, targets)
	for _, id := range commentIDs {
		tallies, _, _, err := m.tallyLabelsWithPolicy(ctx, policy, engine, graph, pairMemo, id)
		if err != nil {
			continue // the zero verdict renders unfiltered, the batch's own shape
		}
		note, noteErr := m.notes.Get(ctx, id)
		if noteErr != nil {
			continue
		}
		h, b, d := m.feedVerdicts(tallies, m.labelSuppressionsFor(ctx, id), catalog, cwVerdicts, note)
		if h {
			hidden[id] = true
			continue
		}
		if b {
			blurred[id] = true
		}
		for tag := range d {
			// Off-topic's detach has no comment-side target: the tag rides
			// the marker set as the badge the renderer shows.
			markers[id] = tag
		}
	}
	return hidden, blurred, markers
}

// labelSuppressionsFor reads one post's standing suppressions as a keyed
// set; a store without the verdict table yields an empty set (the
// suppression is an enhancement, never a load-bearing dependency).
func (m *Moderation) labelSuppressionsFor(ctx context.Context, postID string) map[[2]string]bool {
	out := map[[2]string]bool{}
	if m.notes == nil {
		return out
	}
	rows, err := m.notes.ListLabelSuppressionsForPost(ctx, postID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out[[2]string{row.Namespace, row.Value}] = true
	}
	return out
}

// feedVerdicts computes one post's acting verdicts from its tallies —
// the shared core of FeedEffects and FeedEffectsBatch, so the batched
// feed pass can never disagree with the per-note path about what
// applies. prefs and unblurred arrive pre-loaded: the batch loads them
// once per page (ticket 02), the per-note path per post — the verdicts
// are identical either way.
func (m *Moderation) feedVerdicts(
	tallies map[[2]string]*tallyRow,
	suppressed map[[2]string]bool,
	catalog *labelPolicyCatalog,
	cwVerdicts map[string]bool,
	note network.Note,
) (hidden, blurred bool, detached map[string]bool) {
	hidden, blurred, _, detached = m.feedPresentationVerdicts(tallies, suppressed, catalog, cwVerdicts, note)
	return hidden, blurred, detached
}

func (m *Moderation) feedPresentationVerdicts(
	tallies map[[2]string]*tallyRow,
	suppressed map[[2]string]bool,
	catalog *labelPolicyCatalog,
	cwVerdicts map[string]bool,
	note network.Note,
) (hidden, blurred, collapsed bool, detached map[string]bool) {
	hiddenByID := map[string]bool{}
	blurredByID := map[string]bool{}
	collapsedByID := map[string]bool{}
	detachedByID := map[string]map[string]bool{}
	for key, row := range tallies {
		if !appliesTally(row) || suppressed[key] {
			continue
		}
		policy := catalog.resolve(key[1], LabelTargetPost)
		if policy.Effect == EffectBlur && strings.HasPrefix(key[1], cwPrefix) && !cwBlursFor(cwVerdicts, key[1]) {
			continue
		}
		applyPresentationEffect(policy.Effect, key[1], policy, note, hiddenByID, blurredByID, collapsedByID, detachedByID)
	}
	detached = detachedByID[note.ID]
	if detached == nil {
		detached = map[string]bool{}
	}
	return hiddenByID[note.ID], blurredByID[note.ID], collapsedByID[note.ID], detached
}

// DetachedTags reports which tags read-time assembly should detach from
// one post: every applied-tier off-topic/<tag> label's tag. The
// dedicated entry point for readers that only untag (the wiki render
// path); the feed takes the full verdict from FeedEffects, of which
// this is the detach leg. Empty when the effects kill-switch is off.
func (m *Moderation) DetachedTags(ctx context.Context, postID string) map[string]bool {
	_, _, _, detached := m.FeedEffects(ctx, postID)
	return detached
}

// Subscriptions ingests every kind:1985 label carrying one of hyfae's three
// L namespaces that this node's namespace-scoped relay feed and engine see —
// its own (echoed back, redundantly with handleFlag's own save, which
// SaveLabel's created_at guard makes harmless) and everyone else's —
// into local storage, latest-per-(post, labeler) for e-targeted labels
// and latest-per-(subject, labeler) for p-targeted person labels
// (block-and-report ticket 02's routing, ingestedPersonLabel); and
// every kind:8825 vote, whose trust accrual applies only when this
// node trusts the voter (see applyVote's doc comment for the gate's
// reasoning).
//
// Both subscriptions are volume-gated on the emitter side (flood-control
// ticket 01): an unknown-trust sender's labels/votes are capped per
// EmissionWindow before they're ever stored — open-vocabulary label
// values in particular could otherwise let one pubkey concentrate
// unbounded rows on one post. The WoT weighting itself is still applied
// on read (handlePostLabels), never on ingest — the emission gate bounds
// how much a stranger can store, not what a trusted viewer sees.
// recordSenderFirstSeen records the sender's first-seen observation
// (moderation-standing ticket 01, ADR 0055 section 1). The row is keyed
// by pubkey and merged monotonically in SQL, so calling it on every
// arrival is safe; failure to record never blocks the ingest itself
// (the structural axis must not gate presence). Retractions
// (moderation-retractions) record nothing: a deletion is not an
// observation of new presence, and ticket 01's inertness rule says the
// row never rewinds.
func (m *Moderation) recordSenderFirstSeen(ctx module.Context, evt *nostr.Event) {
	if ctx.Store == nil {
		return
	}
	if err := ctx.Store.FirstSeen().RecordObservation(ctx, evt.PubKey, int64(evt.Kind), time.Now()); err != nil {
		ctx.Log.Error("moderation: record first-seen", "sender", evt.PubKey, "error", err)
	}
}

func (m *Moderation) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "moderation-labels",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{
					Kinds: []int{labels.Kind},
					// NIP-32's uppercase L is the namespace. Lowercase l
					// carries the open-vocabulary value, not its namespace,
					// so constraining it here would silently discard new
					// legitimate values. DeliverEvent applies this same
					// filter locally after the relay has applied it on the wire.
					Tags: nostr.TagMap{"L": {labels.NamespaceUGC, labels.NamespaceAnnotation, labels.NamespaceAppreciation}},
				}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				m.recordSenderFirstSeen(ctx, evt)
				if m.emission != nil && m.wotStore != nil {
					engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
					if err != nil {
						return err
					}
					score, _, known := engine.GetOpinion("", evt.PubKey)
					if !m.emission.Allow(evt.PubKey, int(evt.Kind), network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal) {
						return nil // over budget: an open-vocabulary label value must not let one pubkey concentrate unbounded rows on one post
					}
				}
				// The One parse routes an x target to media_labels, p to
				// person_labels, or e to post_labels. Parse's last-target-wins
				// rule guarantees exactly one route for a multi-target event.
				parsed := labels.Parse(*evt)
				// The label field cap (the sweep's security H3, ticket 01):
				// the l value and the content land verbatim in durable
				// rows; one byte check covers all three label routes.
				if !labels.WithinBudget(parsed.Value, parsed.Reason) {
					return nil // over the label byte cap: bulk, not prose
				}
				if media, ok := ingestedMediaLabel(parsed); ok {
					// The resurrect guard (ticket 13): a re-delivered
					// original whose event was retracted is dropped;
					// a NEW label event carries a fresh id and lands.
					retracted, err := ctx.Store.Notes().IsLabelRetracted(ctx, evt.ID)
					if err != nil {
						return err
					}
					if retracted {
						return nil
					}
					return ctx.Store.Notes().SaveMediaLabel(ctx, media)
				}
				if urlLabel, ok := ingestedURLLabel(parsed); ok {
					// The URL half of the label routes (the objects
					// feature): same orphan-tolerant rule, same
					// resurrect guard.
					retracted, err := ctx.Store.Notes().IsLabelRetracted(ctx, evt.ID)
					if err != nil {
						return err
					}
					if retracted {
						return nil
					}
					return ctx.Store.Notes().SaveURLLabel(ctx, urlLabel)
				}
				if pl, ok := ingestedPersonLabel(*evt, parsed); ok {
					retracted, err := ctx.Store.Notes().IsLabelRetracted(ctx, evt.ID)
					if err != nil {
						return err
					}
					if retracted {
						return nil
					}
					return ctx.Store.Notes().SavePersonLabel(ctx, pl)
				}
				label := labelFromEvent(parsed, evt.ID)
				if label.PostID == "" || label.LabelerPubkey == "" || !validNamespace(label.Namespace) || label.Value == "" {
					return nil // malformed or foreign-shaped label, nothing usable to record
				}
				retracted, err := ctx.Store.Notes().IsLabelRetracted(ctx, evt.ID)
				if err != nil {
					return err
				}
				if retracted {
					return nil
				}
				return ctx.Store.Notes().SaveLabel(ctx, label)
			},
		},
		{
			// Label retractions (moderation-ux ticket 13): a NIP-09
			// kind:5 deletion whose e-tags name label events THIS
			// AUTHOR's — the same own-author rule rating's retraction
			// ingestion runs — retracts each named label this node
			// holds: the registry row lands, the label row leaves its
			// store, and the resurrect guard above keeps a re-delivered
			// original from coming back. No trust accrual, no emission
			// budget: a retraction is a correction, not a signal.
			Name: "moderation-retractions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{5}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				// The e-tag cap (the sweep's security H2): same rationale
				// as the post handler's cap.
				etagCount := 0
				for _, tag := range evt.Tags {
					if len(tag) < 2 || tag[0] != "e" {
						continue
					}
					etagCount++
					if etagCount > 256 {
						break
					}
					if err := m.retractLabelByEvent(ctx, tag[1], evt.PubKey, int64(evt.CreatedAt)); err != nil {
						return err
					}
				}
				return nil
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
				m.recordSenderFirstSeen(ctx, evt)
				if m.emission != nil && m.wotStore != nil {
					voteEngine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
					if err != nil {
						return err
					}
					score, _, known := voteEngine.GetOpinion("", evt.PubKey)
					if !m.emission.Allow(evt.PubKey, int(evt.Kind), network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal) {
						return nil // over budget
					}
				}
				// A quarantined key's vouching is frozen, ADR 0041: a vote
				// from a key this viewer has flagged accrues nothing, while
				// the flagging-trust it already earned stays exactly where it
				// was. Frozen and not zero on purpose — an owner who migrates
				// or is believed again resumes rather than starting cold.
				flagged, err := m.Quarantined(ctx, evt.PubKey)
				if err != nil {
					return err
				}
				if flagged {
					return nil
				}
				// A foreign vote accrues on this node as the voter's unit
				// verdict discounted by this node's fused trust opinion
				// of the voter — distributed collaborative scoring with
				// local trust gating, the MergePeerCells philosophy. The old
				// flagThreshold floor and foreignVoteScale curve retired
				// (ticket 05): discounting is the gate-flavored scaling
				// all at once — a stranger (bT = 0) contributes exactly
				// nothing and a barely-trusted voter's record lands
				// proportionally thin, and the engine's own mass prune
				// drops whatever stays below real mass.
				engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
				if err != nil {
					return err
				}
				p, u, found := engine.GetOpinion("", evt.PubKey)
				if !found {
					return nil // stranger or pure distrust: bT = 0, the discount zeroes it anyway
				}
				var verdict voteVerdict
				_ = json.Unmarshal([]byte(evt.Content), &verdict)
				bT := p - wot.BaseRate*u
				delta := wot.DiscountOpinion(bT, 1-u-bT, u, voteEvidenceFor(verdict.Agree))
				if delta.Mass() == 0 {
					return nil // pure-distrust voter: nothing accrues, not even their label row
				}
				return m.applyVote(ctx, *evt, delta)
			},
		},
		{
			Name: "moderation-connected",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindModerationList, KindModerationLabelDefinition, KindModerationProposal, KindModerationDecision}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return m.ingestConnectedArtifact(ctx, evt)
			},
		},
		{
			// The vouch edition (moderation-standing ticket 05): every
			// author's replaceable vouch set, stored wholesale. Only the
			// SELF row feeds the policy read (loadVouches) - a foreign
			// 11005 gates nothing on this device.
			Name: "moderation-vouches",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindVouchList}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return m.ingestVouchList(ctx, evt)
			},
		},
		// The mute list rode a standing subscription until moderation-ux
		// ticket 08 took mutes local-only: nothing is published about a
		// mute, so there is no edition to ingest.
	}
}

// labelFromEvent builds the local storage representation of a signed
// kind:1985 NIP-32 label — the one place a nostr.Event becomes a
// repository.PostLabel, shared by handleFlag (this node's own) and
// Subscriptions' Handle (everyone else's), so the two paths can never
// drift apart on how a field or tag is derived. The parse itself lives
// in pkg/v3/labels (the extraction the ticket decided); this is the
// thin adapter from labels.Label to the repository's storage shape.
// eventID is the source event's id — the kind:5 retraction anchor
// (moderation-ux ticket 13).
func labelFromEvent(l labels.Label, eventID string) repository.PostLabel {
	return repository.PostLabel{
		PostID:        l.TargetID,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
		EventID:       eventID,
	}
}
