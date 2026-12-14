// Package noticestrust implements notice-truthfulness trust (post-notice
// forwarding ticket 02): the fn:notifications axis in the WoT engine, the
// asymmetric evidence the hash-existence audit accrues on it, and the audit
// path itself.
//
// The axis is one free-form expertise tag (the fn:fact-checking precedent),
// so it needs no schema or enum change and rides kind:8803 trust shares by
// construction: every write routes through rating's live evidence seam
// (ApplyTaggedEvidence), which exists precisely so a non-rating writer's
// self-vector rows travel with the ordinary share. Global trust is never
// touched — the axis's whole point is a place to be wrong about notices
// without being wrong about a person.
//
// The evidence is deliberately asymmetric (spec §Trust): a confirmed fake
// notice costs the forwarder five units of disbelief, a verified one earns
// one unit of belief. Per-axis priors or half-life would need a Config
// refactor of the subjective-logic engine — out of scope; the global
// 180-day decay applies unchanged, so verdicts fade and a reformed
// forwarder can climb back onto the adoption line.
//
// The audit is hash-existence, and the auditor is the subscriber. Two
// triggers feed one verdict:
//
//   - resolve-on-act: when the subscriber acts on a notice (opens it), the
//     referenced post is resolved; the outcome lands here as the audit op.
//   - random re-checks: a background sweep re-resolves a low, fixed
//     fraction (network.NoticeAuditSamplingRate) of the held notices per
//     sweep, so a notice the subscriber never opens is still audited
//     eventually.
//
// One verdict rule covers both: a resolved post signed by the claimed
// author verifies the notice (R×1); a post that exists but is signed by
// someone else is a false attribution — fake immediately, no grace; a post
// that does not resolve is inconclusive until network.NoticeAuditTTL after
// the notice claimed it, then fake. Stale-but-real is never a lie: age
// plays no role in a found post's verdict. And a claim/presence mismatch is
// not an audit input at all — the covered-set gate treats it as a stale
// claim and ignores it (notice_coverage.go); nothing here penalizes it.
//
// Held notices live in memory, keyed by the (forwarder, author)
// replaceable-latest coordinate: the wire event is the authoritative state,
// re-derivable from the network, so this registry is only the audit
// worklist and dedup ledger — a restart empties the worklist and auditing
// resumes from the next intake.
package noticetrust

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&NoticeTrust{})
}

// The axis's name and full WoT tag. Axes are free-form tag strings, so
// NoticeTrustTag is the entire schema the axis needs.
const (
	NoticeTrustAxis = "notifications"
	NoticeTrustTag  = wot.Expertise + NoticeTrustAxis
)

// The evidence masses (spec §Trust's asymmetry): a confirmed fake notice
// costs W×5 — one lie outweighs five truths — while a verified notice
// earns R×1. Mirrored-not-shared like every other module's accrual
// constants (community's checkVoteSkillMass, moderation's ladder): free to
// drift once real use says how loud a notice verdict is next to a flag or
// a check vote.
const (
	fakeNoticePenaltyMass    = 5.0
	verifiedNoticeCreditMass = 1.0
)

// auditSweepInterval is how often the background sweep walks the held
// notices. Together with the sampling rate it sets re-check latency: at
// 5% per hourly sweep a held notice is re-checked on average once per
// twenty sweeps.
const auditSweepInterval = time.Hour

// auditRand is the sweep's sampling draw. Package var so the sampler's
// tests pin it deterministic; production keeps the global source's
// unpredictability — an adversary who could schedule audits would schedule
// fakes around them.
var auditRand = rand.Float64

// NoticeTrust is the module.
type NoticeTrust struct {
	self     string
	wotStore repository.WoTRepository
	// wotCache is the shared trust engine (ticket 16): one rehydrate per
	// (trust-write epoch, UTC day) behind the notice-trust reads.
	wotCache *wot.CachedEngine
	trust    trustSharer
	resolve  resolverHost
	// interests is the notifier surfacing's match source (ticket 07):
	// which notice subjects this node subscribes to. Optional sibling
	// seam like resolve — absent means the audit works and nothing
	// surfaces.
	interests noticeInterestsHost
	// deliveries (ticket 12) records one surfaced notice's forwarder
	// into the viewer-local delivery counter — NetworkView.
	// RecordNoticeDelivery, adapted at the composition root. The
	// counter is the claimant ordering's In-counter (delivery count
	// descending, seeds first); absent means nothing records and the
	// ordering degenerates to pubkey order, which is the honest off
	// state. Set post-Provision via SetDeliveryRecorder: the module
	// instance is pre-made, and the seam must survive an identity
	// re-Provision the way the observer seams do.
	deliveries func(forwarder string)
	now        func() time.Time

	// held is the audit worklist: latest edition per (forwarder, author)
	// pair, with the verdict that edition earned. Guarded by mu.
	mu   sync.Mutex
	held map[string]*heldNotice

	// Resolution work is per post ID, with one waiter per distinct
	// forwarder/author/edition. Its lifetime follows Run, not a screen.
	delivery *noticeDeliveryState
}

// trustSharer is rating's live self-vector write, resolved as a sibling so
// noticestrust never imports the rating package — the moderation and
// community modules' identical seam, copied rather than shared for the
// same reason: no feature module imports another's package.
// ApplyTaggedEvidence is the accrual write, and it is also what makes the
// axis ride kind:8803 shares without extra wiring: rating broadcasts the
// whole self vector on every change, so a row written here travels.
type trustSharer interface {
	ApplyTaggedEvidence(ctx context.Context, tag, target string, ev wot.Evidence) error
}

// resolverHost is this module's own narrow widening of the relayhost
// sibling (the opt-in pattern relayHost's Backfill/Failover methods
// already use): the resolve half of the hash-existence audit. A host that
// does not implement it leaves the sweep sampling nothing — honest
// degradation, since without a resolver there is nothing to ask and
// nothing to conclude. The return contract is three-valued on purpose:
//
//   - (note, true, nil): the signed post is ingested and locally readable;
//     its Author pubkey is the signature check the verdict turns on.
//   - (Note{}, false, nil): the ask completed and the post does not
//     resolve — definitive absence, the only shape that can ever become a
//     penalty (and only once the TTL has passed).
//   - error: the attempt itself failed (transport, relay unreachable) —
//     inconclusive, never evidence.
//
// Distinguishing "asked and answered no" from "could not ask" is the whole
// fairness of the penalty: an offline relay must not read as a lie.
type resolverHost interface {
	ResolvePost(ctx context.Context, author, postID string) (network.Note, bool, error)
}

// noticeInterestsHost is the notifier surfacing's match source
// (post-notice forwarding ticket 07): which notice subjects this node
// subscribes to, resolved from the retention sibling the way resolve
// resolves from the relayhost sibling. Optional: a host without it keeps
// the audit working and surfaces nothing — display degradation, never an
// audit one.
type noticeInterestsHost interface {
	NoticeInterests(ctx context.Context) ([]network.SubscriptionWant, error)
}

func (*NoticeTrust) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "noticetrust",
		New: func() module.Module { return &NoticeTrust{} },
	}
}

var (
	_ module.Provisioner = (*NoticeTrust)(nil)
	_ module.Validator   = (*NoticeTrust)(nil)
	_ module.Handler     = (*NoticeTrust)(nil)
	_ module.Subscriber  = (*NoticeTrust)(nil)
	_ module.Worker      = (*NoticeTrust)(nil)
)

// Provision assembles fresh state — the engine may re-Provision on
// identity change, so every field is reset, not just assigned once, and
// the worklist restarts empty (the wire events re-fill it).
func (n *NoticeTrust) Provision(ctx module.Context) error {
	n.self = ""
	if ctx.Identity != nil {
		n.self = ctx.Identity.Pubkey()
	}
	n.wotStore = nil
	if ctx.Store != nil {
		n.wotStore = ctx.Store.WoT()
		n.wotCache = wot.NewCachedEngine()
	}
	// Sibling seams resolve best-effort, the community module's way: a
	// host without rating keeps the accrual working locally through the
	// store, and a host without the resolve widening keeps the sweep
	// sampling nothing rather than failing boot.
	n.trust = nil
	if anyMod, err := ctx.Module("rating"); err == nil {
		if t, ok := anyMod.(trustSharer); ok {
			n.trust = t
		}
	}
	n.resolve = nil
	if anyMod, err := ctx.Module("relayhost"); err == nil {
		if r, ok := anyMod.(resolverHost); ok {
			n.resolve = r
		}
	}
	// The notifier surfacing's match source (post-notice forwarding ticket
	// 07): which notice subjects this node subscribes to. Sibling-seam
	// best-effort like the two above — a host without the retention module
	// keeps the audit working and surfaces nothing.
	n.interests = nil
	if anyMod, err := ctx.Module("retention"); err == nil {
		if rt, ok := anyMod.(noticeInterestsHost); ok {
			n.interests = rt
		}
	}
	n.now = ctx.Now
	if n.now == nil {
		n.now = time.Now
	}
	n.mu.Lock()
	n.held = make(map[string]*heldNotice)
	n.mu.Unlock()
	n.initNoticeDelivery(ctx)
	return nil
}

// Validate rejects a configuration that could never accrue or read the
// axis, before any module's background work begins.
func (n *NoticeTrust) Validate() error {
	if n.self == "" {
		return fmt.Errorf("noticestrust: no identity configured")
	}
	if n.wotStore == nil {
		return fmt.Errorf("noticestrust: no store configured")
	}
	return nil
}

// accrue adds one verdict's evidence to one forwarder's fn:notifications
// cell and persists it in the WoT self vector — the community module's
// adjustCheckTrust shape copied: read the decayed current cell, add the
// verdict, write through rating's live seam when rating is provisioned so
// the movement reaches friends through the ordinary trust share; without
// rating, a direct store write keeps the accrual working locally. Only
// this axis is ever touched: the delta never carries an empty tag, so
// global trust cannot move through here.
func (n *NoticeTrust) accrue(ctx context.Context, forwarder string, delta wot.Evidence) error {
	if n.wotStore == nil || delta.Mass() == 0 {
		return nil
	}
	engine, err := n.wotCacheOrInit().Get(ctx, n.wotStore)
	if err != nil {
		return fmt.Errorf("noticestrust: rehydrate trust graph: %w", err)
	}
	// One clock across engine, store stamps, and decay reads (the rating
	// Provision shape): a rehydrated engine defaults to the wall clock,
	// while the store's stamps carry the module clock — on a fake-clock
	// host the drift would read every fresh cell as years old and prune
	// it below threshold before the first add.
	engine.SetNow(func() time.Time { return n.now() })
	current, _ := engine.GetSelfEvidence(NoticeTrustTag, forwarder)
	next := current.Add(delta)
	if n.trust != nil {
		return n.trust.ApplyTaggedEvidence(ctx, NoticeTrustTag, forwarder, next)
	}
	return n.wotStore.SaveSelfRating(ctx, NoticeTrustTag, forwarder, next, n.now())
}

// SetDeliveryRecorder wires the seam that records one surfaced notice's
// forwarder into the view's delivery counter (ticket 12) — the
// composition root passes NetworkView.RecordNoticeDelivery. The module
// instance is pre-made, so the seam is set post-New and survives an
// identity re-Provision. nil keeps nothing recorded: the claimant
// ordering then degenerates to pubkey order, the documented off state.
func (n *NoticeTrust) SetDeliveryRecorder(record func(forwarder string)) {
	n.mu.Lock()
	n.deliveries = record
	n.mu.Unlock()
}

// ReportFakeNotice records a confirmed fake notice: the W×5 penalty the
// spec's asymmetry asks for. Evidence primitive — the audit path
// (applyAudit) layers the once-per-edition dedup on top; direct callers
// own their own idempotence.
func (n *NoticeTrust) ReportFakeNotice(ctx context.Context, forwarder string) error {
	return n.accrue(ctx, forwarder, wot.Evidence{W: fakeNoticePenaltyMass})
}

// ReportVerifiedNotice records a verified notice: the R×1 credit. Evidence
// primitive, same dedup caveat as ReportFakeNotice.
func (n *NoticeTrust) ReportVerifiedNotice(ctx context.Context, forwarder string) error {
	return n.accrue(ctx, forwarder, wot.Evidence{R: verifiedNoticeCreditMass})
}

// Score reports this viewer's fn:notifications standing for pubkey — the
// covered-set gate's read (ticket 04 compares against ServingTrustLine at
// its own call site, the way the serving gate compares the global axis).
// Absent means absent: a pubkey with no notice history scores found=false,
// and the gate treats that as below the line. That is the intended shape,
// not a bootstrapping deadlock — notice delivery never needed adoption, so
// an unproven forwarder's notices still flow and still get audited, and
// the audit path is how the axis is earned in the first place. The
// composition root adapts this read into the network layer's injected
// reader (NetworkView.SetNoticeTrustReader) with a fail-closed 0 on error,
// the same app-side adaptation wotTrustOracle does for the global axis.
func (n *NoticeTrust) Score(ctx context.Context, pubkey string) (float64, bool) {
	if n.wotStore == nil {
		return 0, false
	}
	engine, err := n.wotCacheOrInit().Get(ctx, n.wotStore)
	if err != nil {
		return 0, false
	}
	// Same one-clock discipline the accrual pins: reads fold decay from
	// the store's stamps, so the engine must read time where they were
	// written.
	engine.SetNow(func() time.Time { return n.now() })
	return engine.GetScore(NoticeTrustTag, pubkey)
}

// auditVerdict is one notice edition's audit outcome.
type auditVerdict int

const (
	verdictPending auditVerdict = iota
	verdictVerified
	verdictFake
)

func (v auditVerdict) String() string {
	switch v {
	case verdictVerified:
		return "verified"
	case verdictFake:
		return "fake"
	default:
		return "pending"
	}
}

// heldNotice is one held notice: the latest edition per (forwarder,
// author) pair — replaceable-latest's own coordinate — plus the audit
// state that edition earned.
type heldNotice struct {
	notice network.PostNotice
	// noticedAt is the edition's own event time — when the claim was
	// made, not when it arrived — so the TTL anchors to the claim, and a
	// replayed old edition ages honestly.
	noticedAt time.Time
	verdict   auditVerdict
}

// AuditRequest reports one resolve-on-act outcome to the audit. The
// subscriber acted on a notice and resolved (or failed to resolve) the
// post it pointed at; Found and SignerPubkey carry what the resolve saw.
type AuditRequest struct {
	Forwarder    string    `json:"forwarder"`    // the notice's author — the node being audited
	Author       string    `json:"author"`       // the subject author the notice named
	PostID       string    `json:"postId"`       // the post the notice pointed at
	NoticedAt    time.Time `json:"noticedAt"`    // the notice edition's event time; zero falls back to the held edition's
	Found        bool      `json:"found"`        // the resolve returned the post
	SignerPubkey string    `json:"signerPubkey"` // the resolved note's signer; empty when not found
}

// AuditResponse echoes the verdict the outcome earned and whether this
// call wrote evidence — false when the edition was already decided (the
// once-per-edition dedup) or stayed inconclusive.
type AuditResponse struct {
	Verdict string `json:"verdict"`
	Applied bool   `json:"applied"`
}

// Operations exposes the resolve-on-act audit to the app layer: the
// delivery ticket's resolve-on-open flow calls this after its resolution
// attempt, and the verdict rides the same funnel as the sweep's re-checks.
func (n *NoticeTrust) Operations() []module.Operation {
	return []module.Operation{
		module.Op("audit", n.handleAudit),
	}
}

func (n *NoticeTrust) handleAudit(ctx context.Context, req AuditRequest) (AuditResponse, error) {
	if req.Forwarder == "" || req.Author == "" || req.PostID == "" {
		return AuditResponse{}, fmt.Errorf("noticetrust: audit needs forwarder, author and postId")
	}
	notice := network.PostNotice{
		From:   req.Forwarder,
		Author: req.Author,
		PostID: req.PostID,
	}
	verdict, applied, err := n.applyAudit(ctx, notice, req.Found, req.SignerPubkey, req.NoticedAt)
	if err != nil {
		return AuditResponse{}, err
	}
	return AuditResponse{Verdict: verdict.String(), Applied: applied}, nil
}

// applyAudit is the one funnel both audit triggers converge on: decide the
// verdict, write its evidence once per edition, record the verdict in the
// worklist. claimedAt is the audited edition's own event time — the claim's
// age anchor, never the payload's PublishedAt (the post's publish time,
// which an old-post notice carries without being any less of a fresh
// claim); a zero claimedAt falls back to the held edition's. The registry
// lock spans the accrual — the audit is low-rate and the write is one
// rehydrate plus one store upsert, so simplicity outranks lock-free
// cleverness — and the mark-after-write ordering means an errored accrual
// leaves the edition pending for the next sweep to retry rather than
// silently swallowing evidence.
func (n *NoticeTrust) applyAudit(ctx context.Context, notice network.PostNotice, found bool, signer string, claimedAt time.Time) (auditVerdict, bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	key := notice.From + "\x00" + notice.Author
	entry := n.held[key]
	if claimedAt.IsZero() && entry != nil {
		claimedAt = entry.noticedAt
	}
	if entry != nil && entry.verdict != verdictPending && entry.notice.PostID == notice.PostID {
		return entry.verdict, false, nil // this edition already decided; the dedup keeps evidence proportionate
	}
	verdict := verdictFor(notice, found, signer, claimAge(n.now(), claimedAt))
	if verdict == verdictPending {
		return verdict, false, nil // inconclusive writes nothing; the edition stays held for later sampling
	}
	delta := wot.Evidence{R: verifiedNoticeCreditMass}
	if verdict == verdictFake {
		delta = wot.Evidence{W: fakeNoticePenaltyMass}
	}
	if err := n.accrue(ctx, notice.From, delta); err != nil {
		return verdict, false, err
	}
	if entry == nil {
		// Never held (post-restart resolve-on-act, or an audit of a
		// notice this node never intaked): record it decided so the same
		// edition cannot earn evidence twice this process lifetime.
		n.held[key] = &heldNotice{notice: notice, noticedAt: claimedAt, verdict: verdict}
	} else if entry.notice.PostID == notice.PostID {
		entry.verdict = verdict
	}
	// A different postID means the audit concerned an edition the worklist
	// has already superseded — its evidence stands on its own and the held
	// edition keeps its own pending state.
	return verdict, true, nil
}

// verdictFor maps one resolve outcome to a verdict. A found post verifies
// or condemns on signature alone — age never flips a found post to fake,
// because stale-but-real is not lying. A post that resolves but is signed
// by someone else is a false attribution and needs no grace: the notice
// said "author A posted X" and X says otherwise. An unresolvable post is
// inconclusive until the TTL passes, then fake — and only the definitive
// shape of the resolver contract feeds this, never a transport error.
func verdictFor(notice network.PostNotice, found bool, signer string, age time.Duration) auditVerdict {
	switch {
	case found && signer == notice.Author:
		return verdictVerified
	case found:
		return verdictFake // exists, signed by someone else: false attribution
	case age >= network.NoticeAuditTTL:
		return verdictFake // unresolvable at or past the TTL
	default:
		return verdictPending // in flight; may still arrive
	}
}

// claimAge is how long ago the notice made its claim, clamped at zero —
// clock skew never makes a notice older than it is, and a future-dated
// claim simply has no age yet.
func claimAge(now, noticedAt time.Time) time.Duration {
	if noticedAt.IsZero() {
		return 0
	}
	age := now.Sub(noticedAt)
	if age < 0 {
		return 0
	}
	return age
}

// Hold records one incoming notice edition into the audit worklist: latest
// edition per (forwarder, author) pair wins — replaceable-latest's own
// collapse — and the verdict resets only when the announced post changed.
// A republished edition of an already-decided post keeps its verdict, so
// honest republishes cannot re-earn or re-lose evidence.
func (n *NoticeTrust) Hold(notice network.PostNotice, at time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := notice.From + "\x00" + notice.Author
	entry := n.held[key]
	if entry != nil && at.Before(entry.noticedAt) {
		return // a replayed older edition cannot supersede the latest claim
	}
	if entry != nil && entry.notice.PostID == notice.PostID {
		entry.notice = notice
		entry.noticedAt = at
		return
	}
	n.held[key] = &heldNotice{notice: notice, noticedAt: at}
}

// Subscriptions ingests kind:30011 post notices into the audit worklist.
// Ungated, like every broad-kind ingestion in this substrate (post's
// kind:1, community's kind:8823): a hostile notice costs its sender's
// emission budget and can only ever earn itself an audit — the verdict
// comes from the referenced post, not from the notice's volume. Own
// notices are skipped: this node does not audit itself.
func (n *NoticeTrust) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "notice-audit-intake",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindPostNotice}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				note := network.NoteFromEvent(*evt)
				notice, ok := network.ParsePostNotice(note)
				if !ok {
					return nil // malformed, nothing to audit
				}
				if evt.PubKey == n.self {
					return nil // own notice, nothing to audit
				}
				n.Hold(notice, evt.CreatedAt.Time())
				n.surfaceAt(ctx, notice, evt.CreatedAt.Time())
				return nil
			},
		},
		{
			// Post-notice forwarding ticket 07's resolve-on-act half,
			// arrival shape: when a referenced post ARRIVES on a
			// pump-delivered path (a feed read, the notice-driven REQ, the
			// control plane), every held notice pointing at it audits
			// against the arrived note's signer. A post fetched into the
			// store without pump delivery (a backfill fetch) skips this
			// handler by construction — the sweep's local-first resolver
			// finds it there within the sweep hour, so no notice is
			// punished for its subscriber's delivery route. The funnel's
			// own semantics apply unchanged: signed by the claimed author
			// verifies; an event that exists but is signed by someone else
			// is the false-attribution lie (fake immediately); a post that
			// never arrives stays with the TTL sweep, which is the
			// definitive-absence path.
			Name: "notice-resolution",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindTextNote, network.KindComment}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				n.noticeArrived(ctx, evt.ID, evt.PubKey)
				return nil
			},
		},
	}
}

// surface queues content resolution for a subscribed notice. Reception
// itself is not a user-facing notification: offerNoticeResolution waits
// for ingested content signed by the claimed author and re-checks the
// still-current subscription immediately before notifying.
func (n *NoticeTrust) surface(mctx module.Context, notice network.PostNotice) {
	at := notice.PublishedAt
	if n.now != nil {
		at = n.now()
	} else if at.IsZero() {
		at = time.Now()
	}
	n.surfaceAt(mctx, notice, at)
}

func (n *NoticeTrust) surfaceAt(mctx module.Context, notice network.PostNotice, at time.Time) {
	if n.matchesNotice(mctx, notice) {
		n.queueNoticeDelivery(mctx, notice, at)
	}
}

// matchesNotice projects current person/tag/thread subscriptions onto the
// hint. One matching scope is enough to resolve the post once, however
// many scopes it also satisfies. Current thread match uses the notice's
// root field, the same root scope durable thread watches use.
func (n *NoticeTrust) matchesNotice(mctx module.Context, notice network.PostNotice) bool {
	if n.interests == nil {
		return false
	}
	interests, err := n.interests.NoticeInterests(mctx)
	if err != nil {
		return false
	}
	for _, want := range interests {
		switch want.Kind {
		case network.NoticeScopePerson:
			if want.Value == notice.Author {
				return true
			}
		case network.NoticeScopeTag:
			if slices.Contains(notice.Tags, want.Value) {
				return true
			}
		case network.NoticeScopeThread:
			if want.Value != "" && want.Value == notice.RootID {
				return true
			}
		}
	}
	return false
}

// noticeArrived audits every held notice whose referenced post just
// arrived (post-notice forwarding ticket 07's arrival shape). The
// applyAudit funnel owns the verdict semantics — including the
// wrong-signer case, where the arrived event exists but is signed by
// someone other than the claimed author: that is the false-attribution
// lie, and it costs the forwarder immediately. Accrual errors leave the
// edition pending for the next sweep or the next arrival to retry.
func (n *NoticeTrust) noticeArrived(ctx module.Context, postID, signer string) {
	n.mu.Lock()
	type held struct {
		notice network.PostNotice
		age    time.Time
	}
	var matches []held
	for _, entry := range n.held {
		if entry.notice.PostID == postID {
			matches = append(matches, held{notice: entry.notice, age: entry.noticedAt})
		}
	}
	n.mu.Unlock()
	for _, m := range matches {
		_, _, _ = n.applyAudit(ctx, m.notice, true, signer, m.age)
	}
	n.retryNoticeDelivery(ctx, postID)
}

// Run sweeps the held notices on the audit cadence. Each pending notice is
// sampled with probability NoticeAuditSamplingRate — independent draws, so
// the sampled set is a random minority of the worklist every sweep, and a
// notice the subscriber never opens is still re-checked on average once
// per 1/rate sweeps.
func (n *NoticeTrust) Run(ctx context.Context) error {
	defer n.stopNoticeDelivery()
	ticker := time.NewTicker(auditSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			n.sweep(ctx)
		}
	}
}

// sweep walks the pending worklist and re-checks the sampled notices. The
// entries are copied out under the lock — Hold may replace an entry's
// edition while the sweep walks — and per-item failures never kill the
// sweep: an errored resolve is inconclusive by the seam's contract, and an
// errored accrual leaves the edition pending so the next sweep retries.
func (n *NoticeTrust) sweep(ctx context.Context) {
	n.mu.Lock()
	pending := make([]heldNotice, 0, len(n.held))
	for _, entry := range n.held {
		if entry.verdict == verdictPending {
			pending = append(pending, *entry)
		}
	}
	n.mu.Unlock()
	for _, held := range pending {
		if ctx.Err() != nil {
			return
		}
		if auditRand() >= network.NoticeAuditSamplingRate {
			continue
		}
		n.checkHeld(ctx, held)
	}
}

// checkHeld resolves one held notice and applies the verdict, anchored to
// the edition's own claim time. A nil resolver means the host never wired
// the resolve half — nothing to ask, nothing to conclude; the notice stays
// held.
func (n *NoticeTrust) checkHeld(ctx context.Context, held heldNotice) {
	if n.resolve == nil {
		return
	}
	note, found, err := n.resolve.ResolvePost(ctx, held.notice.Author, held.notice.PostID)
	if err != nil {
		return // inconclusive: the ask failed, which is not an answer
	}
	signer := ""
	if found {
		signer = note.Author.Node.Pubkey
	}
	// The accrual's error was already counted by applyAudit leaving the
	// edition pending; the sweep has nothing better to do with it.
	_, _, _ = n.applyAudit(ctx, held.notice, found, signer, held.noticedAt)
	n.offerNoticeResolution(ctx, held.notice.PostID, note, found)
}

// nWotCache lazy-inits the shared trust engine for hand-built
// module graphs (the contract tests) that skip Provision: first use
// constructs it, so the (epoch, day) validation applies everywhere.
func (n *NoticeTrust) wotCacheOrInit() *wot.CachedEngine {
	if n.wotCache == nil {
		n.wotCache = wot.NewCachedEngine()
	}
	return n.wotCache
}
