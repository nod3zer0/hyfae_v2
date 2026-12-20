package network

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"os"
	"time"
)

// Notice-subscription scope kinds (notification-forwarding ticket 03): the
// retention_active_interests kind values the want projection understands, and
// the subject vocabulary ForwarderClaim already routes by (author / tag /
// thread). They live here — the lowest layer of the three packages that name
// them — so the SQL filter in the repository and the retention module's
// subject mapping cannot drift from the wire shape.
const (
	NoticeScopePerson        = "person-notice"
	NoticeScopeTag           = "exact-tag-notice"
	NoticeScopeThread        = "thread"
	NoticeScopeCircle        = "circle-notice"
	NoticeScopeCircleReplies = "circle-replies-notice"
	NoticeScopeCircleOff     = "circle-off-notice"
	// WatchScopeThread is the durable content watch. The original thread
	// notice scope remains the optional forwarder/ack optimization.
	WatchScopeThread = "thread-content"
)

// SubscriptionWant is one notice-subscription scope's want-projection row: a
// subscribed notice interest and the handle the want it projects was last
// published under. Handle is empty when the scope was never published.
type SubscriptionWant struct {
	// Scope is the retention_active_interests scope key — also the want
	// ledger's own key.
	Scope string
	// Kind is one of the NoticeScope* kinds above.
	Kind string
	// Value is the subject: author pubkey, exact tag, or thread root event ID.
	Value string
	// Handle is the d-tag the scope's kind:30008 want was last published
	// under; retraction of the superseded edition reuses it verbatim.
	Handle string
	// UpdatedAt is when that handle was recorded (the ledger's
	// updated_at), the publish-time anchor the renegotiation window is
	// measured from (post-notice forwarding ticket 05): a want may only
	// be republished at a fresh handle once its current edition has aged
	// a full RenegotiationWindow. Zero means the age is unknown — a row
	// written before the field existed — and reads as "never rotate on an
	// unknown clock", the conservative reading of a budget floor.
	UpdatedAt int64
}

// SubscriptionWantLedger is the persisted seam Backfill's notice-subscription
// want projection reconciles against. It is deliberately a network-owned
// primitive interface (same layering as RequestHistoryStore): the SQL store
// implements it, the composition root wires it, and network never learns
// where the rows live.
//
// The ledger exists because a subscription want is persistent, not a
// one-shot request: it is published ONCE per subscription change (every
// re-publication burns EmissionBudgetDiscovery at every responder), survives
// restarts by living beside the subscriptions it projects, and its supersede
// handle outlives the process so unsubscribe-after-restart can still publish
// the Retracted edition at the right d-tag. Open wants are never auto-
// retracted (the existing open-want discipline), so a recorded handle means
// "this want is standing" — not "this want is satisfied".
type SubscriptionWantLedger interface {
	// DesiredSubscriptionWants lists every subscribed notice scope with the
	// handle its want was last published under ("" when never published).
	DesiredSubscriptionWants(ctx context.Context) ([]SubscriptionWant, error)
	// OrphanedSubscriptionWants lists ledger rows whose scope is no longer a
	// subscribed notice interest — wants published before an unsubscribe
	// that landed while the node was down. Each still needs its Retracted
	// edition published before its row is cleared.
	OrphanedSubscriptionWants(ctx context.Context) ([]SubscriptionWant, error)
	// RecordSubscriptionWant makes a scope's want outstanding by persisting
	// the handle it was published under.
	RecordSubscriptionWant(ctx context.Context, scope, handle string, at int64) error
	// ClearSubscriptionWant drops a scope's ledger row after its Retracted
	// edition went out.
	ClearSubscriptionWant(ctx context.Context, scope string) error
}

// SetSubscriptionWants wires the persisted subscription-want ledger. Nil (the
// default) skips the subscription-want leg entirely — same shape as
// SetSavedArticles and SetRequestHistory, so tests and network-less builds
// keep working untouched.
func (b *Backfill) SetSubscriptionWants(ledger SubscriptionWantLedger) {
	b.mu.Lock()
	b.subWants = ledger
	b.mu.Unlock()
}

// subscriptionWants reads the ledger seam for the diagnostics snapshot.
// Nil (never wired) keeps the readout's rows empty — the documented
// no-op posture of every optional seam.
func (b *Backfill) subscriptionWants() SubscriptionWantLedger {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.subWants
}

// RefreshSubscriptionWants reconciles the notice-subscription ledger against
// the subscriptions it projects. It is both the sweep's cadence leg — called
// once per tick, where the ledger check is what keeps standing wants from
// being re-emitted every sweep — and the change-driven entry point the
// composition root hooks to subscription writes, so a subscribe/unsubscribe
// publishes its want (or retracts the superseded edition) once, immediately,
// instead of waiting for the next tick.
//
// Per scope:
//   - desired, never recorded → publish the want at a fresh handle and record
//     it (the only re-publication case: a want missing from the ledger).
//   - desired, already recorded → outstanding; nothing is emitted or
//     retracted. This is what makes wants persist across sweeps and restarts
//     without re-emission.
//   - recorded, no longer desired → publish the Retracted edition at the
//     recorded handle (supersede: relays otherwise answer Haves against the
//     stale want forever), then clear the row.
//   - recorded, desired, but its subject holds fewer than
//     NoticeDesignatedForwarders fresh acks AND the recorded edition has
//     aged a full RenegotiationWindow → renegotiate (post-notice
//     forwarding ticket 05): retract the superseded handle, republish at a
//     fresh one, and record it. The ledger's updated_at is what makes this
//     once per subject per window rather than once per sweep tick — the
//     renegotiation leg reads the same rows the publish leg does, so no
//     second clock exists to disagree with.
//
// Best-effort like every sweep leg: a seam error is logged and the next call
// retries it. Retraction publishing is idempotent by construction (the same
// handle supersedes again), so a clear that lands before the retraction was
// heard merely repeats it on the next pass.
func (b *Backfill) RefreshSubscriptionWants() {
	if b == nil {
		return
	}
	b.mu.Lock()
	ledger := b.subWants
	queue := b.queue
	b.mu.Unlock()
	if ledger == nil || queue == nil {
		return
	}
	// One reconciliation at a time: the change hook fires on op goroutines
	// while the sweep runs on Backfill's own, and two concurrent reconciles
	// could both see a scope unpublished and mint two handles for it,
	// orphaning one edition at relays. The lock spans the seam I/O on
	// purpose — it is the reconcile's own mutex, never b.mu.
	b.subWantsMu.Lock()
	defer b.subWantsMu.Unlock()

	ctx := context.Background()
	desired, err := ledger.DesiredSubscriptionWants(ctx)
	if err != nil {
		log.Printf("network: subscription wants: %v", err)
		return
	}
	orphans, err := ledger.OrphanedSubscriptionWants(ctx)
	if err != nil {
		log.Printf("network: subscription wants: %v", err)
		return
	}

	for _, w := range orphans {
		if w.Handle != "" {
			retraction := WantList{Handle: w.Handle, Retracted: true}
			if signed, ok := b.signEmit(retraction.ToNote(b.self)); ok {
				b.coord.RecordEmitted("discovery-retraction")
				b.queue.Enqueue(signed)
			}
			// The response lease's release half (ticket 08): the want is
			// gone regardless of whether this edition signed, so its
			// journal rows and listener interest go with it either way.
			if b.onWantRetracted != nil {
				b.onWantRetracted(w.Handle)
			}
		}
		if err := ledger.ClearSubscriptionWant(ctx, w.Scope); err != nil {
			log.Printf("network: subscription wants: clear %s: %v", w.Scope, err)
		}
	}

	for _, w := range desired {
		if w.Handle != "" {
			continue // outstanding: re-publishing would burn EmissionBudgetDiscovery at every responder for nothing
		}
		want, ok := subscriptionWantList(w)
		if !ok {
			log.Printf("network: subscription wants: unknown scope kind %q for %s", w.Kind, w.Scope)
			continue
		}
		if w.Handle == "" {
			want.Handle = scopedWantHandle(w.Scope)
		}
		if !b.publishAcceptedWant(want) {
			continue // queued/unaccepted: retain the deterministic handle for the next retry
		}
		if err := ledger.RecordSubscriptionWant(ctx, w.Scope, want.Handle, b.now().Unix()); err != nil {
			log.Printf("network: subscription wants: record accepted %s: %v", w.Scope, err)
		}
	}

	b.renegotiateNoticeWants(ctx, ledger, desired)
}

// renegotiateNoticeWants is the negotiation loop's subscriber half
// (post-notice forwarding ticket 05), riding the same reconcile the
// publish leg uses: a recorded want whose subject has not drawn
// NoticeDesignatedForwarders fresh acks, and whose current edition has
// aged a full RenegotiationWindow, is republished at a fresh handle so
// forwarders that missed (or outlived) the earlier edition can still
// discover it. The superseded handle is retracted first — a stale want
// left standing would answer Haves forever, the same supersede rule the
// unsubscribe path follows — then the fresh edition is recorded and
// published under the reconcile's own mutex, the publish leg's
// record-before-emit discipline.
//
// Fresh acks borrow the family's presence rule: an ack is the claimant's
// promise, and it stays credible while the claimant's presence keeps
// flowing (freshness = max(ack time, presence time) inside
// PresenceFreshnessWindow). A claimant that goes quiet ages out of the
// designated set with its claims, and the want re-advertises — at most
// once per RenegotiationWindow per subject, because the rotation itself
// rewrites the ledger row whose age the next pass reads. Steady state
// (two claimants alive and acked) never rotates: the window only ever
// opens for subjects whose coverage actually fell short.
//
// An ackless subject still rotates: renegotiation is how the want reaches
// forwarders that came online after the last edition, not a reward for
// acks received. Called with subWantsMu held; takes b.mu only for the
// ack read, the same subWantsMu→b.mu order emitWantLiteral already
// uses.
// scopedWantHandle is stable across process restarts and retry passes. The
// original handle was random, so an unaccepted first publication vanished at
// restart and a fresh handle could duplicate the same standing scope.
func scopedWantHandle(scope string) string {
	digest := sha256.Sum256([]byte(scope))
	return "watch:" + hex.EncodeToString(digest[:16])
}

// publishAcceptedWant returns true only when the queue's immediate publish
// attempt was accepted. A queued note retains its own deterministic handle;
// the caller must not write that handle into durable state yet.
func (b *Backfill) publishAcceptedWant(want WantList) bool {
	if b == nil || b.queue == nil {
		return false
	}
	b.mu.Lock()
	origins := b.wantOrigins
	b.mu.Unlock()
	if signed, ok := b.signEmit(b.stampWantNote(want.ToNote(b.self), want.RefEvents, origins)); ok {
		b.coord.RecordEmitted("discovery")
		// The response lease's listener half (ticket 08): the broker
		// learns the handle at emission, before any Have can meet it.
		b.mu.Lock()
		publish := b.onWantPublished
		b.mu.Unlock()
		if publish != nil {
			publish(want.Handle)
		}
		return b.queue.EnqueueWithReceipt(signed).Accepted
	}
	return false
}

func (b *Backfill) renegotiateNoticeWants(ctx context.Context, ledger SubscriptionWantLedger, desired []SubscriptionWant) {
	now := b.now()
	for _, w := range desired {
		if w.Handle == "" {
			continue // the publish leg owns never-published scopes
		}
		if w.UpdatedAt == 0 || now.Sub(time.Unix(w.UpdatedAt, 0)) < RenegotiationWindow {
			continue // inside the window (or on an unknown clock): the floor is the whole point
		}
		subject, ok := noticeSubjectOfWant(w)
		if !ok {
			continue
		}
		// The durable content watch rotates on SILENCE, not on window
		// age alone: a watch has no forwarder/ack coverage, so the
		// edition's proof of life is a Have answering it
		// (wantAnswered, the same ledger prunePending reads). A watch
		// whose want ever heard an answer is alive — the relays hold
		// it, the peers answer it — and rotating it every window would
		// churn a live subscription into ~one-window-long editions
		// (the relay-amnesia scenario's post-fix trace: retract +
		// republish every 20s, zero Haves ever landing). A watch that
		// NEVER heard a Have — day zero, or the wipe erasing the
		// edition and every copy of it — is the case the rotation
		// exists for.
		if w.Kind == WatchScopeThread {
			b.mu.Lock()
			_, answered := b.wantAnswered[w.Handle]
			b.mu.Unlock()
			if answered {
				continue
			}
		}
		if fresh := b.freshNoticeClaimants(subject, now); len(fresh) >= NoticeDesignatedForwarders {
			continue // covered: the designated set is full, nothing to renegotiate
		}
		// Retract the superseded edition first, at the handle it was
		// published under — relays would otherwise answer against the
		// stale want forever.
		retraction := WantList{Handle: w.Handle, Retracted: true}
		if signed, ok := b.signEmit(retraction.ToNote(b.self)); ok {
			b.coord.RecordEmitted("discovery-retraction")
			b.queue.Enqueue(signed)
		}
		// The release half runs regardless of the edition's signature:
		// the superseded handle's listener interest is dead either way.
		if b.onWantRetracted != nil {
			b.onWantRetracted(w.Handle)
		}
		want, ok := subscriptionWantList(w)
		if !ok {
			continue // unknown scope kind: nothing publishable to rotate into
		}
		want.Handle = scopedWantHandle(w.Scope + "@" + now.Format(time.RFC3339))
		if !b.publishAcceptedWant(want) {
			continue
		}
		if err := ledger.RecordSubscriptionWant(ctx, w.Scope, want.Handle, now.Unix()); err != nil {
			log.Printf("network: subscription wants: renegotiate accepted %s: %v", w.Scope, err)
		}
	}
}

// noticeSubjectOfWant maps a want-projection row onto the claim-subject
// vocabulary the ack ledger keys by — the same three shapes
// subscriptionWantList projects, read back the other way.
func noticeSubjectOfWant(w SubscriptionWant) (NoticeSubject, bool) {
	switch w.Kind {
	case NoticeScopePerson:
		return NoticeSubject{Type: ClaimSubjectAuthor, ID: w.Value}, true
	case NoticeScopeTag:
		return NoticeSubject{Type: ClaimSubjectTag, ID: w.Value}, true
	case NoticeScopeThread:
		return NoticeSubject{Type: ClaimSubjectThread, ID: w.Value}, true
	// The durable content watch has no forwarder/ack coverage — its
	// renegotiation keys on the window age alone (the relay-amnesia
	// scenario's finding: a wipe erases the want editions and every
	// ack with them, and a want whose handle the relays can no longer
	// answer must republish or the watch stays deaf forever). The
	// scope is reported so the renegotiation loop rotates it on age.
	case WatchScopeThread:
		return NoticeSubject{Type: ClaimSubjectThread, ID: w.Value}, true
	default:
		return NoticeSubject{}, false
	}
}

// subscriptionWantList projects one notice-subscription scope onto the
// existing WantList filter shapes — the three shapes WantList.Match already
// expresses, no new matching machinery: the author's notices by author, the
// tag's by topic tag, the thread's replies by the root they reference. Every
// projected want carries the post-notice kind and nothing else; content is
// never wanted here, only the notices pointing at it.
func subscriptionWantList(w SubscriptionWant) (WantList, bool) {
	switch w.Kind {
	case NoticeScopePerson:
		return WantList{Kinds: []int{KindPostNotice}, Authors: []string{w.Value}}, true
	case NoticeScopeTag:
		return WantList{Kinds: []int{KindPostNotice}, Tags: []string{w.Value}}, true
	case NoticeScopeThread:
		return WantList{Kinds: []int{KindPostNotice}, RefEvents: []string{w.Value}}, true
	case WatchScopeThread:
		return WantList{Kinds: []int{KindTextNote, KindComment}, RefEvents: []string{w.Value}}, true
	default:
		return WantList{}, false
	}
}

// noticeAckBound caps the ack ledger's total (subject, claimant) entries —
// noticeMatcherBound's scale on the subscriber side for the same reason:
// beyond it the evidence is not memory this node agreed to spend, and the
// oldest entry is the one whose relationship has had the longest to prove
// itself again.
const noticeAckBound = 4096

// SetNoticePresenceReader wires the presence-freshness read the ack
// freshness borrows (the view's ForwarderPresenceAt, adapted at the
// composition root). Nil keeps every ack standing on its own receipt time
// for one PresenceFreshnessWindow — the correct degradation, since the
// evidence then expires instead of riding a liveness signal nobody wired.
func (b *Backfill) SetNoticePresenceReader(read func(pubkey string) (time.Time, bool)) {
	b.mu.Lock()
	b.noticePresence = read
	b.mu.Unlock()
}

// SetNoticeAckTrust wires the ack sender's trust classification for the
// ingest gate. Nil reads every sender as VerdictUnknown — metered at
// EmissionBudgetCoordinationSignal, never rejected for being a stranger.
func (b *Backfill) SetNoticeAckTrust(classify func(pubkey string) Verdict) {
	b.mu.Lock()
	b.noticeAckTrust = classify
	b.mu.Unlock()
}

// SetNoticeAckSink wires the seam that mirrors every recorded ack into
// the view's ack-backed claim evidence (ticket 12): the composition root
// passes NetworkView.RecordNoticeAck. Nil keeps the ack evidence local
// to the Backfill's designated set — the documented test posture.
func (b *Backfill) SetNoticeAckSink(sink func(subject NoticeSubject, claimant string, at time.Time)) {
	b.mu.Lock()
	b.noticeAckSink = sink
	b.mu.Unlock()
}

// RecordSubscriptionAck folds one forwarder's SubscriptionAck into the
// coverage evidence: only an ack addressed to this node counts (the
// Subscriber's seam routes every ack here — addressing is the handler's
// business), and the sender's coordination-signal emission tier gates the
// ingest, so a flood of acks costs its sender the tier instead of growing
// this node's designated set. The receipt time is the freshness anchor;
// a replayed old edition therefore reads fresh for one window, bounded by
// the same tier that bounds every other replay.
//
// Implements Subscriber's SubscriptionAckHandler seam.
func (b *Backfill) RecordSubscriptionAck(note Note, ack SubscriptionAck) {
	if b == nil {
		return
	}
	if ack.Subscriber != b.self.Node.Pubkey {
		return // addressed to someone else: not our coverage evidence
	}
	if !b.ackDedup.firstTime(note.ID) {
		return // one edition can arrive through the broker and coordination REQ
	}
	verdict := VerdictUnknown
	if b.noticeAckTrust != nil {
		b.mu.Lock()
		classify := b.noticeAckTrust
		b.mu.Unlock()
		if classify != nil {
			verdict = classify(ack.From)
		}
	}
	if !b.ackEmission.Allow(ack.From, KindSubscriptionAck, verdict, EmissionBudgetCoordinationSignal) {
		if os.Getenv("HYFSIM_ACK_TRACE") != "" {
			log.Printf("ack-trace: record id=%.8s DENIED budget from=%.8s verdict=%v", note.ID[:8], ack.From[:8], verdict)
		}
		b.coord.RecordDeclined("ack-intake-budget")
		return
	}
	key := ClaimDTag(ack.SubjectType, ack.SubjectID)
	// The freshness anchor is the ack event's CREATION time, not the
	// receipt time. A replay of the same ack edition (the coordination
	// REQ's re-stand after a claimant's death) would refresh the receipt
	// time and keep the dead claimant's record alive indefinitely. The
	// creation time is the claimant's liveness signal: it proves the
	// claimant was alive when it published the ack, regardless of when
	// the subscriber's REQ replayed it. Cryptographically attested by
	// the signature, so it IS the subscriber's evidence — evidence that
	// the claimant published the ack at that time.
	at := note.Timestamp
	if at.IsZero() {
		at = b.now()
	}
	b.mu.Lock()
	byClaimant := b.noticeAcks[key]
	if byClaimant == nil {
		byClaimant = make(map[string]time.Time)
		b.noticeAcks[key] = byClaimant
	}
	previous, seen := byClaimant[ack.From]
	if seen && at.Before(previous) {
		b.mu.Unlock()
		return // a late replaceable edition must not make a fresh claimant stale
	}
	if !seen && b.noticeAckEntriesLocked() >= noticeAckBound {
		b.evictOldestNoticeAckLocked()
	}
	byClaimant[ack.From] = at
	sink := b.noticeAckSink
	b.mu.Unlock()
	// The view's ack-backed evidence mirrors the ledger (ticket 12): the
	// subscriber's covered-set gate counts this forwarder from the ack,
	// outside b.mu — the sink's own lock ordering never takes b.mu.
	if sink != nil {
		sink(NoticeSubject{Type: ack.SubjectType, ID: ack.SubjectID}, ack.From, at)
		if os.Getenv("HYFSIM_ACK_TRACE") != "" {
			log.Printf("ack-trace: recorded from=%.8s subject=%.8s at=%v sinked=true", ack.From[:8], ack.SubjectID[:8], at)
		}
	} else if os.Getenv("HYFSIM_ACK_TRACE") != "" {
		log.Printf("ack-trace: recorded from=%.8s subject=%.8s at=%v sink=NIL", ack.From[:8], ack.SubjectID[:8], at)
	}
}

// freshNoticeClaimants lists the claimants whose ack for the subject is
// fresh under the family's borrowed-freshness rule: an ack stays
// credible while the claimant's presence keeps flowing, so its freshness
// anchor is max(ack receipt, last presence edition), checked against
// PresenceFreshnessWindow — the same window the covered-set gate prunes
// presence with, so a claimant ages out of the designated set exactly
// when its claims age out of the covered set. Called with subWantsMu
// held (renegotiateNoticeWants is the only caller); takes b.mu.
func (b *Backfill) freshNoticeClaimants(subject NoticeSubject, now time.Time) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	byClaimant := b.noticeAcks[subject.Key()]
	fresh := make([]string, 0, len(byClaimant))
	for claimant, at := range byClaimant {
		last := at
		if b.noticePresence != nil {
			if pAt, ok := b.noticePresence(claimant); ok && pAt.After(last) {
				last = pAt
			}
		}
		if now.Sub(last) < PresenceFreshnessWindow {
			fresh = append(fresh, claimant)
		}
	}
	return fresh
}

// noticeAckEntriesLocked counts the ack ledger's total entries. Callers
// hold the write lock.
func (b *Backfill) noticeAckEntriesLocked() int {
	total := 0
	for _, byClaimant := range b.noticeAcks {
		total += len(byClaimant)
	}
	return total
}

// evictOldestNoticeAckLocked drops the single oldest ack entry when the
// ledger is full — a linear scan over a bounded map, run only on the
// insert that would overflow it. Callers hold the write lock.
func (b *Backfill) evictOldestNoticeAckLocked() {
	var oldestKey string
	var oldestClaimant string
	var oldestAt time.Time
	found := false
	for key, byClaimant := range b.noticeAcks {
		for claimant, at := range byClaimant {
			if !found || at.Before(oldestAt) {
				oldestKey, oldestClaimant, oldestAt, found = key, claimant, at, true
			}
		}
	}
	if found {
		delete(b.noticeAcks[oldestKey], oldestClaimant)
		if len(b.noticeAcks[oldestKey]) == 0 {
			delete(b.noticeAcks, oldestKey)
		}
	}
}
