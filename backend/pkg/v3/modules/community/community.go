// Package community implements the fact-check vote on posts (ADR
// 0034): a per-viewer verdict on whether an attached wiki article
// belongs on a post, trust-weighted by the voter's fn:fact-checking
// standing with the viewer. Community notes (free-text annotations,
// kind 30005) were the module's original surface (sketch-gaps ticket
// 01) but were retired — ticket 11 — in favor of this one, article-
// backed check path: every correction becomes an attached article
// (post.attachContext, kind 30007), voted on here, with its own
// "Improve" escalation into the wiki editor instead of a free-text
// aside.
//
// The vote rides a public, non-replaceable kind:8823 event (ADR 0023's
// registry): e tags the post, the first p tag the article's author
// (whose fn:fact-checking standing the vote moves), the second p tag
// plus a d tag the attaching node and the article's dTag. Nothing
// about a vote ever touches the post itself — flags remain the sole
// post-moderation concept.
package community

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Community{})
}

// KindCheckVote is the public kind one fact-check vote rides (ADR
// 0023's registry, ADR 0034's design): one user's verdict on whether
// ONE fact check belongs to ONE post. 8823 continues the wiki block's
// 88xx neighborhood (8818 revisions, 8820 endorsements, 8822
// resolutions) — public, non-replaceable, never gift-wrapped: a vote
// is a broadcast judgment any client can tally itself.
const KindCheckVote = 8823

// The ADR 0030 ladder re-cut for check votes (ADR 0034), with
// community's own constants — moderation's values mirrored, not
// shared: the two ladders must be free to drift once real use says
// how loud a check vote is next to a flag.
const (
	// checkThreshold is the prominent tier's bar: a trusted carrier
	// (a single agreeing vote at/above this weight) or a net tally
	// at/above this — wot.DefaultConfig's own pruning threshold, the
	// same alignment flagThreshold keeps. Since subjective-logic
	// ticket 10 the bar is necessary but NOT sufficient: prominent
	// also asks for a cross-camp supporter pair (bridge.go), so a
	// check only one camp likes — however trusted — tops out at
	// plain.
	checkThreshold = 0.1
	// checkPromptThreshold is the plain tier's floor: below
	// checkThreshold but at/above this, the check shows without
	// fanfare. Below it, hidden — for this viewer, not for everyone.
	checkPromptThreshold = 0.03
	// checkVoteEvidenceMass is the testimony one check vote adds to the
	// check author's fn:fact-checking standing — Dirichlet accrual
	// (ticket 05): agreeing adds r, disagreeing adds w, and the
	// marginal P gain per vote shrinks as the mass thickens, the
	// anti-gamification behavior the old lean step's [0,1] clamp faked.
	checkVoteEvidenceMass = 1.0
	// checkVoteSkillMass is the practice testimony one cast vote adds
	// to the VOTER's own fn:fact-checking standing, positive-only.
	checkVoteSkillMass = 0.5
)

// factCheckingAxis is the expertise axis check votes accrue on — the
// carrier weight and the accrual both speak it, so the voter's past
// votes are exactly what makes their next vote count.
const factCheckingAxis = "fact-checking"

// checkTargetAttachment is the only voteable check target now that
// community notes are retired (ticket 11) — kept as a named constant,
// and CheckVote/checkKey keep carrying it, rather than collapsing the
// field: the stored vote rows and the wire event shape are unchanged,
// and a dropped column would need a migration for no behavioral gain.
const checkTargetAttachment = "attachment"

// The per-viewer visibility tiers, the ADR 0030 ladder's names.
const (
	tierHidden    = "hidden"
	tierPlain     = "plain"
	tierProminent = "prominent"
)

// Community is the module. All state is captured once, at Provision,
// from module.Context — nothing here is constructed or resolved on its
// own.
type Community struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	self     string
	// wotStore backs the per-viewer check-vote tally (ADR 0034):
	// rehydrated per read, the module's cold-path rule, so a trust
	// change takes effect on the next read without invalidation
	// plumbing. Nil in the storeless test shape — tallies then
	// degrade to self-votes only.
	wotStore repository.WoTRepository
	// legs backs ticket 10's bridge (bridge.go): the dependence
	// discount's (rater, rater) pairs and the author feedback's
	// (author, rater) pairs read ticket 09's co-rating legs. Nil in
	// the storeless test shape — an honest "no legs seen", which
	// yields the pre-ticket tally and never the prominent tier for
	// another's check.
	legs legsReader
	// trust is rating's live accrual seam, resolved at Provision the
	// moderation module's own trustSharer way: check votes move
	// fn:fact-checking axes through the engine that owns them, so
	// the movement reaches friends through the ordinary trust share.
	trust trustSharer
}

// trustSharer is the rating module's live self-vector write, resolved
// as a sibling so community never imports the rating package — the
// moderation module's identical seam, copied rather than shared for
// the same reason: no feature module imports another's package.
// ApplyTaggedEvidence is the accrual write (ticket 05): check votes
// carry real (r, w) counts now.
type trustSharer interface {
	ApplyTaggedEvidence(ctx context.Context, tag, target string, ev wot.Evidence) error
}

func (*Community) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "community",
		New: func() module.Module { return &Community{} },
	}
}

var (
	_ module.Provisioner = (*Community)(nil)
	_ module.Validator   = (*Community)(nil)
	_ module.Handler     = (*Community)(nil)
	_ module.Subscriber  = (*Community)(nil)
)

func (c *Community) Provision(ctx module.Context) error {
	c.publish = ctx.Publish
	c.notes = nil
	c.wotStore = nil
	c.legs = nil
	if ctx.Store != nil {
		c.notes = ctx.Store.Notes()
		c.wotStore = ctx.Store.WoT()
		// Any ratings-bearing store satisfies the one-method seam; a
		// store without ratings leaves the bridge silent rather than
		// failing Provision.
		if lr, ok := any(ctx.Store.Ratings()).(legsReader); ok {
			c.legs = lr
		}
	}
	c.trust = nil
	if anyMod, err := ctx.Module("rating"); err == nil {
		if t, ok := anyMod.(trustSharer); ok {
			c.trust = t
		}
	}
	c.identity = ctx.Identity
	c.self = ""
	if ctx.Identity != nil {
		c.self = ctx.Identity.Pubkey()
	}
	return nil
}

// Validate rejects a configuration that could never actually write or
// read a community note, before any module's background work begins.
func (c *Community) Validate() error {
	if c.self == "" {
		return fmt.Errorf("community: no identity configured")
	}
	if c.notes == nil {
		return fmt.Errorf("community: no store configured")
	}
	if c.publish == nil {
		return fmt.Errorf("community: no publisher configured")
	}
	return nil
}

// VoteRequest casts the caller's verdict on one fact check of one
// post (ADR 0034): should this attached article be connected to this
// post? Target is always "attachment" (see checkTargetAttachment's
// doc comment). Nothing about the post itself changes — flags stay
// the one post-moderation concept.
type VoteRequest struct {
	PostID string `json:"postId"`
	// Target is always "attachment".
	Target string `json:"target"`
	// CheckAuthor is the article's author — whose fn:fact-checking
	// standing the verdict moves.
	CheckAuthor string `json:"checkAuthor"`
	// Attacher and DTag name the attachment.
	Attacher string `json:"attacher"`
	DTag     string `json:"dTag"`
	Agree    bool   `json:"agree"`
}

// VoteResponse echoes the persisted vote and whether it reached the
// wire — the standard successful-but-unpublished result every write op
// here carries when the network send fails.
type VoteResponse struct {
	Vote      repository.CheckVote `json:"vote"`
	Published bool                 `json:"published"`
}

func (c *Community) Operations() []module.Operation {
	return []module.Operation{
		module.Op("vote", c.handleVote),
	}
}

// handleVote signs and publishes a kind:8823 verdict on one fact
// check of one post, then persists the vote row and applies its
// trust accrual locally. The attachment must be real and current —
// the same root-exists rule moderation's handleVote applies to its
// labels — and voting on your own check is rejected for the same
// reason: the axes the verdict moves would be your own.
func (c *Community) handleVote(ctx context.Context, req VoteRequest) (VoteResponse, error) {
	if req.PostID == "" || req.CheckAuthor == "" {
		return VoteResponse{}, fmt.Errorf("community: postId and checkAuthor are both required")
	}
	if req.Target != checkTargetAttachment {
		return VoteResponse{}, fmt.Errorf("community: target must be %q, got %q", checkTargetAttachment, req.Target)
	}
	if req.Attacher == "" || req.DTag == "" {
		return VoteResponse{}, fmt.Errorf("community: attacher and dTag are required on an attachment vote")
	}
	if req.CheckAuthor == c.self {
		return VoteResponse{}, fmt.Errorf("community: cannot vote on your own check")
	}
	if _, err := c.notes.Get(ctx, req.PostID); err != nil {
		return VoteResponse{}, fmt.Errorf("community: look up post %q: %w", req.PostID, err)
	}
	if err := c.checkExists(ctx, req); err != nil {
		return VoteResponse{}, err
	}

	payload, err := json.Marshal(voteVerdict{Agree: req.Agree})
	if err != nil {
		return VoteResponse{}, fmt.Errorf("community: marshal verdict: %w", err)
	}
	evt := nostr.Event{
		PubKey:    c.self,
		Kind:      KindCheckVote,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Tags: nostr.Tags{
			{"e", req.PostID},
			// The check's author: the article's author.
			{"p", req.CheckAuthor},
			// The attachment coordinates, the kind 8822 p/d spelling:
			// the article's dTag and the attaching node.
			{"d", req.DTag},
			{"p", req.Attacher},
		},
	}
	if err := c.identity.Sign(&evt); err != nil {
		return VoteResponse{}, fmt.Errorf("community: sign: %w", err)
	}

	vote := voteFromEvent(evt)
	if err := c.notes.SaveCheckVote(ctx, vote); err != nil {
		return VoteResponse{}, fmt.Errorf("community: save vote: %w", err)
	}
	if err := c.applyCheckVote(ctx, evt, checkVoteEvidenceFor(vote.Agree)); err != nil {
		return VoteResponse{}, err
	}
	if err := c.publish.Publish(ctx, evt); err != nil {
		return VoteResponse{Vote: vote, Published: false}, nil
	}
	return VoteResponse{Vote: vote, Published: true}, nil
}

// checkExists proves the voted-on attachment is real before anything
// is signed — the current-check rule moderation's handleVote applies
// to its labels: the (attacher, author, dTag) context row must exist.
func (c *Community) checkExists(ctx context.Context, req VoteRequest) error {
	contexts, err := c.notes.ListPostContext(ctx, req.PostID)
	if err != nil {
		return fmt.Errorf("community: list attachments: %w", err)
	}
	// The article coordinates, not the attacher: the connection voted
	// on is the fit between this article and this post, whoever
	// attached it here (checkKey's own rule).
	for _, pc := range contexts {
		if pc.AuthorPubkey == req.CheckAuthor && pc.DTag == req.DTag {
			return nil
		}
	}
	return fmt.Errorf("community: no attached article (%s, %s) on post %s", req.CheckAuthor, req.DTag, req.PostID)
}

// checkKey identifies one check of one post inside a tally map. An
// attachment check is keyed by the ARTICLE's coordinates — author
// plus dTag — never the attacher: attachment rows are node-local (each
// node records itself as the attacher), so a vote naming one node's
// attacher pubkey would never match another node's row for the same
// connection. The voted-on fit is between the article and the post;
// the attacher is provenance, not identity.
type checkKey struct {
	target      string
	checkAuthor string
	dTag        string
}

// checkTally is one check's per-viewer verdict.
type checkTally struct {
	tally float64
	tier  string
	// dissentersApproving carries ticket 10's author feedback (the
	// (author, rater) leg); no wire read surfaces it since ticket 11
	// retired community.list, its only exposure — display flavor
	// computed but currently unread.
	dissentersApproving []string
}

// checkVerdicts tallies every check of one post for THIS viewer
// (ADR 0034): each voter's weight is the viewer's fn:fact-checking
// expertise score for them — ExpertiseScore's global/per-tag 0.7
// blend, the rendezvous fn:contribution precedent, no new formula —
// with the viewer's own vote at weight 1. The net tally is agrees
// minus disagrees, each side fused with ticket 10's dependence
// discount over the co-rating legs (bridge.go: a clone chorus counts
// like one voice). The tier ladder is ADR 0030's, gated since ticket
// 10 by the bridge: prominent on the viewer's own check, or on a
// trusted carrier / threshold-reaching tally ONLY when the agreeing
// supporters include a pair of habitual dissenters (a check just one
// camp likes tops out at plain — the mf_core_scorer question, asked
// of a friend graph); plain at/above the prompt floor; hidden below.
// The author's own list additionally names their dissenters who
// approve (decision 11's (author, rater) leg, display flavor only).
// Never any post-level effect — the verdict describes the check's
// fit, not the post.
func (c *Community) checkVerdicts(ctx context.Context, postID string) (map[checkKey]checkTally, error) {
	var engine *wot.WoTEngine
	if c.wotStore != nil {
		var err error
		engine, err = wot.Rehydrate(ctx, c.wotStore)
		if err != nil {
			return nil, fmt.Errorf("community: rehydrate trust graph: %w", err)
		}
	}
	return c.checkVerdictsWith(ctx, engine, postID)
}

// checkVerdictsWith is checkVerdicts against a caller-supplied engine —
// the moderation module's tallyLabelsWith shape, so a batch read (the
// feed-card marker's) rehydrates the trust graph once for every post
// instead of once per post.
func (c *Community) checkVerdictsWith(ctx context.Context, engine *wot.WoTEngine, postID string) (map[checkKey]checkTally, error) {
	votes, err := c.notes.ListCheckVotes(ctx, postID)
	if err != nil {
		return nil, err
	}
	postTag := c.postPrimaryTag(ctx, postID)

	voters := make([]string, 0, len(votes))
	for _, v := range votes {
		voters = append(voters, v.VoterPubkey)
	}
	// The author is a legs endpoint too — dissentersOf asks for the
	// (author, rater) pairs.
	voters = append(voters, c.self)
	legs := bridgeLegs(ctx, c.legs, voters)

	type agg struct {
		agrees, disagrees []ballot
		trustedCarrier    bool
	}
	rows := map[checkKey]*agg{}
	for _, v := range votes {
		// Defends against a pre-ticket-11 "note" target row surviving
		// in storage from before community notes were retired: such a
		// row can never be cast again, but an old one lingering must
		// not silently join an attachment's tally under a stray key.
		if v.Target != checkTargetAttachment {
			continue
		}
		key := checkKey{target: v.Target, checkAuthor: v.CheckAuthor, dTag: v.DTag}
		a := rows[key]
		if a == nil {
			a = &agg{}
			rows[key] = a
		}
		w := c.checkWeight(engine, postTag, v.VoterPubkey)
		if v.Agree {
			a.agrees = append(a.agrees, ballot{voter: v.VoterPubkey, weight: w})
			if w >= checkThreshold {
				a.trustedCarrier = true
			}
		} else {
			a.disagrees = append(a.disagrees, ballot{voter: v.VoterPubkey, weight: w})
		}
	}

	out := make(map[checkKey]checkTally, len(rows))
	for key, a := range rows {
		agree := discountedSum(a.agrees, legs)
		disagree := discountedSum(a.disagrees, legs)
		tally := agree - disagree
		tier := tierHidden
		// The check's author always sees their own check — the note
		// author their note, the article author their article. The
		// ATTACHER does not get this: attaching is curation the
		// community's votes must be able to overrule (the
		// disagree-sink rule's whole point).
		ownCheck := key.checkAuthor == c.self
		// A trusted carrier's agree lifts the check toward prominent
		// only while the net tally stays positive — unlike a flag, a
		// check vote is a fit judgment that disagreement can sink: one
		// trusted upvote must not lock a check in over sustained
		// opposition (the disagree-sink rule, ADR 0034's own ask).
		qualified := (a.trustedCarrier && tally > 0) || tally >= checkThreshold
		// Ticket 10's bridge gate: prominent is the community's word
		// for "this belongs here", and one camp's word is not the
		// community's — the agreeing supporters must include a pair
		// whose co-rating history says they habitually dissent from
		// EACH OTHER (bridge.go). Without that pair, a well-supported
		// check reads plain: supported, and honestly so.
		if ownCheck || (qualified && crossCampSupporters(a.agrees, legs)) {
			tier = tierProminent
		} else if tally >= checkPromptThreshold {
			tier = tierPlain
		}
		row := checkTally{tally: tally, tier: tier}
		if ownCheck {
			row.dissentersApproving = dissentersOf(c.self, sortBallots(a.agrees), legs)
		}
		out[key] = row
	}
	return out, nil
}

// checkWeight is one voter's carrier weight in the viewer's tally:
// the viewer's fn:fact-checking expertise score for them (the axis's
// global and per-tag position blended at 0.7, ExpertiseScore's own
// formula), weight 1 for the viewer's own vote, 0 when the viewer has
// no fact-checking judgment of them at all — a stranger's vote is not
// evidence, the trustEndorseFloor rule.
func (c *Community) checkWeight(engine *wot.WoTEngine, postTag, voter string) float64 {
	if voter == c.self {
		return 1
	}
	if engine == nil {
		return 0
	}
	if w, found := engine.ExpertiseScore(factCheckingAxis, postTag, voter); found {
		return w
	}
	return 0
}

// applyCheckVote applies one vote event's effects locally (ADR 0034):
// the check author's fn:fact-checking standing accrues on the global
// axis and, when the post's primary tag resolves, the per-tag axis.
// delta is the evidence this node credits the vote with: full unit
// mass for this node's own vote, discounted by this node's trust
// opinion of the voter for a foreign one (Def 14.6 — the moderation
// applyVote shape; the old lean step and foreignCheckVoteScale curve
// retired with ticket 05). On the voter's own node the voter also
// accrues checkVoteSkillMass of positive testimony (voting is
// practice, and practice earns; the penalty side of a verdict stays
// on the check author). No label row is ever written: the tally reads
// the vote rows themselves, and a check vote must never touch the
// post.
func (c *Community) applyCheckVote(ctx context.Context, evt nostr.Event, delta wot.Evidence) error {
	var verdict voteVerdict
	if err := json.Unmarshal([]byte(evt.Content), &verdict); err != nil {
		return fmt.Errorf("community: parse vote: %w", err)
	}
	vote := voteFromEvent(evt)
	if vote.PostID == "" || vote.CheckAuthor == "" {
		return nil // malformed, nothing usable
	}

	postTag := c.postPrimaryTag(ctx, vote.PostID)
	globalTag, perTagTag := wot.ExpertiseTags(factCheckingAxis, postTag)
	if err := c.adjustCheckTrust(ctx, vote.CheckAuthor, globalTag, delta); err != nil {
		return err
	}
	if postTag != "" {
		if err := c.adjustCheckTrust(ctx, vote.CheckAuthor, perTagTag, delta); err != nil {
			return err
		}
	}
	// The voter's own accrual, on the voter's node only — a foreign
	// node records what it thinks of the check author, never skill on
	// the voter's behalf.
	if evt.PubKey == c.self {
		skill := wot.Evidence{R: checkVoteSkillMass}
		if err := c.adjustCheckTrust(ctx, evt.PubKey, globalTag, skill); err != nil {
			return err
		}
		if postTag != "" {
			if err := c.adjustCheckTrust(ctx, evt.PubKey, perTagTag, skill); err != nil {
				return err
			}
		}
	}
	return nil
}

// adjustCheckTrust adds one vote's evidence to one fn:fact-checking
// axis and persists it in the WoT self vector — Dirichlet accrual
// (ticket 05), the moderation module's adjustFlagTrust copied for the
// fact-checking axes: agree-then-disagree history reads honestly
// contested ({r, w} both real), never the clamped-zero absence a
// drained lean fabricated. The write routes through rating's live
// evidence seam when the sibling is provisioned, so the movement
// reaches friends through the ordinary trust share; without rating,
// the direct store write keeps accrual working locally.
func (c *Community) adjustCheckTrust(ctx context.Context, target, tag string, delta wot.Evidence) error {
	if c.wotStore == nil || delta.Mass() == 0 {
		return nil
	}
	engine, err := wot.Rehydrate(ctx, c.wotStore)
	if err != nil {
		return fmt.Errorf("community: rehydrate trust graph: %w", err)
	}
	current, _ := engine.GetSelfEvidence(tag, target)
	next := current.Add(delta)
	if c.trust != nil {
		return c.trust.ApplyTaggedEvidence(ctx, tag, target, next)
	}
	return c.wotStore.SaveSelfRating(ctx, tag, target, next, time.Now())
}

// postPrimaryTag resolves the post's primary tag — the per-tag
// fact-checking axis's domain. moderation's postPrimaryTag, copied.
func (c *Community) postPrimaryTag(ctx context.Context, postID string) string {
	if c.notes == nil {
		return ""
	}
	n, err := c.notes.Get(ctx, postID)
	if err != nil || len(n.Tags) == 0 {
		return ""
	}
	return n.Tags[0]
}

// AttachmentVerdicts serves post.getContext's filter: per-article
// tallies and tiers for one post's attached-article checks, keyed by
// the article coordinates. repository types, not community ones, so
// the post module's local interface needs no import of this package —
// the labelDetacher seam's rule.
func (c *Community) AttachmentVerdicts(ctx context.Context, postID string) (map[repository.ArticleRef]float64, map[repository.ArticleRef]string, error) {
	verdicts, err := c.checkVerdicts(ctx, postID)
	if err != nil {
		return nil, nil, err
	}
	return attachmentVerdictMaps(verdicts)
}

// attachmentVerdictMaps reshapes one post's check verdicts into the
// per-article maps both attachment reads serve.
func attachmentVerdictMaps(verdicts map[checkKey]checkTally) (map[repository.ArticleRef]float64, map[repository.ArticleRef]string, error) {
	tallies := make(map[repository.ArticleRef]float64, len(verdicts))
	tiers := make(map[repository.ArticleRef]string, len(verdicts))
	for key, v := range verdicts {
		if key.target != checkTargetAttachment {
			continue
		}
		tallies[repository.ArticleRef{AuthorPubkey: key.checkAuthor, DTag: key.dTag}] = v.tally
		tiers[repository.ArticleRef{AuthorPubkey: key.checkAuthor, DTag: key.dTag}] = v.tier
	}
	return tallies, tiers, nil
}

// AttachmentSelfVotes serves post.getContext's per-row vote state: the
// viewer's latest attachment verdict per article coordinates, true on an
// agree. Storage is already latest-per-voter (UpsertCheckVote's guard), so
// no created_at max is needed here.
func (c *Community) AttachmentSelfVotes(ctx context.Context, postID string) (map[repository.ArticleRef]bool, error) {
	votes, err := c.notes.ListCheckVotes(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := map[repository.ArticleRef]bool{}
	for _, v := range votes {
		if v.Target != checkTargetAttachment || v.VoterPubkey != c.self {
			continue
		}
		out[repository.ArticleRef{AuthorPubkey: v.CheckAuthor, DTag: v.DTag}] = v.Agree
	}
	return out, nil
}

// AttachmentVerdictsForPosts is AttachmentVerdicts over a page of posts
// — the feed-card marker's batch read (ADR 0034): ONE trust-graph
// rehydrate serves every post, the moderation tallyLabelsWith shape.
// Posts with no attachment votes are absent from the maps.
func (c *Community) AttachmentVerdictsForPosts(ctx context.Context, postIDs []string, engine *wot.WoTEngine) (map[string]map[repository.ArticleRef]float64, map[string]map[repository.ArticleRef]string, error) {
	// The caller-supplied engine (the sweep's performance M4, ticket
	// 12): one feed read rehydrates once and threads the engine through
	// every moderation-plane seam it touches. Nil rehydrates here, the
	// pre-threading shape, so callers without an engine in scope keep
	// working unchanged.
	if engine == nil && c.wotStore != nil {
		var err error
		engine, err = wot.Rehydrate(ctx, c.wotStore)
		if err != nil {
			return nil, nil, fmt.Errorf("community: rehydrate trust graph: %w", err)
		}
	}
	tallies := make(map[string]map[repository.ArticleRef]float64, len(postIDs))
	tiers := make(map[string]map[repository.ArticleRef]string, len(postIDs))
	for _, postID := range postIDs {
		if postID == "" {
			continue
		}
		verdicts, err := c.checkVerdictsWith(ctx, engine, postID)
		if err != nil {
			return nil, nil, err
		}
		t, tr, err := attachmentVerdictMaps(verdicts)
		if err != nil {
			return nil, nil, err
		}
		if len(t) > 0 {
			tallies[postID] = t
			tiers[postID] = tr
		}
	}
	return tallies, tiers, nil
}

// voteVerdict is the kind:8823 event's whole content — the same
// minimal shape moderation's kind:8825 votes carry.
type voteVerdict struct {
	Agree bool `json:"agree"`
}

// Subscriptions ingests kind:8823 check votes this node's engine sees
// into local storage — the tally reads every stored vote, trust
// weighted per viewer at tally time, never gated at ingest.
//
// Known, deliberately deferred limitation, the same one carried by
// every broad-kind ingestion in this substrate (post's kind:1,
// comment's kind:1111, moderation's kind:1985): no trust/volume gate
// exists yet — see those modules' own doc comments for why building
// one here would preempt the project's dedicated WoT/anti-amplification
// work rather than extend it.
func (c *Community) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			// Check votes (ADR 0034): every kind:8823 this node sees is
			// stored — the tally is per-viewer over ALL votes, not just
			// the trusted ones — while the trust ACCRUAL is gated on
			// this node's overall trust in the voter and scaled by it,
			// the moderation vote subscription's exact gatekeeping
			// shape: a barely-trusted voter's verdict moves half a step,
			// a fully trusted one the whole step. Own votes are skipped
			// here: handleVote already saved and applied them.
			Name: "community-check-votes",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindCheckVote}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				vote := voteFromEvent(*evt)
				if vote.PostID == "" || vote.CheckAuthor == "" || vote.Target == "" {
					return nil // malformed, nothing usable
				}
				if evt.PubKey == ctx.Identity.Pubkey() {
					return nil // own vote, already saved and applied
				}
				if err := ctx.Store.Notes().SaveCheckVote(ctx, vote); err != nil {
					return err
				}
				if ctx.Store.WoT() == nil {
					return nil
				}
				engine, err := wot.Rehydrate(ctx, ctx.Store.WoT())
				if err != nil {
					return err
				}
				// Discounting is the gate-flavored scaling all at once
				// (ticket 05, the moderation-votes handler's shape): a
				// stranger contributes exactly nothing and a barely
				// trusted voter's record lands proportionally thin —
				// no explicit floor, the engine's own mass prune drops
				// whatever stays below real mass. A pure-distrust voter
				// is dropped outright: no skill row, no accrual.
				p, u, found := engine.GetOpinion("", evt.PubKey)
				if !found {
					return nil
				}
				bT := p - wot.BaseRate*u
				delta := wot.DiscountOpinion(bT, 1-u-bT, u, checkVoteEvidenceFor(vote.Agree))
				if delta.Mass() == 0 {
					return nil
				}
				return c.applyCheckVote(ctx, *evt, delta)
			},
		},
	}
}

// voteFromEvent builds the local storage representation of a signed
// kind:8823 event — the one place a nostr.Event becomes a
// repository.CheckVote, shared by handleVote and the subscription's
// Handle so the two paths can never drift. Tag order is the wire
// contract: the check's (article) author is the FIRST p tag, the
// attacher the second. A shape missing either leaves Target empty —
// malformed (or a pre-ticket-11 note vote, which can no longer be
// cast but a foreign relay could still echo one) — and every caller
// already treats an empty Target as nothing usable.
func voteFromEvent(evt nostr.Event) repository.CheckVote {
	vote := repository.CheckVote{VoterPubkey: evt.PubKey, CreatedAt: int64(evt.CreatedAt)}
	var ps []string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			vote.PostID = tag[1]
		case "p":
			ps = append(ps, tag[1])
		case "d":
			vote.DTag = tag[1]
		}
	}
	var verdict voteVerdict
	_ = json.Unmarshal([]byte(evt.Content), &verdict)
	vote.Agree = verdict.Agree
	if vote.DTag != "" && len(ps) >= 2 {
		vote.Target = checkTargetAttachment
		vote.CheckAuthor = ps[0]
		vote.Attacher = ps[1]
	}
	return vote
}

// checkVoteEvidenceFor is one check vote's testimony shape (ticket
// 05): agreeing is r-evidence on the check author, disagreeing is
// w-evidence to the same mass.
func checkVoteEvidenceFor(agree bool) wot.Evidence {
	if agree {
		return wot.Evidence{R: checkVoteEvidenceMass}
	}
	return wot.Evidence{W: checkVoteEvidenceMass}
}
