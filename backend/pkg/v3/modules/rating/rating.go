// Package rating implements content rating and person-trust, including
// public propagation of each node's own evidence vector.
//
// Rating a post on two independent axes — agreement (signed, first-person)
// and quality (unsigned) — derives a person's per-tag trust from the
// quality of the content they've been rated on. Agreement is stored and
// shown but never aggregated into trust: ADR 0009 is explicit that
// agreement is never derived or propagated, not even one hop, not even
// locally — only quality does that. Trust is strictly per-tag; there is no
// single global reputation number.
//
// Propagation extends this node's own quality view with other nodes'
// directly-broadcast opinions, damped and normalized (see wot.Config) so it
// stays bounded regardless of how many peers contribute. A node broadcasts
// only its own self vector, never evidence received from someone else, so
// propagation cannot loop. Agreement is never broadcast or ingested: it is
// shown only as each followed author's real, attributed value.
package rating

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Rating{})
}

// Kind values are plain (unencrypted) regular event kinds — public social
// signals, not gift-wrapped messages — picked outside both NIP-01's
// regular-content ranges any other module here uses and the
// parameterized-replaceable 30000+ range (a rating or dispute is its own
// permanent historical fact, never something a relay should treat as
// replacing a prior one).
const (
	KindRating  = 8801
	KindDispute = 8802
)

// KindTrustShare is the public, signed event carrying this node's own self
// vector. Like KindRating and KindDispute it is a permanent historical fact,
// not a replaceable or sealed message.
const KindTrustShare = 8803

// TrustShareDebounce is how long a burst of trust changes is coalesced
// into a single broadcast — ADR 0009: "trigger on change, debounced/
// coalesced rather than fired per individual rating." A new change
// arriving while one is already scheduled does not push the deadline
// back further, so a steady drip of ratings can't delay broadcasting
// indefinitely. A package-level variable rather than a const so tests can
// shorten it for fast, deterministic coverage of the debounce behavior
// itself; production code should leave it at its default.
//
// Each Rating.Run reads this exactly once, at startup, not on every
// debounce burst — set it before constructing the engine whose module
// this becomes (as every test here does via withShortDebounce), never
// concurrently with a running engine: nothing here synchronizes a change
// against an in-flight Run goroutine's own read.
var TrustShareDebounce = 2 * time.Second

// AskCoalesceWindow is how long the answerer holds incoming asks for the
// same author before publishing one refresh — the module's seam over
// network.TrustAskCoalesceWindow, a package-level variable for the same
// reason TrustShareDebounce is: tests shorten it, production reads the
// budget constant. Each Run reads it once at startup; set it before
// constructing the engine, never concurrently with a running engine.
var AskCoalesceWindow = network.TrustAskCoalesceWindow

// StaleWindow is how old a sender's last heard trust event may be before
// the stale sweep (ticket 06) asks for a refresh — the module's seam over
// network.TrustStaleWindow, same test-only-var shape as the two seams
// above.
var StaleWindow = network.TrustStaleWindow

// StaleSweepPeriod is how often the stale sweep runs — the module's seam
// over network.TrustStaleSweepPeriod, same shape as the seams above.
var StaleSweepPeriod = network.TrustStaleSweepPeriod

// disputePenaltyFactor is applied to a disputer's current trust in a tag
// when one of their disputes is resolved invalid — a deliberately simple,
// documented choice (ticket 08 doesn't prescribe an exact curve): halving
// is a real, visible cost ("the disputer's own trust... decreases") without
// a single wrong call being able to zero someone out.
const disputePenaltyFactor = 0.5

// wireRating is the rating event's content.
type wireRating struct {
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
}

// wireTrustShare is the kind-8803 event's content, v2 (trust-share-slices):
// stamped cells in one of two roles. A "partial" event is the
// change-triggered hot slice — capped freshest cells of the sender's raw
// self vector, stamp-descending; a "refresh" event is one chunk of a
// complete-vector sequence, the last chunk tagged complete. Never carries
// agreement — it isn't part of the self vector to begin with (ADR 0009).
// Cells carry the sender's UNDECAYED aggregate at stamp: the receiver
// ages every cell itself from the stamp, so a pre-decayed value would
// decay twice over (the old format's decayed-to-broadcast rows die with
// it — that was the stamp-less design's compensation).
type wireTrustShare struct {
	Mode  string     `json:"mode"` // "partial" or "refresh"
	Cells []wireCell `json:"cells"`
	// Refresh-sequence framing (refresh mode only). Epoch identifies one
	// refresh build; Index/Count verify chunk integrity — a sequence
	// missing any chunk must never reach the engine's GC, because a gap
	// would masquerade as retraction.
	Epoch    string `json:"epoch,omitempty"`
	Index    int    `json:"index,omitempty"`
	Count    int    `json:"count,omitempty"`
	Complete bool   `json:"complete,omitempty"`
}

// wireCell is one stamped trust cell on the wire.
type wireCell struct {
	Tag    string  `json:"tag"`
	Target string  `json:"target"`
	R      float64 `json:"r"`
	W      float64 `json:"w"`
	Stamp  int64   `json:"stamp"` // sender's last write, unix seconds
}

// wireTrustSharePartial and wireTrustShareRefresh are Mode's values.
const (
	wireTrustSharePartial = "partial"
	wireTrustShareRefresh = "refresh"
)

// wireTrustAsk is the kind-21010 ask event's content (trust-share-slices
// ticket 04): the author whose table is being requested and the asker's
// cursor — "I hold everything stamped <= Cursor" (0 = "I hold nothing,
// send everything"). The event is p-tagged at the author; the content
// repeats the author only so a relay-forwarded ask is self-describing.
type wireTrustAsk struct {
	Author string `json:"author"`
	Cursor int64  `json:"cursor,omitempty"`
}

// parseTrustShare decodes and validates one v2 event content. ok is false
// for a wrong mode, malformed cells, or a refresh chunk whose framing is
// incoherent (epoch empty, index/count out of range, complete on a
// non-last chunk).
func parseTrustShare(content []byte) (wireTrustShare, bool) {
	var w wireTrustShare
	if err := json.Unmarshal(content, &w); err != nil {
		return wireTrustShare{}, false
	}
	switch w.Mode {
	case wireTrustSharePartial:
		if w.Epoch != "" || w.Index != 0 || w.Count != 0 || w.Complete {
			return wireTrustShare{}, false
		}
	case wireTrustShareRefresh:
		if w.Epoch == "" || w.Count <= 0 || w.Index < 0 || w.Index >= w.Count {
			return wireTrustShare{}, false
		}
		if w.Complete && w.Index != w.Count-1 {
			return wireTrustShare{}, false
		}
	default:
		return wireTrustShare{}, false
	}
	for _, c := range w.Cells {
		if c.Target == "" {
			return wireTrustShare{}, false
		}
	}
	return w, true
}

// state bundles everything Provision derives from module.Context, swapped
// in atomically so a concurrent reader (a Handle call, or a live
// Subscription dispatch) never observes a torn mix of old and new
// dependencies — see Provision's own doc comment for why this exists.
type state struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	ratings  repository.RatingRepository
	disputes repository.DisputeRepository
	wotStore repository.WoTRepository
	// emission meters foreign ratings, disputes, and trust shares.
	// shareEmission separately meters our own public whole-vector updates so
	// an echoed share cannot consume this node's publication allowance.
	// askEmission meters our own trust-refresh asks against the same
	// number every peer enforces on receipt.
	emission      *network.EmissionLimiter
	shareEmission *network.EmissionLimiter
	askEmission   *network.EmissionLimiter
	follows       repository.FollowRepository
	self          string
	engine        *wot.WoTEngine
	// wotCache backs the COLD reads (ticket 16): the read handlers that
	// rehydrated per call now answer from one engine per (trust-write
	// epoch, UTC day). The live engine above stays the write-side
	// authority — its own recalcs run on the rating module's explicit
	// write paths, which also bump the store counter through the repo.
	wotCache *wot.CachedEngine
	// quarantine is moderation's frozen-vouching predicate, resolved as a
	// sibling seam (see quarantine.go). Nil in an engine without moderation,
	// where the freeze is inert.
	quarantine quarantineChecker
	// appliedTags is moderation's per-viewer applied community-tag read,
	// resolved as a sibling seam (see applied_tags.go). Nil in an engine
	// without moderation: ratings credit author tags only.
	appliedTags   appliedTagSource
	aliasBackfill *network.Backfill
}

// Rating is the module. All configuration lives in state, replaced
// wholesale by Provision and read through snapshot — never accessed as
// individual struct fields, so a Restart mid-request can't be observed as
// a partially-updated module.
type aliasBackfillHost interface {
	Backfill() *network.Backfill
}

type Rating struct {
	mu sync.RWMutex
	st state

	// mutateMu serializes every operation that reads current trust and
	// writes a new value derived from it (rate's per-tag recompute,
	// setTrust, resolveDispute's penalty). Without it, two concurrent
	// calls touching the same (tag, target) could each read the
	// pre-update value and the later write would silently clobber the
	// earlier one — a lost update. Trust mutation is not a hot path, so
	// coarse serialization costs nothing that matters here.
	mutateMu       sync.Mutex
	aliasGroupHook func(context.Context, [][]string, [][]string) error

	// trigger signals Run's debounce loop that a broadcast is needed.
	// Buffered(1) and only ever sent to non-blockingly: a pending signal
	// already covers any further changes until Run drains it, which is
	// exactly the coalescing trustShareDebounce documents. Created once in
	// HyfaeModule's New (module construction happens once per engine; Run
	// is likewise only ever started once), not per Provision, so it stays
	// valid across a Restart.
	trigger chan struct{}

	// refreshMu guards the in-progress refresh-sequence assemblies
	// (trust-share-slices): a sender's complete vector arrives as chunked
	// events, and the GC half of the ingest may only fire once every
	// chunk of one sequence has been seen — a gap must never masquerade
	// as retraction. Keyed sender|epoch; abandoned assemblies age out
	// lazily at TrustRefreshAssemblyTTL.
	refreshMu sync.Mutex
	refreshes map[string]*refreshAssembly
	// lastRefresh records, per sender, when this node last accepted any
	// trust event from them — ticket 06's stale-window ask scheduler
	// reads it, and every accepted share or chunk updates it.
	// lastAsked records when this node last ASKED that sender: the ask
	// resets the staleness clock, or a slow answer turns one stale entry
	// into an ask flood.
	lastRefresh map[string]time.Time
	lastAsked   map[string]time.Time

	// pendingAsks is the coalescer for incoming trust-refresh asks
	// (ticket 04): asks for the same author arriving inside
	// TrustAskCoalesceWindow answer with ONE public refresh, at the most
	// conservative cursor seen (the asker with the least holds wins —
	// a complete answer covers every asker anyway). askSignal wakes Run
	// to arm the window timer; deadline-keeping lives in Run's select so
	// everything dies with the engine's context instead of leaking
	// AfterFunc timers past Shutdown.
	askMu       sync.Mutex
	pendingAsks map[string]pendingAsk
	askSignal   chan struct{}
}

// pendingAsk is one coalescing author entry: the conservative cursor and
// when its window fires.
type pendingAsk struct {
	cursor   time.Time // zero = an asker who holds nothing; send everything first
	deadline time.Time
}

// refreshAssembly accumulates one sender's chunked refresh sequence.
// keep accumulates the cells the pass has carried so far: when the last
// chunk lands, keep is exactly the sender's enumeration, and
// CompletePeerRefresh retracts everything the sender's matrix holds
// beyond it.
type refreshAssembly struct {
	count     int
	seen      map[int]struct{}
	keep      map[string]map[string]struct{}
	lastTouch time.Time
	// reAsked latches the one immediate re-ask a gapped assembly earns.
	reAsked bool
}

func (*Rating) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID: "rating",
		New: func() module.Module {
			return &Rating{
				trigger:     make(chan struct{}, 1),
				refreshes:   make(map[string]*refreshAssembly),
				lastRefresh: make(map[string]time.Time),
				lastAsked:   make(map[string]time.Time),
				pendingAsks: make(map[string]pendingAsk),
				askSignal:   make(chan struct{}, 1),
			}
		},
	}
}

var (
	_ module.Provisioner = (*Rating)(nil)
	_ module.Validator   = (*Rating)(nil)
	_ module.Handler     = (*Rating)(nil)
	_ module.Subscriber  = (*Rating)(nil)
	_ module.Worker      = (*Rating)(nil)
)

// Provision assembles a fresh state before installing it, so a concurrent
// reader (via snapshot) sees either the complete old configuration or the
// complete new one, never a partial mix — Restart calls this again on an
// identity change, and Engine.Handle is not serialized against Restart, so
// this module cannot assume Provision only ever runs once undisturbed.
//
// The engine is rebuilt and rehydrated from wotStore every time, including
// on a Restart, rather than preserved: every write path in this module
// also persists through wotStore, so a fresh load is always safe and
// correct, not just simpler.
func (r *Rating) Provision(ctx module.Context) error {
	var st state
	st.publish = ctx.Publish
	st.wotCache = wot.NewCachedEngine()
	if ctx.Store != nil {
		st.notes = ctx.Store.Notes()
		st.ratings = ctx.Store.Ratings()
		st.disputes = ctx.Store.Disputes()
		st.wotStore = ctx.Store.WoT()
		st.follows = ctx.Store.Follows()
	}
	st.identity = ctx.Identity
	if ctx.Identity != nil {
		st.self = ctx.Identity.Pubkey()
	}

	st.quarantine = resolveQuarantine(ctx)
	st.appliedTags = resolveAppliedTags(ctx)
	st.emission = network.NewEmissionLimiter(func() time.Time { return Now() })
	st.shareEmission = network.NewEmissionLimiter(func() time.Time { return Now() })
	// askEmission meters this node's OWN trust-refresh asks (ticket 06's
	// scheduler and gap re-asks): the receiver-side EmissionBudgetTrustAsk
	// is what every peer enforces, so a node whose roster is huge must
	// price itself against the same number or its asks simply vanish at
	// the far end.
	st.askEmission = network.NewEmissionLimiter(func() time.Time { return Now() })

	st.engine = wot.NewWoTEngine(wot.DefaultConfig())
	st.engine.SetNow(func() time.Time { return Now() })
	if st.wotStore != nil {
		// Rehydrate in one call: the self vector is loaded and
		// materialised before the peer cells are merged (MergePeerCells'
		// own gatekeeping reads the score cache, which must already
		// reflect the just-loaded direct trust for a previously-accepted
		// sender to be accepted again on reload) — the ordering and its
		// reasoning live in wot.Rehydrate, shared with the topic module's
		// per-read cold path rather than maintained twice.
		engine, err := wot.Rehydrate(ctx, st.wotStore)
		if err != nil {
			return fmt.Errorf("rating: rehydrate trust graph: %w", err)
		}
		// One clock across engine, store stamps, and recompute horizons
		// (ticket 08): the closure dispatches dynamically so a test
		// rebinding Now advances an engine Provision built earlier.
		engine.SetNow(func() time.Time { return Now() })
		st.engine = engine
	}

	if host, err := ctx.Module("relayhost"); err == nil {
		if h, ok := host.(aliasBackfillHost); ok {
			st.aliasBackfill = h.Backfill()
			if st.aliasBackfill != nil {
				st.aliasBackfill.SetTagExpander(r.ResolveAliasGroup)
			}
		}
	}
	r.mu.Lock()
	r.st = st
	r.mu.Unlock()
	return nil
}

func (r *Rating) snapshot() state {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.st
}

// Validate rejects a configuration that could never actually rate a post
// or derive trust, before any module's background work begins.
func (r *Rating) Validate() error {
	st := r.snapshot()
	if st.self == "" {
		return fmt.Errorf("rating: no identity configured")
	}
	if st.notes == nil {
		return fmt.Errorf("rating: no store configured")
	}
	if st.publish == nil {
		return fmt.Errorf("rating: no publisher configured")
	}
	return nil
}

// applyTrustLocked writes evidence to both the live engine and its
// persisted backing store, without rematerializing the score cache —
// callers updating several targets in one logical operation (handleRate's
// per-tag loop) call RecalculateScores themselves, once, after the last
// write, instead of paying its full O(self-vector-size) cost per tag.
// Callers must hold mutateMu.
func (r *Rating) applyTrustLocked(ctx context.Context, st state, tag, target string, ev wot.Evidence) error {
	st.engine.SetSelf(tag, target, ev)
	return st.wotStore.SaveSelfRating(ctx, tag, target, ev, Now())
}

// applyTrust is applyTrustLocked for a single-target update, acquiring
// mutateMu itself and recalculating immediately — the shape setTrust and
// the dispute penalty both want. Schedules a debounced trust-share
// broadcast: this node's self vector just changed, and peers only ever
// learn that from us.
func (r *Rating) applyTrust(ctx context.Context, st state, tag, target string, ev wot.Evidence) error {
	r.mutateMu.Lock()
	defer r.mutateMu.Unlock()
	if err := r.applyTrustLocked(ctx, st, tag, target, ev); err != nil {
		return err
	}
	st.engine.RecalculateScores()
	r.scheduleBroadcast()
	return nil
}

// scheduleBroadcast signals Run's debounce loop, coalescing with any
// broadcast already pending (see trigger's own doc comment).
func (r *Rating) scheduleBroadcast() {
	select {
	case r.trigger <- struct{}{}:
	default:
	}
}

// Run debounces trust-share broadcasts: a change signals trigger, and the
// actual broadcast fires TrustShareDebounce after the first signal in a
// burst, not on every individual signal — see TrustShareDebounce's own
// doc comment for why a burst doesn't push the deadline back further.
func (r *Rating) Run(ctx context.Context) error {
	// Read once, not on every burst: TrustShareDebounce is a package-level
	// var only ever meant to be overridden by tests before any engine is
	// constructed (see its own doc comment) — reading it exactly once here
	// means this goroutine never touches the mutable global again after
	// Run starts, so a test's override (which happens-before engine.New,
	// which happens-before this goroutine is spawned) is race-free without
	// needing a mutex around a var production code never mutates at all.
	debounce := TrustShareDebounce
	askCoalesceWindow := AskCoalesceWindow
	staleWindow := StaleWindow
	sweepPeriod := StaleSweepPeriod
	if backfill := r.snapshot().aliasBackfill; backfill != nil {
		backfill.RequestKindsBackfill([]int{KindAlias, KindAliasWithdrawal}, 500)
	}

	var timer *time.Timer
	var deadline <-chan time.Time
	var askTimer *time.Timer
	var askDeadline <-chan time.Time
	// One deferred cleanup for Run's entire lifetime, not one per debounce
	// burst: a defer inside the loop below would accumulate one Stop call
	// per burst for as long as Run keeps running (process lifetime, in
	// production), leaking memory proportional to activity.
	defer func() {
		if timer != nil {
			timer.Stop()
		}
		if askTimer != nil {
			askTimer.Stop()
		}
	}()
	sweepTicker := time.NewTicker(sweepPeriod)
	defer sweepTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-sweepTicker.C:
			r.sweepStaleTrust(ctx, staleWindow)
		case <-r.trigger:
			if deadline == nil {
				timer = time.NewTimer(debounce)
				deadline = timer.C
			}
		case <-deadline:
			deadline = nil
			timer = nil // already fired; nothing left to Stop
			r.broadcastTrustShare(ctx)
		case <-r.askSignal:
			if askDeadline == nil {
				askTimer = time.NewTimer(askCoalesceWindow)
				askDeadline = askTimer.C
			}
		case <-askDeadline:
			askDeadline = nil
			askTimer = nil
			if r.answerDueAsks(ctx) {
				// Asks kept arriving while this window drained: arm the
				// next window instead of leaving them unsignaled.
				askTimer = time.NewTimer(askCoalesceWindow)
				askDeadline = askTimer.C
			}
		}
	}
}

// answerDueAsks fires every coalesced ask whose window closed, answering
// each with one public refresh, and reports whether any ask remains
// pending (so Run re-arms its timer).
func (r *Rating) answerDueAsks(ctx context.Context) bool {
	now := Now()
	type dueAsk struct {
		author string
		cursor time.Time
	}
	var dueAsks []dueAsk
	r.askMu.Lock()
	for author, p := range r.pendingAsks {
		if !p.deadline.After(now) {
			dueAsks = append(dueAsks, dueAsk{author: author, cursor: p.cursor})
			delete(r.pendingAsks, author)
		}
	}
	remaining := len(r.pendingAsks)
	r.askMu.Unlock()
	for _, d := range dueAsks {
		r.publishTrustRefresh(ctx, d.author, d.cursor)
	}
	return remaining > 0
}

// registerAsk folds an incoming ask into the coalescer: the most
// conservative cursor wins (zero — "I hold nothing" — beats any stamp
// cursor, because a complete answer covers every asker regardless), and
// the deadline stays at the FIRST ask's window, never pushed back — the
// same no-push semantics TrustShareDebounce documents for bursts of
// local writes.
func (r *Rating) registerAsk(author string, cursor time.Time) {
	r.askMu.Lock()
	defer r.askMu.Unlock()
	if p, ok := r.pendingAsks[author]; ok {
		switch {
		case cursor.IsZero():
			p.cursor = time.Time{}
		case !p.cursor.IsZero() && cursor.Before(p.cursor):
			p.cursor = cursor
		}
		r.pendingAsks[author] = p
		return
	}
	r.pendingAsks[author] = pendingAsk{
		cursor:   cursor,
		deadline: Now().Add(AskCoalesceWindow),
	}
}

// scheduleAsk wakes Run to arm (or confirm) the coalescing window.
func (r *Rating) scheduleAsk() {
	select {
	case r.askSignal <- struct{}{}:
	default:
	}
}

// sweepStaleTrust is the stale-window scheduler (ticket 06): every
// TrustStaleSweepPeriod, scan the roster — senders with stored cells,
// exactly the set the discount engine still reads through — and ask any
// sender whose last heard trust event is older than the stale window.
// The ask names the cursor "newest stamp I hold from this sender", so the
// answer's first chunks carry exactly what is missing. Ask emission is
// self-priced against the same budget every peer enforces on receipt: a
// huge roster sheds, it does not flood.
func (r *Rating) sweepStaleTrust(ctx context.Context, staleWindow time.Duration) {
	st := r.snapshot()
	if st.wotStore == nil || st.identity == nil || st.publish == nil || st.askEmission == nil {
		return
	}
	// Roster-sized, never matrix-sized: one row per sender with its
	// newest stamp.
	newest, err := st.wotStore.LoadPeerRoster(ctx)
	if err != nil {
		return // a read failure must not become an ask storm
	}
	now := Now()
	r.refreshMu.Lock()
	lastHeard := make(map[string]time.Time, len(newest))
	for sender := range newest {
		lastHeard[sender] = maxTime(r.lastRefresh[sender], r.lastAsked[sender])
	}
	r.refreshMu.Unlock()
	for sender, heard := range lastHeard {
		if !heard.IsZero() && now.Sub(heard) <= staleWindow {
			continue
		}
		cursor := newest[sender]
		if !r.publishAsk(ctx, st, sender, cursor) {
			continue // over the ask budget: shed, retry next sweep
		}
		// The ask itself resets the sender's staleness clock: without
		// this, every sweep until the answer lands re-asks, and a slow
		// answer turns one stale entry into an ask flood.
		r.refreshMu.Lock()
		r.lastAsked[sender] = now
		r.refreshMu.Unlock()
	}

	// The GC backstop rides the same sweep: a cell unheard for
	// TrustCellGCDays dies even without a complete pass, in the engine
	// and in the store — the same persistence rule the refresh GC has.
	cutoff := now.Add(-network.TrustCellGCDays * 24 * time.Hour)
	for _, cell := range st.engine.PrunePeerCellsBefore(cutoff) {
		if err := st.wotStore.DeletePeerRating(ctx, cell.Sender, cell.Tag, cell.Target); err != nil {
			continue // a failed delete retries next sweep; never block the roster
		}
	}
}

// maxTime returns the later of two times; both zero yields zero.
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// publishAsk signs and publishes one trust-refresh ask for sender's
// table, gated on the node's own ask emission ledger. Returns whether the
// ask went out.
func (r *Rating) publishAsk(ctx context.Context, st state, sender string, cursor time.Time) bool {
	if !st.askEmission.Allow(st.self, network.KindTrustAsk, network.VerdictUnknown, network.EmissionBudgetTrustAsk) {
		return false
	}
	evt, err := r.buildTrustAsk(st.self, sender, cursor, st.identity)
	if err != nil {
		return false
	}
	return st.publish.Publish(ctx, evt) == nil
}

// broadcastTrustShare publishes one public signed event: the hot slice of
// this node's directly-held evidence — capped freshest cells, not the
// whole vector (trust-share-slices). There is no recipient computation:
// received evidence is never re-broadcast, which keeps propagation
// loop-free. Debounce coalesces changes and the generic emission budget
// bounds the public event stream. Failure is best-effort under a
// deliberately weakened guarantee: a lost slice is healed by the
// receivers' stale-window ask (TrustStaleWindow), not by the next
// change — the next change carries a different slice.
func (r *Rating) broadcastTrustShare(ctx context.Context) {
	st := r.snapshot()
	if st.wotStore == nil || st.identity == nil || st.publish == nil || st.shareEmission == nil {
		return
	}
	if !st.shareEmission.Allow(st.self, KindTrustShare, network.VerdictUnknown, network.EmissionBudgetTrustShare) {
		return
	}

	// The hot slice (trust-share-slices): the freshest cells up to
	// BudgetTrustShareCellsPerEvent, stamp-descending, raw aggregates at
	// their own stamps. A cell whose mass has decayed below the
	// threshold is omitted — honest absence, and the sender's own
	// enumeration in a full refresh omits it identically, so the
	// receiver's complete-pass GC retracts it there too. No
	// decay-to-send: the stamp rides the cell and the receiver ages it,
	// so pre-decaying here would decay the testimony twice over.
	stamped, err := st.wotStore.LoadSelfVectorStamped(ctx)
	if err != nil {
		return
	}
	now := Now()
	cells := make([]wireCell, 0, len(stamped))
	for _, cell := range stamped {
		if wot.Decayed(cell.Ev, cell.MaterializedAt, now).Mass() < wot.DefaultConfig().Threshold {
			continue
		}
		cells = append(cells, wireCell{
			Tag:    cell.Tag,
			Target: cell.Target,
			R:      cell.Ev.R,
			W:      cell.Ev.W,
			Stamp:  cell.MaterializedAt.Unix(),
		})
	}
	sort.Slice(cells, func(i, j int) bool { return cells[i].Stamp > cells[j].Stamp })
	if len(cells) > network.BudgetTrustShareCellsPerEvent {
		cells = cells[:network.BudgetTrustShareCellsPerEvent]
	}
	payload, err := json.Marshal(wireTrustShare{Mode: wireTrustSharePartial, Cells: cells})
	if err != nil {
		return
	}
	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindTrustShare,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(now.Unix()),
	}
	if err := st.identity.Sign(&evt); err != nil {
		return
	}
	_ = st.publish.Publish(ctx, evt)
}

// RateRequest rates a post on both axes at once. Quality must be in
// [0,1] and Agreement in [-1,1] — the ranges wot.WoTEngine's selfVector
// and the domain model both assume. Quality 0.5 records a neutral
// judgment but abstains from author-trust evidence.
type RateRequest struct {
	PostID    string  `json:"postId"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
}

// RateResponse echoes the persisted rating and the author's newly
// recomputed trust under every tag the post carries.
type RateResponse struct {
	Rating repository.Rating `json:"rating"`
	// UpdatedTrust maps each of the post's tags to the author's new
	// per-tag projected trust from all non-neutral quality evidence this
	// rater has given that author under that tag, including this one.
	UpdatedTrust map[string]float64 `json:"updatedTrust"`
	// Published is false when the rating was saved locally but the
	// network send failed — the rating still exists and already updated
	// trust either way (see the post module's own CreateResponse for why
	// this is a successful-but-unpublished result, not an error: module.Op
	// never delivers a response payload alongside an error).
	Published bool `json:"published"`
}

// SetTrustRequest directly overrides trust in person under tag — the
// cold-start escape hatch for a person with no rated content yet. Score
// must be in [0,1].
type SetTrustRequest struct {
	Tag    string  `json:"tag"`
	Person string  `json:"person"`
	Score  float64 `json:"score"`
}

// SetTrustResponse echoes the requested directional trust lean.
type SetTrustResponse struct {
	Score float64 `json:"score"`
}

// TrustRequest asks this node's current trust in person under tag.
type TrustRequest struct {
	Tag     string `json:"tag"`
	Person  string `json:"person"`
	Literal bool   `json:"literal,omitempty"`
}

// TrustResponse carries the looked-up projected trust. Found is false
// when no current evidence survives pruning under tag, including a
// history containing only neutral-quality abstentions.
type TrustResponse struct {
	Score float64 `json:"score"`
	Found bool    `json:"found"`
}

// SelfVectorRequest asks for the viewer's own trust settings: the
// whole self vector (tag → target → evidence), the write side of the
// web of trust. The trust-thresholds screen renders it and edits
// through setTrust.
type SelfVectorRequest struct{}

// SelfVectorEntry is one self-vector cell: the viewer's trust toward
// one person under one tag, as the projected probability P (the same
// scalar rating.trust reads — ½ for a neutral setting, since the
// evidence alone cannot recover the lean a mass-parameterized setter
// chose) plus the evidence mass behind it (mass shrinks with
// forgetting).
type SelfVectorEntry struct {
	Tag    string  `json:"tag"`
	Person string  `json:"person"`
	Score  float64 `json:"score"`
	Mass   float64 `json:"mass"`
}

// SelfVectorResponse lists the cells. Empty-tag rows carry the
// overall (untagged) axis — tag "" is a real key in the vector.
type SelfVectorResponse struct {
	Entries []SelfVectorEntry `json:"entries"`
}

// TrustForPersonRequest asks this node's current trust in one person
// across several tags at once — the batched read the profile radar and
// the post card's tag-chip expertise numbers need (one op, not one
// rating.trust per tag).
type TrustForPersonRequest struct {
	Person  string   `json:"person"`
	Tags    []string `json:"tags"`
	Literal bool     `json:"literal,omitempty"`
}

// TrustForPersonResponse is one entry per requested tag with current
// evidence. Neutral-only or fully decayed history is absent from the map —
// the radar renders a missing axis, not a fake zero spoke.
type TrustForPersonResponse struct {
	Trust map[string]float64 `json:"trust"`
}

// TrustBreakdownRequest asks for the fan-in rows behind the fused trust
// score of one person, per tag — the "why this number" read under the
// trust-breakdown sheet. Person stays a raw pubkey; naming is the
// frontend's profile store's job (the friendAgreements precedent).
type TrustBreakdownRequest struct {
	Person string   `json:"person"`
	Tags   []string `json:"tags"`
}

// TrustBreakdownPeer is one reporting peer's row: the owner's decayed
// trust in the peer (the discount weight and its uncertainty), the
// evidence the peer reported, and the discounted body that reached the
// fused pot. Rows reach the wire in the engine's deterministic order
// (discounted mass descending). A row whose discounted mass is zero
// is real news and is included: the peer spoke, and the owner's trust
// muted them out of the pot.
type TrustBreakdownPeer struct {
	Pubkey      string  `json:"pubkey"`
	Followed    bool    `json:"followed"`
	TrustP      float64 `json:"trustP"`
	TrustU      float64 `json:"trustU"`
	ReportedR   float64 `json:"reportedR"`
	ReportedW   float64 `json:"reportedW"`
	DiscountedR float64 `json:"discountedR"`
	DiscountedW float64 `json:"discountedW"`
}

// TrustBreakdownTag is one tag's decomposed position. ownR/ownW are the
// owner's own cell decayed to read-now; mass 0 is honest absence (only
// peers speak) — expose no own opinion to the UI in that case, per the
// absent-means-absent rule. fused* is the total the post card's
// trustForPerson number is a projection of (same fold, same day; the op
// recalcs before reading, per the wot package's rollover rule).
// Explained=false when there is nothing to decompose at all.
type TrustBreakdownTag struct {
	Explained bool                 `json:"explained"`
	OwnR      float64              `json:"ownR"`
	OwnW      float64              `json:"ownW"`
	Peers     []TrustBreakdownPeer `json:"peers"`
	FusedR    float64              `json:"fusedR"`
	FusedW    float64              `json:"fusedW"`
	FusedP    float64              `json:"fusedP"`
	FusedU    float64              `json:"fusedU"`
}

// TrustBreakdownResponse is one entry per requested tag.
type TrustBreakdownResponse struct {
	Tags map[string]TrustBreakdownTag `json:"tags"`
}

// FollowedTrustOfResponse is how publicly received peers whose trust shares
// MergePeerCells' gatekeeping honored report trusting self, per tag. The legacy
// operation name is unchanged, but no relationship gate remains. Tags come
// from the data (PeerTagsFor): every tag at least one admitted peer
// reported self under. Empty means no peer has done so, not a flat zero.
type FollowedTrustOfResponse struct {
	Tags []FriendTrustTag `json:"tags"`
}

// FriendTrustTag is one radar axis for the own profile.
type FriendTrustTag struct {
	Tag   string  `json:"tag"`
	Score float64 `json:"score"`
	Peers int     `json:"peers"`
}

// DisputeRequest claims tag is irrelevant to a specific post (tag-repair).
// Tag must actually be one of the post's tags.
type DisputeRequest struct {
	PostID string `json:"postId"`
	Tag    string `json:"tag"`
}

// DisputeResponse echoes the persisted, pending dispute.
type DisputeResponse struct {
	Dispute   repository.TagDispute `json:"dispute"`
	Published bool                  `json:"published"`
}

// ResolveDisputeRequest judges a specific pending dispute. A trusted
// member of the tag (from the resolver's own point of view — trust has no
// global authority) resolving one invalid is what applies the cost.
type ResolveDisputeRequest struct {
	PostID         string `json:"postId"`
	Tag            string `json:"tag"`
	DisputerPubkey string `json:"disputerPubkey"`
	Valid          bool   `json:"valid"`
}

// ResolveDisputeResponse echoes the resolved dispute.
type ResolveDisputeResponse struct {
	Dispute repository.TagDispute `json:"dispute"`
}

// FollowedAgreementsRequest asks how authors this node follows stated
// agreement on a specific post. The operation name is retained on the wire.
type FollowedAgreementsRequest struct {
	PostID string `json:"postId"`
}

// FriendAgreement is one followed author's real, individually attributed
// agreement on a post — never blended with anyone else's into a single
// number (ADR 0009). Trust in the author orders the list; it is not
// derived agreement.
type FriendAgreement struct {
	FollowedPubkey string  `json:"followedPubkey"`
	Agreement      float64 `json:"agreement"`
	Trust          float64 `json:"trust"`
}

// FriendSplit is the per-post badge state beside the agreements list
// (ticket 09): the reader's own perception of conflict among their
// friends' real stated stances — fused with trust and dependence
// discounts (disagreement.go) — read as one of three states. It
// aggregates nobody's identity away into a prediction: every horn of
// the fused opinion is traceable to the individually-attributed rows
// in Agreements, which remain the primary surface.
type FriendSplit struct {
	// State is "split" (real conflicting testimony: both horns carry
	// belief mass), "consensus" (one side dominant), or "thin"
	// (nobody has spoken yet, or almost). Thresholds in
	// disagreement.go.
	State       string  `json:"state"`
	Belief      float64 `json:"belief"`
	Disbelief   float64 `json:"disbelief"`
	Uncertainty float64 `json:"uncertainty"`
	// DissentersApproving lists friends whose history says they
	// usually disagree with SELF but who landed on self's side on this
	// post — the (self, rater) legs' display flavor ("your usual
	// dissenter approves this"). Display only, never a weight
	// (decision 11's prohibition).
	DissentersApproving []string `json:"dissentersApproving,omitempty"`
}

// FollowedAgreementsResponse lists every followed author who rated the post,
// most-trusted first. Split is the fused badge state beside the list —
// new computation beside it, not inside it (ADR 0009 holds for the
// list exactly as before).
type FollowedAgreementsResponse struct {
	Agreements []FriendAgreement `json:"agreements"`
	Split      *FriendSplit      `json:"split,omitempty"`
}

// DisputesForPostRequest asks for one post's tag-repair disputes — the
// read a post screen's repair list renders.
type DisputesForPostRequest struct {
	PostID string `json:"postId"`
}

// DisputesForPostResponse lists the post's disputes, most recently
// raised first.
type DisputesForPostResponse struct {
	Disputes []repository.TagDispute `json:"disputes"`
}

// HistoryRequest asks for this node's own rating history (lvp-finishing
// ticket 03): every rating self has given, newest first. Person optionally
// filters to one ratee's posts; empty means all. Limit defaults to 100,
// capped at 500 — a scrolling history screen pages with a cursor of "older
// than the last item's createdAt", not an unbounded dump.
type HistoryRequest struct {
	Person string `json:"person"`
	Limit  int    `json:"limit"`
}

// HistoryResponse lists the ratings self has given. Each row is the
// rating itself plus the rated post's excerpt and tags (joined in the
// repo query, not re-fetched per row) so the reputation tab and history
// screen render from this one response. RaterPubkey is always self's own
// pubkey — the history is inherently first-person.
type HistoryResponse struct {
	Ratings []repository.RatingHistoryItem `json:"ratings"`
}

func (r *Rating) Operations() []module.Operation {
	return []module.Operation{
		module.Op("rate", r.handleRate),
		module.Op("setTrust", r.handleSetTrust),
		module.Op("trust", r.handleTrust),
		module.Op("selfVector", r.handleSelfVector),
		module.Op("dispute", r.handleDispute),
		module.Op("resolveDispute", r.handleResolveDispute),
		module.Op("followedAgreements", r.handleFollowedAgreements),
		module.Op("disputesFor", r.handleDisputesForPost),
		module.Op("declareAlias", r.handleDeclareAlias),
		module.Op("aliasesFor", r.handleAliasesFor),
		module.Op("aliasOverview", r.handleAliasOverview),
		module.Op("aliasPreview", r.handleAliasPreview),
		module.Op("acceptAliases", r.handleAcceptAliases),
		module.Op("dismissAliases", func(ctx context.Context, req AliasPairActionRequest) (struct{}, error) {
			return struct{}{}, r.handleDismissAliases(ctx, req)
		}),
		module.Op("undoDismissAlias", func(ctx context.Context, req AliasPairDismissUndoRequest) (struct{}, error) {
			return struct{}{}, r.handleUndoDismissAlias(ctx, req)
		}),
		module.Op("removeAliases", func(ctx context.Context, req AliasPairActionRequest) (struct{}, error) {
			return struct{}{}, r.handleRemoveAliases(ctx, req)
		}),
		module.Op("undoRemoveAliases", func(ctx context.Context, req AliasPairActionRequest) (struct{}, error) {
			return struct{}{}, r.handleUndoRemoveAliases(ctx, req)
		}),
		module.Op("withdrawAlias", r.handleWithdrawAlias),
		module.Op("setAliasDisplay", func(ctx context.Context, req SetAliasDisplayRequest) (struct{}, error) {
			return struct{}{}, r.handleSetAliasDisplay(ctx, req)
		}),
		module.Op("history", r.handleHistory),
		module.Op("get", r.handleGet),
		module.Op("trustForPerson", r.handleTrustForPerson),
		module.Op("trustBreakdown", r.handleTrustBreakdown),
		module.Op("followedTrustOf", r.handleFollowedTrustOf),
	}
}

// GetRequest asks for this node's own current rating of one post.
type GetRequest struct {
	PostID string `json:"postId"`
}

// GetResponse is the node's own stored rating, exactly as rated —
// both axes at full precision, so the compass re-opens where the user
// left it rather than assuming a fresh center. Rated=false with zero
// axes when self has never rated the post.
type GetResponse struct {
	Rated     bool    `json:"rated"`
	Agreement float64 `json:"agreement"`
	Quality   float64 `json:"quality"`
	// Source is the row's provenance (implicit-endorsement spec Q7):
	// "compass" for self's own rating, "repost"/"reaction" for a row the
	// endorsement path derived for self. Empty means unrated.
	Source string `json:"source"`
}

// handleGet reads self's own rating of a post back at full precision.
// The read-back contract the compass depends on: rating a post, then
// re-opening its compass, must show the exact position stored —
// agreement included, which every aggregate display (stars, averages)
// omits, and whose loss reads to the user as "left/right is ignored".
func (r *Rating) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	st := r.snapshot()
	rt, err := st.ratings.Get(ctx, req.PostID, st.self)
	if errors.Is(err, repository.ErrNotFound) {
		return GetResponse{}, nil // never rated: an honest zero, not an error
	}
	if err != nil {
		return GetResponse{}, fmt.Errorf("rating: look up own rating for %q: %w", req.PostID, err)
	}
	return GetResponse{Rated: true, Agreement: rt.Agreement, Quality: rt.Quality, Source: rt.Source}, nil
}

// handleFollowedAgreements shows each direct friend's own, real, stated
// agreement on a post — ADR 0009: agreement is never derived or estimated
// for anyone, only ever shown as the real value the person themselves
// broadcast, ordered (never blended) by how much this node trusts them.
//
// The Split field beside the list is this node's OWN reading of where
// its friends' testimony points (ticket 09): the same real stated
// values, fused with trust and the co-rating dependence discount into
// a badge the post view explains AGAINST the list — "these friends,
// these stances". The ADR's prohibition is why the badge is a state of
// the reader's perception rather than a number attributed to anyone:
// it never derives, predicts, or speaks for a friend who did not
// speak; the list stays untouched so a future reader cannot "improve"
// the badge into a blend without touching the surface this comment
// guarantees.
func (r *Rating) handleFollowedAgreements(ctx context.Context, req FollowedAgreementsRequest) (FollowedAgreementsResponse, error) {
	st := r.snapshot()
	post, err := st.notes.Get(ctx, req.PostID)
	if err != nil {
		return FollowedAgreementsResponse{}, fmt.Errorf("rating: look up post %q: %w", req.PostID, err)
	}
	followed, err := st.follows.List(ctx, st.self)
	if err != nil {
		return FollowedAgreementsResponse{}, fmt.Errorf("rating: list followed authors: %w", err)
	}

	var out []FriendAgreement
	for _, pubkey := range followed {
		rt, err := st.ratings.Get(ctx, req.PostID, pubkey)
		if err != nil {
			continue // this followed author has not rated the post
		}
		out = append(out, FriendAgreement{
			FollowedPubkey: pubkey,
			Agreement:      rt.Agreement,
			Trust:          averageTrust(st.engine, post.Tags, pubkey),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Trust != out[j].Trust {
			return out[i].Trust > out[j].Trust
		}
		return out[i].FollowedPubkey < out[j].FollowedPubkey
	})

	// The legs table read: every speaker's pair stats with every other
	// speaker (dependence weights), and self's own stats with the
	// speakers (the flavor leg — never a weight).
	speakerStats := make(map[string]map[string]repository.CoRatingStat, len(out))
	for _, s := range out {
		stats, err := st.ratings.CoRatedStats(ctx, s.FollowedPubkey)
		if err != nil {
			return FollowedAgreementsResponse{}, fmt.Errorf("rating: co-rated stats of %q: %w", s.FollowedPubkey, err)
		}
		byPartner := make(map[string]repository.CoRatingStat, len(stats))
		for _, row := range stats {
			byPartner[row.Partner] = row
		}
		speakerStats[s.FollowedPubkey] = byPartner
	}

	fused := fusedFriendStatements(out, speakerStats)
	b, d, u := fused.Opinion()
	split := &FriendSplit{State: friendSplitState(b, d, u), Belief: b, Disbelief: d, Uncertainty: u}

	if selfRating, err := st.ratings.Get(ctx, req.PostID, st.self); err == nil {
		selfStats, err := st.ratings.CoRatedStats(ctx, st.self)
		if err != nil {
			return FollowedAgreementsResponse{}, fmt.Errorf("rating: co-rated stats of self: %w", err)
		}
		byPartner := make(map[string]repository.CoRatingStat, len(selfStats))
		for _, row := range selfStats {
			byPartner[row.Partner] = row
		}
		split.DissentersApproving = usualDissentersApproving(out, byPartner, selfRating.Agreement, true)
	}
	return FollowedAgreementsResponse{Agreements: out, Split: split}, nil
}

// handleDisputesForPost lists one post's tag-repair disputes, most
// recently raised first. Everyone's disputes for the post, not just
// self's: which repairs exist is public state (each was a published
// claim), honoring them is the resolver's private call. A storeless
// engine gets an empty list, not an error — the degrade-without-store
// shape every read op here uses.
func (r *Rating) handleDisputesForPost(ctx context.Context, req DisputesForPostRequest) (DisputesForPostResponse, error) {
	if req.PostID == "" {
		return DisputesForPostResponse{}, fmt.Errorf("rating: postId is required")
	}
	st := r.snapshot()
	if st.disputes == nil {
		return DisputesForPostResponse{Disputes: []repository.TagDispute{}}, nil
	}
	disputes, err := st.disputes.ListForPost(ctx, req.PostID)
	if err != nil {
		return DisputesForPostResponse{}, fmt.Errorf("rating: list disputes for %q: %w", req.PostID, err)
	}
	return DisputesForPostResponse{Disputes: disputes}, nil
}

// handleHistory lists this node's own ratings, newest first, optionally
// filtered to one ratee — the reputation tab's and the WoT history
// screen's data source. A storeless engine gets an empty list, not an
// error: the same degrade-without-store shape handleDisputesForPost uses.
func (r *Rating) handleHistory(ctx context.Context, req HistoryRequest) (HistoryResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	st := r.snapshot()
	if st.ratings == nil {
		return HistoryResponse{Ratings: []repository.RatingHistoryItem{}}, nil
	}
	rts, err := st.ratings.ListByRater(ctx, st.self, req.Person, limit)
	if err != nil {
		return HistoryResponse{}, fmt.Errorf("rating: list own ratings: %w", err)
	}
	if rts == nil {
		rts = []repository.RatingHistoryItem{}
	}
	return HistoryResponse{Ratings: rts}, nil
}

// averageTrust is this node's own trust in person, averaged across tags —
// the same "credit every tag" symmetry ADR 0008 uses for rating a
// multi-tag post, applied here to ordering by trust instead.
func averageTrust(engine *wot.WoTEngine, tags []string, person string) float64 {
	if len(tags) == 0 {
		return 0
	}
	var sum float64
	for _, tag := range tags {
		score, _ := engine.GetScore(tag, person)
		sum += score
	}
	return sum / float64(len(tags))
}

// handleRate signs and publishes a plain rating event tagged with the
// rated post (e), its author (p), and every tag the post carries — so any
// standard client sees exactly which tags this rating applies to without
// re-fetching the post — then persists it and recomputes the author's
// trust under each of those tags from every rating this rater has ever
// given that author under it (ADR 0008: a multi-tag post credits its
// author in every tag it carries, no mechanical splitting).
func (r *Rating) handleRate(ctx context.Context, req RateRequest) (RateResponse, error) {
	if req.Quality < 0 || req.Quality > 1 {
		return RateResponse{}, fmt.Errorf("rating: quality must be in [0,1], got %v", req.Quality)
	}
	if req.Agreement < -1 || req.Agreement > 1 {
		return RateResponse{}, fmt.Errorf("rating: agreement must be in [-1,1], got %v", req.Agreement)
	}

	st := r.snapshot()
	post, err := st.notes.Get(ctx, req.PostID)
	if err != nil {
		return RateResponse{}, fmt.Errorf("rating: look up post %q: %w", req.PostID, err)
	}
	// The community tag's rating leg (the owner's unification ask): the
	// credited set is the post's author tags PLUS this viewer's applied
	// community tags — the same cut the feed's amber chips render, so a
	// community tag is rateable exactly like an author tag and a rating
	// credits the author's trust under it. Nil seam (no moderation) or a
	// derivation failure degrade to author tags only: the rating never
	// fails because its tag enrichment did.
	credited := post.Tags
	if st.appliedTags != nil {
		applied, tagErr := st.appliedTags.AppliedTagsForPosts(ctx, []string{post.ID})
		if tagErr != nil {
			slog.Warn("rating: applied tag read failed; rating credits author tags only",
				"post", post.ID, "error", tagErr)
		} else if extra := applied[post.ID]; len(extra) > 0 {
			credited = creditedTags(post.Tags, extra)
		}
	}

	payload, err := json.Marshal(wireRating{Agreement: req.Agreement, Quality: req.Quality})
	if err != nil {
		return RateResponse{}, fmt.Errorf("rating: marshal: %w", err)
	}
	evt := nostr.Event{
		PubKey:  st.self,
		Kind:    KindRating,
		Content: string(payload),
		// The event carries the module clock, matching the row below:
		// FakeNetwork's loopback redelivers this event into this node's
		// own ratings subscription, and ingestRating rewrites the row's
		// created_at from the event — a real-clock event would refresh
		// a fake-clock row mid-test and (in production) nothing depends
		// on second-level precision either way.
		CreatedAt: nostr.Timestamp(Now().Unix()),
	}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", post.ID}, nostr.Tag{"p", post.Author.Node.Pubkey})
	if post.Kind == 31923 && len(post.Raw) > 0 {
		var calendarEvent nostr.Event
		if json.Unmarshal(post.Raw, &calendarEvent) == nil {
			if d := calendarEvent.Tags.GetD(); d != "" {
				evt.Tags = append(evt.Tags, nostr.Tag{"a", fmt.Sprintf("31923:%s:%s", calendarEvent.PubKey, d)})
			}
		}
	}
	for _, tag := range credited {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := st.identity.Sign(&evt); err != nil {
		return RateResponse{}, fmt.Errorf("rating: sign: %w", err)
	}

	rt := repository.Rating{
		PostID:       post.ID,
		RaterPubkey:  st.self,
		AuthorPubkey: post.Author.Node.Pubkey,
		Agreement:    req.Agreement,
		Quality:      req.Quality,
		CreatedAt:    Now().Unix(),
		Source:       "compass",
	}

	updated, err := func() (map[string]float64, error) {
		r.mutateMu.Lock()
		defer r.mutateMu.Unlock()

		if err := st.ratings.Save(ctx, rt); err != nil {
			return nil, fmt.Errorf("rating: save: %w", err)
		}

		updated := make(map[string]float64, len(credited))
		now := Now()
		for _, tag := range credited {
			compass, err := st.ratings.QualityHistoryForAuthorTag(ctx, st.self, post.Author.Node.Pubkey, tag)
			if err != nil {
				return nil, fmt.Errorf("rating: recompute trust for tag %q: %w", tag, err)
			}
			// ADR 0039: trust is stored as evidence, not a score — each
			// directional quality adds only its asserted side, with mass
			// proportional to distance from neutral; q = 0.5 abstains.
			// Evidence decays per row from its own commit time (ticket 08: the recompute
			// sums the AGED history, then applyTrust stamps now, and the
			// lazy-decay equivalence theorem is what makes that loop
			// exact). Ticket 06: the cell fuses this compass slice with
			// the author's mechanism-A alignment slice (their prediction
			// record) by count addition, so neither mechanism's
			// recompute clobbers the other's evidence. Alignment is
			// gated to graph members (Q3) — compass trust is self's own
			// judgement of work self chose to read, legitimate for
			// anyone.
			ev := decayedQualityEvidence(compass, now)
			if st.isGraphMember(ctx, post.Author.Node.Pubkey) {
				pairs, err := st.ratings.EndorserAlignmentForTag(ctx, post.Author.Node.Pubkey, st.self, tag)
				if err != nil {
					return nil, fmt.Errorf("rating: author alignment for tag %q: %w", tag, err)
				}
				ev = ev.Add(alignmentEvidence(pairs, now))
			}
			if err := r.applyTrustLocked(ctx, st, tag, post.Author.Node.Pubkey, ev); err != nil {
				return nil, fmt.Errorf("rating: apply trust for tag %q: %w", tag, err)
			}
			updated[tag] = ev.P()
		}
		// One recalculation for the whole rating, not one per tag: each
		// call is O(self-vector-size), and a multi-tag post would
		// otherwise pay that cost once per tag for no additional benefit.
		st.engine.RecalculateScores()
		r.scheduleBroadcast()
		return updated, nil
	}()
	if err != nil {
		return RateResponse{}, err
	}

	// Mechanism A maintenance: every other rater of this post has a
	// (prediction, truth) pair whose truth half just changed, so their
	// endorsement-derived trust needs recomputing. Logged-not-failed on
	// error (see recomputeAfterOwnRating) so maintenance can never fail
	// the user-facing rating op that triggered it.
	r.recomputeAfterOwnRating(ctx, req.PostID, credited)

	if err := st.publish.Publish(ctx, evt); err != nil {
		return RateResponse{Rating: rt, UpdatedTrust: updated, Published: false}, nil
	}
	return RateResponse{Rating: rt, UpdatedTrust: updated, Published: true}, nil
}

// handleTrustForPerson is the batched per-tag read the profile radar
// and the post card's tag-chip expertise numbers call: one request,
// every tag at once, straight off the materialised score cache.
func (r *Rating) handleTrustForPerson(ctx context.Context, req TrustForPersonRequest) (TrustForPersonResponse, error) {
	if req.Person == "" {
		return TrustForPersonResponse{}, fmt.Errorf("rating: person is required")
	}
	if req.Literal {
		st := r.snapshot()
		trust := make(map[string]float64, len(req.Tags))
		for _, tag := range req.Tags {
			if score, found := st.engine.GetScore(tag, req.Person); found {
				trust[tag] = score
			}
		}
		return TrustForPersonResponse{Trust: trust}, nil
	}
	engine, representatives, err := r.mergedTrustRead(ctx, req.Tags)
	if err != nil {
		return TrustForPersonResponse{}, err
	}
	trust := make(map[string]float64, len(req.Tags))
	for _, tag := range req.Tags {
		if score, found := engine.GetScore(representatives[tag], req.Person); found {
			trust[tag] = score
		}
	}
	return TrustForPersonResponse{Trust: trust}, nil
}

// TrustScores is the narrow sibling read used by sharing audiences. It keeps
// accepted-alias expansion identical to the public trustForPerson operation.
func (r *Rating) TrustScores(ctx context.Context, person string, tags []string) (map[string]float64, error) {
	response, err := r.handleTrustForPerson(ctx, TrustForPersonRequest{Person: person, Tags: tags})
	return response.Trust, err
}

// handleTrustBreakdown answers "why this number": the ExplainScore
// split off the LIVE engine, so the sheet's rows add up to exactly the
// fused score the feed and radar already show. One RecalculateScores
// first re-seals the materialised cache at the decay instant the split
// counts in — the wot package's day-rollover rule — making the sheet's
// total bit-identical to trustForPerson's answer on the same instant.
// A tag with nothing to decompose is Explained=false in the response,
// not an error and not a zero (the absent-means-absent rule).
func (r *Rating) handleTrustBreakdown(ctx context.Context, req TrustBreakdownRequest) (TrustBreakdownResponse, error) {
	if req.Person == "" {
		return TrustBreakdownResponse{}, fmt.Errorf("rating: person is required")
	}
	st := r.snapshot()
	st.engine.RecalculateScores()
	mergedEngine, representatives, err := r.mergedTrustRead(ctx, req.Tags)
	if err != nil {
		return TrustBreakdownResponse{}, err
	}
	followedSet := make(map[string]struct{})
	if st.follows != nil {
		if followed, err := st.follows.List(ctx, st.self); err == nil {
			for _, pubkey := range followed {
				followedSet[pubkey] = struct{}{}
			}
		}
	}
	out := make(map[string]TrustBreakdownTag, len(req.Tags))
	for _, tag := range req.Tags {
		ex, explained := mergedEngine.ExplainScore(representatives[tag], req.Person)
		if !explained {
			out[tag] = TrustBreakdownTag{Peers: []TrustBreakdownPeer{}}
			continue
		}
		peers := make([]TrustBreakdownPeer, 0, len(ex.Peers))
		for _, p := range ex.Peers {
			// The legacy wire field now means "followed". It decorates a row,
			// never gates it; senders outside the follow graph remain visible.
			_, followed := followedSet[p.SenderID]
			peers = append(peers, TrustBreakdownPeer{
				Pubkey:      p.SenderID,
				Followed:    followed,
				TrustP:      p.TrustP,
				TrustU:      p.TrustU,
				ReportedR:   p.Reported.R,
				ReportedW:   p.Reported.W,
				DiscountedR: p.Discounted.R,
				DiscountedW: p.Discounted.W,
			})
		}
		out[tag] = TrustBreakdownTag{
			Explained: true,
			OwnR:      ex.Own.R,
			OwnW:      ex.Own.W,
			Peers:     peers,
			FusedR:    ex.Fused.R,
			FusedW:    ex.Fused.W,
			FusedP:    ex.FusedP,
			FusedU:    ex.FusedU,
		}
	}
	return TrustBreakdownResponse{Tags: out}, nil
}

// handleFriendTrustOf is the own-profile radar's read: how peers whose
// public trust shares passed MergePeerCells' gatekeeping report trusting
// self, per tag. The name is retained for API compatibility; no follow
// relationship is required for admission. The tag set comes from the data
// itself — every tag any ingested peer reported self under — so the
// radar's axes are what peers actually talk about, never an assumed list.
// Reads through the shared cached engine (ticket 16), not the live one:
// the persisted peer matrix is the full record of what was ingested, and
// the write-counter epoch means direct-trust changes (or a test seeding
// rows after Provision) reflect on the very next read — a mutation bumps
// the counter, the cache rebuilds.
func (r *Rating) handleFollowedTrustOf(ctx context.Context, req struct{}) (FollowedTrustOfResponse, error) {
	st := r.snapshot()
	if st.wotStore == nil {
		return FollowedTrustOfResponse{}, nil
	}
	engine, err := st.wotCache.Get(ctx, st.wotStore)
	if err != nil {
		return FollowedTrustOfResponse{}, fmt.Errorf("rating: load trust graph: %w", err)
	}
	tags := engine.PeerTagsFor(st.self)
	out := make([]FriendTrustTag, 0, len(tags))
	for _, tag := range tags {
		score, peers := engine.PeerTrustIn(tag, st.self)
		if peers == 0 {
			continue
		}
		out = append(out, FriendTrustTag{Tag: tag, Score: score, Peers: peers})
	}
	return FollowedTrustOfResponse{Tags: out}, nil
}

// handleSelfVector answers with the viewer's own trust settings, read
// from the persisted self vector (display path: stored, not decayed —
// the screen edits what was set, decay is the engine's own concern).
func (r *Rating) handleSelfVector(ctx context.Context, req SelfVectorRequest) (SelfVectorResponse, error) {
	st := r.snapshot()
	vector, err := st.wotStore.LoadSelfVector(ctx)
	if err != nil {
		return SelfVectorResponse{}, fmt.Errorf("rating: self vector: %w", err)
	}
	resp := SelfVectorResponse{}
	for tag, byTarget := range vector {
		for target, ev := range byTarget {
			resp.Entries = append(resp.Entries, SelfVectorEntry{
				Tag:    tag,
				Person: target,
				Score:  ev.P(),
				Mass:   ev.Mass(),
			})
		}
	}
	sort.Slice(resp.Entries, func(i, j int) bool {
		if resp.Entries[i].Tag != resp.Entries[j].Tag {
			return resp.Entries[i].Tag < resp.Entries[j].Tag
		}
		return resp.Entries[i].Person < resp.Entries[j].Person
	})
	return resp, nil
}

func (r *Rating) handleSetTrust(ctx context.Context, req SetTrustRequest) (SetTrustResponse, error) {
	if req.Score < 0 || req.Score > 1 {
		return SetTrustResponse{}, fmt.Errorf("rating: score must be in [0,1], got %v", req.Score)
	}
	st := r.snapshot()
	// ADR 0039: a manual trust setting is directional pseudo-evidence
	// capped by the override strength E. Distance from neutral determines
	// the realized mass; t = 0.5 abstains. t = 0 is also stated absence
	// for this setter rather than a request to assert maximal distrust.
	ev := wot.FromLean(req.Score, wot.OverrideMass)
	if req.Score <= 0 {
		ev = wot.Evidence{}
	}
	if err := r.applyTrust(ctx, st, req.Tag, req.Person, ev); err != nil {
		return SetTrustResponse{}, fmt.Errorf("rating: set trust: %w", err)
	}
	return SetTrustResponse{Score: req.Score}, nil
}

// ApplyLocalTrust is the cross-module write path other modules'
// domain-level trust bumps route through (wiki's accept-version): a
// direct score for target under the empty tag (overall trust — the
// pre-v3 convention for wiki accept-version, which has no per-tag
// category), applied through this module's live engine and persisted,
// exactly like setTrust does. Exported not as API but so a sibling
// module can satisfy its own local interface with the engine-resolved
// instance (the relayhost pseudo-module's resolution pattern, in
// reverse: no module imports another module's package).
func (r *Rating) ApplyLocalTrust(ctx context.Context, target string, score float64) error {
	return r.ApplyTaggedTrust(ctx, "", target, score)
}

// ApplyTaggedTrust is ApplyLocalTrust for an explicit axis — the same
// live write (live engine sync, persistence, recalculation, debounced
// trust-share broadcast) under any tag the caller's domain reserves.
// It exists because moderation's flagging-trust axes (flag,
// flag:<value>, flag:tag/<tag>) are self-vector rows like any other:
// written around rating they sit in the store but never travel — the
// broadcast is change-triggered only (see scheduleBroadcast), so a
// vector that changes off the live path stays a secret until some
// unrelated rating re-fires it. ADR 0028's propagation model promises
// every self-vector row rides the share; this seam is how a non-rating
// writer keeps that promise.
func (r *Rating) ApplyTaggedTrust(ctx context.Context, tag, target string, score float64) error {
	st := r.snapshot()
	// Same pseudo-evidence convention as the manual trust setter (ADR
	// 0038): score is a lean, carried at the override strength. A lean
	// of zero is honest absence (zero mass, pruned), not full-mass
	// distrust — this seam is a LEAN setter, and the clamp-to-0 of a
	// step-down is the absence of standing, not negative testimony
	// (accumulated negative evidence arrives as real w, e.g. the
	// endorsement path's, and keeps its mass).
	if score <= 0 {
		return r.applyTrust(ctx, st, tag, target, wot.Evidence{})
	}
	return r.applyTrust(ctx, st, tag, target, wot.FromLean(score, wot.OverrideMass))
}

// ApplyTaggedEvidence is ApplyTaggedTrust for an evidence-bearing
// write: moderation's and community's vote-driven accruals carry real
// (r, w) counts now (ticket 05 — a vote is testimony, so an agree adds
// r and a disagree adds w instead of stepping a lean), and the
// lean-styled seam cannot carry them without re-rewriting the history.
// Same live-write path: engine sync, persistence, recalculation, and
// the debounced trust-share broadcast keep riding it.
func (r *Rating) ApplyTaggedEvidence(ctx context.Context, tag, target string, ev wot.Evidence) error {
	st := r.snapshot()
	return r.applyTrust(ctx, st, tag, target, ev)
}

func (r *Rating) handleTrust(ctx context.Context, req TrustRequest) (TrustResponse, error) {
	if req.Literal {
		score, found := r.snapshot().engine.GetScore(req.Tag, req.Person)
		return TrustResponse{Score: score, Found: found}, nil
	}
	engine, representatives, err := r.mergedTrustRead(ctx, []string{req.Tag})
	if err != nil {
		return TrustResponse{}, err
	}
	score, found := engine.GetScore(representatives[req.Tag], req.Person)
	return TrustResponse{Score: score, Found: found}, nil
}

// handleDispute publishes a signed tag-repair claim, after checking Tag
// was actually one of the post's tags — disputing a tag/post combination
// that never existed together can never be a legitimate tag-repair, and
// would otherwise let a resolver cost someone trust over a claim that
// made no sense to begin with. Publishing itself carries no local trust
// gate beyond that: whether to honor a dispute is entirely the concern of
// whoever later resolves it (handleResolveDispute), each from their own
// point of view — matching the gatekeeping-on-read-not-on-write pattern
// wot.WoTEngine's own peer-matrix ingestion already uses.
func (r *Rating) handleDispute(ctx context.Context, req DisputeRequest) (DisputeResponse, error) {
	st := r.snapshot()
	// ADR 0010 basic normalization before anything touches the tag: the
	// post's stored tags are normalized, so a dispute on "Go" must find
	// the row for "go" — and the stored dispute key must be the same
	// normalized form, or one logical tag splinters into dispute keys.
	req.Tag = normalizeTag(req.Tag)
	post, err := st.notes.Get(ctx, req.PostID)
	if err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: look up post %q: %w", req.PostID, err)
	}
	if !containsTag(post.Tags, req.Tag) {
		return DisputeResponse{}, fmt.Errorf("rating: post %q does not carry tag %q", req.PostID, req.Tag)
	}

	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindDispute,
		CreatedAt: nostr.Timestamp(Now().Unix()),
		Tags:      nostr.Tags{{"e", req.PostID}, {"t", req.Tag}},
	}
	if err := st.identity.Sign(&evt); err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: sign: %w", err)
	}

	d := repository.TagDispute{
		PostID:         req.PostID,
		Tag:            req.Tag,
		DisputerPubkey: st.self,
		CreatedAt:      Now().Unix(),
	}
	if err := st.disputes.Save(ctx, d); err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: save dispute: %w", err)
	}
	stored, err := st.disputes.Get(ctx, req.PostID, req.Tag, st.self)
	if err != nil {
		return DisputeResponse{}, fmt.Errorf("rating: reload dispute: %w", err)
	}

	if err := st.publish.Publish(ctx, evt); err != nil {
		return DisputeResponse{Dispute: stored, Published: false}, nil
	}
	return DisputeResponse{Dispute: stored, Published: true}, nil
}

// handleResolveDispute judges a pending dispute. A resolution of invalid
// halves the disputer's evidence mass in the disputed tag
// (disputePenaltyFactor, scaling their testimony so uncertainty absorbs
// the removed belief) — "wrongly disputing one costs the disputer trust
// in that tag" (ADR 0008). Resolve itself rejects a dispute that isn't
// currently pending (repository.ErrAlreadyResolved), so resolving twice
// can never compound the penalty or flip an already-applied verdict
// without reversing it.
func (r *Rating) handleResolveDispute(ctx context.Context, req ResolveDisputeRequest) (ResolveDisputeResponse, error) {
	st := r.snapshot()
	// Same normalization as handleDispute: the resolution must find the
	// row under the normalized key the dispute was stored under.
	req.Tag = normalizeTag(req.Tag)
	if _, err := st.disputes.Get(ctx, req.PostID, req.Tag, req.DisputerPubkey); err != nil {
		return ResolveDisputeResponse{}, fmt.Errorf("rating: look up dispute: %w", err)
	}
	if err := st.disputes.Resolve(ctx, req.PostID, req.Tag, req.DisputerPubkey, req.Valid); err != nil {
		return ResolveDisputeResponse{}, fmt.Errorf("rating: resolve dispute: %w", err)
	}

	if !req.Valid {
		// ADR 0039: the penalty acts on the disputer's testimony, not a
		// derived score — scaling the evidence mass by the penalty factor
		// regresses their opinion toward the base rate (uncertainty
		// absorbs the removed mass), which is the evidence-honest shape
		// of "costs the disputer trust in that tag."
		if current, found := st.engine.GetSelfEvidence(req.Tag, req.DisputerPubkey); found {
			if err := r.applyTrust(ctx, st, req.Tag, req.DisputerPubkey, current.Scale(disputePenaltyFactor)); err != nil {
				return ResolveDisputeResponse{}, fmt.Errorf("rating: apply dispute penalty: %w", err)
			}
		}
	}

	resolved, err := st.disputes.Get(ctx, req.PostID, req.Tag, req.DisputerPubkey)
	if err != nil {
		return ResolveDisputeResponse{}, fmt.Errorf("rating: reload dispute: %w", err)
	}
	return ResolveDisputeResponse{Dispute: resolved}, nil
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// normalizeTag applies the "basic normalization" ADR 0010 sanctions —
// trim + lowercase — the same rule post and topic apply to their tags.
// Dispute keys must live in that normalized space or "Go" and "go"
// splinter into two dispute records for one logical tag.
func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// Subscriptions ingests other parties' ratings and disputes for local
// visibility only (e.g. so a local arbiter reviewing a dispute can see who
// rated what) — neither ever feeds this node's own trust engine. The
// engine's self vector is this node's own direct opinion (ADR 0008/0009);
// accepting someone else's stated rating into it would silently
// substitute their opinion for ours. Propagation (ticket 09) instead
// flows through the separate "trust-shares" subscription below, into
// the engine's peerMatrix half, exactly as wot.MergePeerCells was
// always designed to be fed — never into selfVector.
//
// The public "ratings" and "disputes" subscriptions are volume-gated on
// the emitter side (flood-control ticket 01): an unknown-trust sender's
// ratings/disputes are capped per EmissionWindow before they ever reach
// Save, so unbounded storage growth from a stranger costs them headroom,
// not every subscriber. Public trust-shares have their own budget and
// signed-authorship, quarantine, and MergePeerCells admission checks below.
func (r *Rating) Subscriptions() []module.Subscription {
	subs := []module.Subscription{
		{
			Name: "ratings",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRating}}
			},
			Handle: r.ingestRating,
		},
		{
			Name: "disputes",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindDispute}}
			},
			Handle: r.ingestDispute,
		},
		{
			Name: "trust-shares",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindTrustShare}}
			},
			Handle: r.ingestTrustShare,
		},
		{
			Name: "trust-asks",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindTrustAsk}}
			},
			Handle: r.ingestTrustAsk,
		},
		{
			Name: "alias-declarations",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindAlias}}
			},
			Handle: r.ingestAlias,
		},
		{
			Name: "alias-withdrawals",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindAliasWithdrawal}}
			},
			Handle: r.ingestAliasWithdrawal,
		},
	}
	return append(subs, r.endorsements()...)
}

// ingestTrustShare admits a public trust-share by signed authorship, emission
// budget, quarantine status, and the WoT engine's own sender threshold. A
// follow is deliberately not an admission requirement: relationship
// status does not vouch for an entire evidence vector. Unknown
// senders get the normal bounded welcome allowance, while MergePeerCells'
// existing threshold keeps their testimony from entering the peer matrix
// prematurely.
//
// Ingest is merge-only (trust-share-slices): every arriving cell upserts
// by stamp arbitration and updates its last-seen. Retraction is the GC
// half, and it fires ONLY on a verified-complete refresh sequence — a
// partial hot slice or an incomplete chunk sequence never deletes
// anything, because with merge-only semantics an omission in a partial
// payload is "no news", never "revoked".
func (r *Rating) ingestTrustShare(ctx module.Context, evt *nostr.Event) error {
	if evt.Kind != KindTrustShare {
		return nil
	}
	r.recordSenderFirstSeen(ctx, evt)
	st := r.snapshot()
	if evt.PubKey == st.self {
		return nil // own evidence is already in selfVector, never peer testimony
	}
	if st.emission != nil {
		score, _, known := st.engine.GetOpinion("", evt.PubKey)
		if !st.emission.Allow(evt.PubKey, evt.Kind, network.ClassifyTrust(score, known), network.EmissionBudgetTrustShare) {
			return nil
		}
	}
	if st.vouchingFrozen(ctx, evt.PubKey) {
		return nil // ADR 0041: a quarantined key's testimony stops accruing, its history stays
	}

	w, ok := parseTrustShare([]byte(evt.Content))
	if !ok {
		ctx.Log.Warn("malformed trust-share event", "sender", evt.PubKey)
		return nil
	}
	now := Now()
	cells := make([]wot.PeerCell, 0, len(w.Cells))
	keep := make(map[string]map[string]struct{}, len(w.Cells))
	for _, c := range w.Cells {
		cells = append(cells, wot.PeerCell{
			Sender:   evt.PubKey,
			Tag:      c.Tag,
			Target:   c.Target,
			Ev:       wot.Evidence{R: c.R, W: c.W},
			Stamp:    time.Unix(c.Stamp, 0).UTC(),
			LastSeen: now,
		})
		if keep[c.Tag] == nil {
			keep[c.Tag] = make(map[string]struct{})
		}
		keep[c.Tag][c.Target] = struct{}{}
	}
	if !st.engine.MergePeerCells(cells) {
		return nil // wot.WoTEngine's own gatekeeping declined the sender
	}
	if err := st.wotStore.SavePeerCells(ctx, evt.PubKey, cells); err != nil {
		return fmt.Errorf("rating: persist trust share from %s: %w", evt.PubKey, err)
	}
	r.noteRefresh(evt.PubKey, now)

	complete := false
	if w.Mode == wireTrustShareRefresh {
		var keepSet map[string]map[string]struct{}
		var gap bool
		complete, keepSet, gap = r.assembleRefresh(evt.PubKey, w, keep)
		if complete {
			// The pass verified complete: the sender enumerated everything
			// it still holds, and omissions are retracts. Drops first,
			// then one recalc — the feed and every threshold read a
			// consistent cache. The dropped cells are deleted from the
			// store too: an in-memory-only retraction would resurrect on
			// the next restart.
			for _, cell := range st.engine.CompletePeerRefresh(evt.PubKey, keepSet) {
				if err := st.wotStore.DeletePeerRating(ctx, evt.PubKey, cell.Tag, cell.Target); err != nil {
					return fmt.Errorf("rating: retract trust cell from %s: %w", evt.PubKey, err)
				}
			}
		} else if gap {
			// A hole opened mid-sequence (a later chunk arrived over a
			// relay that lost an earlier one): re-ask immediately rather
			// than waiting out the stale window — the invariant is
			// "partial loss converges within <= stale window OR
			// immediately on a detected gap". Cursor zero: the full
			// sequence again, which is also the only honest repair when
			// the receiver cannot tell which chunk went missing. Once
			// per assembly — three lost chunks must not buy three asks.
			r.publishAsk(ctx, st, evt.PubKey, time.Time{})
		}
	}
	st.engine.RecalculateScores()
	return nil
}

// assembleRefresh records one refresh chunk against its sequence and, when
// the sequence just verified complete, hands back the pass's keep-set.
// Chunk integrity is the retraction guard: a sequence missing any chunk
// never verifies, and a stale abandoned assembly is dropped at
// TrustRefreshAssemblyTTL rather than being allowed to claim completeness
// with someone else's chunks.
func (r *Rating) assembleRefresh(sender string, w wireTrustShare, keep map[string]map[string]struct{}) (bool, map[string]map[string]struct{}, bool) {
	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()

	key := sender + "|" + w.Epoch
	now := Now()
	// Lazy TTL sweep: abandoned assemblies age out on the next ingest
	// that touches the map, not on a ticker.
	for k, a := range r.refreshes {
		if now.Sub(a.lastTouch) > network.TrustRefreshAssemblyTTL {
			delete(r.refreshes, k)
		}
	}
	a, ok := r.refreshes[key]
	if !ok {
		a = &refreshAssembly{
			count:     w.Count,
			seen:      make(map[int]struct{}, w.Count),
			keep:      make(map[string]map[string]struct{}),
			lastTouch: now,
		}
		r.refreshes[key] = a
	}
	a.lastTouch = now
	a.seen[w.Index] = struct{}{}
	for tag, targets := range keep {
		if a.keep[tag] == nil {
			a.keep[tag] = make(map[string]struct{})
		}
		for t := range targets {
			a.keep[tag][t] = struct{}{}
		}
	}
	gap := false
	if len(a.seen) < w.Index+1 {
		// The sequence has a hole: a later chunk arrived while an earlier
		// one did not. The retraction guard stays closed either way; the
		// caller re-asks immediately, once per assembly.
		gap = !a.reAsked
		a.reAsked = true
	}
	if len(a.seen) == a.count {
		keepSet := a.keep
		delete(r.refreshes, key)
		return true, keepSet, gap
	}
	return false, nil, gap
}

// noteRefresh records when a sender's trust table was last heard —
// ticket 06's stale-window scheduler reads it; every accepted event
// updates it.
func (r *Rating) noteRefresh(sender string, at time.Time) {
	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()
	r.lastRefresh[sender] = at
}

// ingestTrustAsk admits a trust-refresh ask aimed at this node: the ask
// is p-tagged at the author whose table is stale (trust-share-slices
// ticket 04), and only that author's node answers — an ask naming someone
// else is not mine to serve. Gates: signed authorship, the ask emission
// budget, quarantine (an ask costs the answerer a broadcast, so a frozen
// key must not be able to buy one), then the coalescer.
func (r *Rating) ingestTrustAsk(ctx module.Context, evt *nostr.Event) error {
	if evt.Kind != network.KindTrustAsk {
		return nil
	}
	st := r.snapshot()
	if evt.PubKey == st.self {
		return nil // answering ourselves is noise; our own vector is ours
	}
	var ask wireTrustAsk
	if err := json.Unmarshal([]byte(evt.Content), &ask); err != nil {
		ctx.Log.Warn("malformed trust ask", "sender", evt.PubKey)
		return nil
	}
	if ask.Author != st.self {
		return nil // someone else's table; the p-tag aimed elsewhere
	}
	if st.emission != nil {
		score, _, known := st.engine.GetOpinion("", evt.PubKey)
		if !st.emission.Allow(evt.PubKey, evt.Kind, network.ClassifyTrust(score, known), network.EmissionBudgetTrustAsk) {
			return nil
		}
	}
	if st.vouchingFrozen(ctx, evt.PubKey) {
		return nil // ADR 0041: a quarantined key cannot buy a broadcast from us
	}
	r.registerAsk(ask.Author, time.Unix(ask.Cursor, 0).UTC())
	r.scheduleAsk()
	return nil
}

// publishTrustRefresh answers coalesced asks with the complete vector
// (ticket 05): cursor-ordered — cells the asker lacks (stamp > cursor)
// land in the first chunks — chunked at BudgetTrustShareCellsPerEvent,
// last chunk tagged complete, one epoch for the whole sequence. Public by
// construction: the answer rides the ordinary publish plan, serving every
// listener, which is what makes N coalesced asks cost one broadcast. The
// cursor is a priority, not a filter: a complete answer must re-enumerate
// every held cell, because other receivers on the same relays may lack
// what this asker already has. Budget: refresh events count against
// EmissionBudgetTrustShare like hot slices; an exhausted budget degrades
// to one freshest partial slice rather than silence — a stale asker is
// better served by something than nothing, and a partial never retracts
// (the receiver's GC fires only on a verified-complete pass).
func (r *Rating) publishTrustRefresh(ctx context.Context, author string, cursor time.Time) {
	st := r.snapshot()
	if st.wotStore == nil || st.identity == nil || st.publish == nil || st.shareEmission == nil {
		return
	}
	// Only the table owner answers. The coalescer should never hold a
	// foreign author across a Restart (asks are gated on Author == self
	// before registerAsk), but a defensive check costs nothing and a
	// wrong-owner refresh would be a forgery of someone else's opinions.
	if author != st.self {
		return
	}
	stamped, err := st.wotStore.LoadSelfVectorStamped(ctx)
	if err != nil {
		return
	}
	now := Now()
	// The enumeration is the sender's live view: cells whose decayed mass
	// fell under the threshold are gone for the sender too, so they are
	// absent here — the receiver's complete-pass GC retracts them, which
	// is exactly how decayed-away evidence retires.
	cells := orderRefreshCells(stamped, cursor, now)

	cellCap := network.BudgetTrustShareCellsPerEvent
	count := (len(cells) + cellCap - 1) / cellCap
	if count == 0 {
		count = 1 // an empty vector still completes a pass: the GC may now retract everything
	}
	epoch, err := refreshEpoch()
	if err != nil {
		return
	}
	for i := 0; i < count; i++ {
		if !st.shareEmission.Allow(st.self, KindTrustShare, network.VerdictUnknown, network.EmissionBudgetTrustShare) {
			// Budget exhausted mid-sequence: the honest answer is a
			// partial of what is left, tagged partial — never a chunk
			// sequence that claims completeness it did not finish.
			remaining := cells[i*cellCap:]
			if len(remaining) > cellCap {
				remaining = remaining[:cellCap]
			}
			r.publishShareEvent(ctx, st, wireTrustShare{Mode: wireTrustSharePartial, Cells: remaining})
			return
		}
		lo, hi := i*cellCap, (i+1)*cellCap
		if hi > len(cells) {
			hi = len(cells)
		}
		w := wireTrustShare{
			Mode:     wireTrustShareRefresh,
			Epoch:    epoch,
			Index:    i,
			Count:    count,
			Complete: i == count-1,
			Cells:    cells[lo:hi],
		}
		if !r.publishShareEvent(ctx, st, w) {
			return
		}
	}
}

// publishShareEvent signs and publishes one wireTrustShare event;
// reports whether the publish path succeeded (a signature or transport
// failure stops a refresh sequence — the receiver's gap detection and
// stale-window re-ask are the recovery, not a retry loop here).
func (r *Rating) publishShareEvent(ctx context.Context, st state, w wireTrustShare) bool {
	payload, err := json.Marshal(w)
	if err != nil {
		return false
	}
	now := Now()
	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindTrustShare,
		Content:   string(payload),
		CreatedAt: nostr.Timestamp(now.Unix()),
	}
	if err := st.identity.Sign(&evt); err != nil {
		return false
	}
	return st.publish.Publish(ctx, evt) == nil
}

// orderRefreshCells is the refresh enumeration order (ticket 05): every
// above-threshold cell of the sender's vector, the cells the asker lacks
// (stamp > cursor; a zero cursor means "everything is fresh to me") first,
// both groups stamp-descending, cursor-stale cells after. Completeness is
// never traded for the ordering — the cursor is a priority, not a filter.
func orderRefreshCells(stamped []wot.StampedEvidence, cursor, now time.Time) []wireCell {
	fresher := make([]wireCell, 0, len(stamped))
	older := make([]wireCell, 0)
	for _, cell := range stamped {
		if wot.Decayed(cell.Ev, cell.MaterializedAt, now).Mass() < wot.DefaultConfig().Threshold {
			continue
		}
		wc := wireCell{
			Tag:    cell.Tag,
			Target: cell.Target,
			R:      cell.Ev.R,
			W:      cell.Ev.W,
			Stamp:  cell.MaterializedAt.Unix(),
		}
		if cursor.IsZero() || cell.MaterializedAt.After(cursor) {
			fresher = append(fresher, wc)
		} else {
			older = append(older, wc)
		}
	}
	sort.Slice(fresher, func(i, j int) bool { return fresher[i].Stamp > fresher[j].Stamp })
	sort.Slice(older, func(i, j int) bool { return older[i].Stamp > older[j].Stamp })
	return append(fresher, older...)
}

// refreshEpoch mints a refresh sequence identity: eight random bytes, hex
// — unique per build, so two refreshes an hour apart never share a frame
// namespace and a receiver's assembler cannot confuse them.
func refreshEpoch() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("rating: refresh epoch: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// buildTrustAsk signs one kind-21010 ask for a fresh refresh of author's
// trust table (ticket 06's scheduler publishes these): p-tagged at the
// author, content carrying the asker's cursor ("everything stamped <=
// cursor is held"; zero means "send everything").
func (r *Rating) buildTrustAsk(self string, author string, cursor time.Time, sign identity.Signer) (nostr.Event, error) {
	ask := wireTrustAsk{Author: author}
	if !cursor.IsZero() {
		ask.Cursor = cursor.Unix()
	}
	content, err := json.Marshal(ask)
	if err != nil {
		return nostr.Event{}, fmt.Errorf("rating: marshal trust ask: %w", err)
	}
	now := Now()
	evt := nostr.Event{
		PubKey:    self,
		Kind:      network.KindTrustAsk,
		Content:   string(content),
		CreatedAt: nostr.Timestamp(now.Unix()),
		Tags:      nostr.Tags{nostr.Tag{"p", author}},
	}
	if err := sign.Sign(&evt); err != nil {
		return nostr.Event{}, fmt.Errorf("rating: sign trust ask: %w", err)
	}
	return evt, nil
}

// ingestRating ingests a foreign rating row from the wire. Beyond the
// row itself, the rating may complete a mechanism-A (prediction, truth)
// pair — when the rater is a graph member AND self already judged the
// same post — so their fused trust is recomputed here exactly as the
// endorsement path would (ticket 06: an ingested stated judgement is
// full-mass alignment material the moment it lands). Ratings of posts
// self never judged skip the recompute: they carry no new alignment
// material, and an empty-ground-truth recompute would wrongly write an
// empty cell over rater trust self earned by other means (a manual
// override, the compass path — the trust-share broadcast test pins
// exactly that regression). Strangers are gated out (Q3: unconnected
// accounts earn nothing), and self's own echoing rating events skip
// the recompute (handleRate already wrote that slice; a "trust in
// self" prediction record is meaningless). Recompute errors are
// logged, not returned: the rating row already landed, and maintenance
// must not fail ingest of it.
func (r *Rating) ingestRating(ctx module.Context, evt *nostr.Event) error {
	postTag, authorTag := evt.Tags.Find("e"), evt.Tags.Find("p")
	if len(postTag) < 2 || len(authorTag) < 2 {
		return nil // malformed, nothing to record
	}
	r.recordSenderFirstSeen(ctx, evt)
	st := r.snapshot()
	if st.emission != nil {
		score, _, known := st.engine.GetOpinion("", evt.PubKey)
		if !st.emission.Allow(evt.PubKey, int(evt.Kind), network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal) {
			return nil // over budget: silently dropped, the welcome-allowance posture
		}
	}
	var w wireRating
	if err := json.Unmarshal([]byte(evt.Content), &w); err != nil {
		ctx.Log.Error("malformed rating event", "error", err)
		return nil
	}
	if err := ctx.Store.Ratings().Save(ctx, repository.Rating{
		PostID:       postTag[1],
		RaterPubkey:  evt.PubKey,
		AuthorPubkey: authorTag[1],
		Agreement:    w.Agreement,
		Quality:      w.Quality,
		CreatedAt:    int64(evt.CreatedAt),
	}); err != nil {
		return err
	}

	// ADR 0024's emission discipline: notify from ingest only (never
	// handleRate's own write op), and never the signer themselves — the
	// one person whose rating of their own post this is definitively not
	// news for.
	if authorTag[1] != evt.PubKey {
		if err := ctx.Notify.Notify(ctx, module.Notification{
			Type: "post.rated",
			For:  authorTag[1],
			Payload: struct {
				PostID string  `json:"postId"`
				Rater  string  `json:"rater"`
				Tag    string  `json:"tag"`
				Value  float64 `json:"quality"`
			}{
				PostID: postTag[1],
				Rater:  evt.PubKey,
				Tag:    ratingTag(evt),
				Value:  w.Quality,
			},
		}); err != nil {
			return fmt.Errorf("rating: notify post author: %w", err)
		}
	}

	if evt.PubKey == st.self || !st.isGraphMember(ctx, evt.PubKey) {
		return nil
	}
	if _, err := st.ratings.Get(ctx, postTag[1], st.self); err != nil {
		return nil // self never judged this post: no new alignment pair
	}
	if st.notes == nil {
		return nil
	}
	note, err := st.notes.Get(ctx, postTag[1])
	if err != nil {
		return nil // post unknown here: no tag scope to recompute under
	}
	// The community tag's rating leg (the owner's unification ask): a
	// remote rater's t-tags name the set THEY credited — which now
	// includes their own applied community tags. The recompute here
	// unions the post's author tags with those event tags so a
	// community tag a peer rated under still moves mechanism-A
	// alignment material for this viewer (the credited set is
	// per-viewer; the union is the honest superset of scopes the two
	// derivations can name).
	tagScope := creditedTags(note.Tags, nil)
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "t" && tag[1] != "" {
			tagScope = creditedTags(tagScope, []string{tag[1]})
		}
	}
	if err := r.recomputeEndorserTrust(ctx, st, evt.PubKey, tagScope); err != nil {
		ctx.Log.Error("rating: endorser recompute after ingest", "rater", evt.PubKey, "error", err)
	}
	return nil
}

// ratingTag picks the single tag a post.rated notification names: the
// event's first t-tag — the rating applies to all of the post's tags at
// once, but a notification previews one, and the first is the post's own
// primary one. Empty when the post carries none.
func ratingTag(evt *nostr.Event) string {
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "t" {
			return tag[1]
		}
	}
	return ""
}

// recordSenderFirstSeen records the sender's first-seen observation
// (moderation-standing ticket 01, ADR 0055 section 1). The row is keyed
// by pubkey and merged monotonically in SQL, so calling it on every
// arrival is safe; failure to record never blocks the ingest itself
// (the structural axis must not gate presence). Never called for the
// node's own emissions — own events are skipped on ingestion.
func (r *Rating) recordSenderFirstSeen(ctx module.Context, evt *nostr.Event) {
	if ctx.Store == nil {
		return
	}
	if err := ctx.Store.FirstSeen().RecordObservation(ctx, evt.PubKey, int64(evt.Kind), time.Now()); err != nil {
		ctx.Log.Error("rating: record first-seen", "sender", evt.PubKey, "error", err)
	}
}

func (r *Rating) ingestDispute(ctx module.Context, evt *nostr.Event) error {
	postTag, tagTag := evt.Tags.Find("e"), evt.Tags.Find("t")
	if len(postTag) < 2 || len(tagTag) < 2 {
		return nil // malformed, nothing to record
	}
	r.recordSenderFirstSeen(ctx, evt)
	st := r.snapshot()
	if st.emission != nil {
		score, _, known := st.engine.GetOpinion("", evt.PubKey)
		if !st.emission.Allow(evt.PubKey, int(evt.Kind), network.ClassifyTrust(score, known), network.EmissionBudgetSocialSignal) {
			return nil // over budget: silently dropped
		}
	}
	return ctx.Store.Disputes().Save(ctx, repository.TagDispute{
		PostID: postTag[1],
		// ADR 0010 basic normalization on ingest too: a remote disputer's
		// raw "Go" and a local "go" must land on one dispute key.
		Tag:            normalizeTag(tagTag[1]),
		DisputerPubkey: evt.PubKey,
		CreatedAt:      int64(evt.CreatedAt),
	})
}
