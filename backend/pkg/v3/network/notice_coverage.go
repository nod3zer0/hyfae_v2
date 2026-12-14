package network

import (
	"log"
	"os"
	"sort"
	"time"
)

// Post-notice forwarding covered-set (forwarding ticket): the view-side
// state and gate behind "this subject is covered by forwarders, its relay
// can drop out of my plan".
//
// The gate is a pure function of already-ingested state, evaluated at plan
// build time. Coverage(subject) = ≥2 claims with a fresh presence edition
// from claimants whose notice-trust clears ServingTrustLine, plus the
// presence cross-check (a claimant can only forward what it is connected
// to see). Freshness borrows from presence — claims are static while the
// relationship holds — so everything here ages out without a reaper.

// NoticeSubject is one claimable subject: a person to follow, a tag to
// watch, or a thread root to hear replies about.
type NoticeSubject struct {
	Type string // ClaimSubjectAuthor / ClaimSubjectTag / ClaimSubjectThread
	ID   string // author pubkey / tag / thread root event ID
}

// Key is the claim's replaceable coordinate (ClaimDTag form).
func (s NoticeSubject) Key() string { return ClaimDTag(s.Type, s.ID) }

// SetNoticeTrustReader installs the notice-truthfulness read (the
// fn:notifications axis, adapted by the composition root). Nil disables
// adoption entirely: no reader means no verdicts, and an unverifiable
// claim must never count toward coverage. Composition time, like the
// other installers.
func (v *NetworkView) SetNoticeTrustReader(read func(pubkey string) float64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.noticeTrustReader = read
}

// RecordPresence folds a presence edition into the view. Emission-gated
// but not trust-gated: presence is a self-assertion whose only power is to
// keep the recorder's own claims fresh, and coverage adoption is gated
// separately at read time. Returns false when the sender's presence
// emission budget is exhausted.
func (v *NetworkView) RecordPresence(p Presence) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if p.From == "" {
		return false // nothing to key the emission budget on, nothing to adopt
	}
	if v.emission != nil && !v.emission.Allow(p.From, KindPresence, VerdictUnknown, EmissionBudgetPresence) {
		return false
	}
	now := v.clock()
	v.pruneForwardingLocked(now)
	v.forwarderPresence[p.From] = forwarderPresence{relays: p.Relays, at: now}
	return true
}

// RecordForwarderClaim folds a claim (or its retraction) into the view.
// Emission-gated, not trust-gated: a hostile claim costs its sender's
// budget and is adopted only if the read-time gate clears, so recording
// lies costs the liar nothing but gains them nothing either. A retracted
// edition supersedes the claimant's live claim at the same subject.
// Returns false when the sender's social-signal emission budget is
// exhausted.
func (v *NetworkView) RecordForwarderClaim(c ForwarderClaim) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if c.From == "" {
		return false // nothing to key the emission budget on, nothing to adopt
	}
	if v.emission != nil && !v.emission.Allow(c.From, KindForwarderClaim, VerdictUnknown, EmissionBudgetSocialSignal) {
		return false
	}
	now := v.clock()
	v.pruneForwardingLocked(now)
	key := ClaimDTag(c.SubjectType, c.SubjectID)
	byClaimant := v.forwarderClaims[key]
	if byClaimant == nil {
		if c.Retracted {
			return true // nothing to retract; the retraction still spent budget
		}
		byClaimant = make(map[string]time.Time)
		v.forwarderClaims[key] = byClaimant
	}
	if c.Retracted {
		delete(byClaimant, c.From)
		if len(byClaimant) == 0 {
			delete(v.forwarderClaims, key)
		}
		// The retraction is a definitive departure — the hysteresis hold
		// must not keep a claimant that explicitly left (the hold bridges
		// TIMING gaps, not departures). Drop it from the hold set and
		// clear the grace when fewer than two remain.
		if holdSet, ok := v.coveredHold[key]; ok {
			next := make([]string, 0, len(holdSet))
			for _, h := range holdSet {
				if h != c.From {
					next = append(next, h)
				}
			}
			if len(next) < 2 {
				delete(v.coveredHold, key)
				delete(v.coveredGrace, key)
			} else {
				v.coveredHold[key] = next
			}
		}
		return true
	}
	byClaimant[c.From] = now
	return true
}

// RecordNoticeAck folds one forwarder's subscription ack into the view's
// ack-backed claim evidence (ticket 12): the subscriber demanded this
// forwarder for this subject and the forwarder answered, so the
// covered-set gate counts it from the ack alone — the ack commitment
// replaces the presence cross-check, and the audit path (a fake notice
// still costs W×5 and drops the record through the trust gate) holds the
// claimant accountable instead. The Backfill's own ingest gate (the
// coordination tier metering, the addressing check) runs upstream of
// this seam, so no second budget applies here. A zero `at` reads as the
// view's now.
//
// This is the bootstrap leg the static-overlay study surfaced: an ack
// travels addressed, so it reaches the subscriber even when the
// claimant's hub lost the coverage-budget competition and the subscriber
// never stood a REQ there — the covered set no longer waits on
// claims-and-presence ingestion that can starve.
func (v *NetworkView) RecordNoticeAck(subject NoticeSubject, claimant string, at time.Time) {
	if claimant == "" || subject.ID == "" || !ValidClaimSubject(subject.Type) {
		return // nothing claimable to record the evidence against
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pruneForwardingLocked(v.clock())
	if at.IsZero() {
		at = v.clock()
	}
	key := subject.Key()
	byClaimant := v.forwarderAcks[key]
	if byClaimant == nil {
		byClaimant = make(map[string]time.Time)
		v.forwarderAcks[key] = byClaimant
	}
	previous, exists := byClaimant[claimant]
	if exists && !at.After(previous) {
		return // duplicate or late replaceable edition: evidence is unchanged
	}
	wasQualified := exists && v.ackQualifiesLocked(claimant, key, v.clock())
	byClaimant[claimant] = at
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		log.Printf("ack-trace: recorded ack claimant=%.8s subject=%.8s acks=%d claims=%d",
			claimant[:8], subject.ID[:8], len(v.forwarderAcks[key]), len(v.forwarderClaims[key]))
	}
	// Replan for a new claimant or a stale claimant revived by a re-ack.
	// A routine refresh of an already-qualified claimant changes neither the
	// REQ's Authors nor its endpoints, so tearing down every pump leg then
	// only creates delivery gaps and replay churn.
	if v.onNoticeAcksChanged != nil && (!exists || (!wasQualified && v.ackQualifiesLocked(claimant, key, v.clock()))) {
		go v.onNoticeAcksChanged()
	}
}

// SetOnNoticeAcksChanged installs the callback fired whenever a
// subscription ack is recorded — the covered set's input changed, and the
// notice REQ leg's Authors need a replan to pick the new set up. nil
// keeps the record silent (the tests' default).
func (v *NetworkView) SetOnNoticeAcksChanged(fn func()) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.onNoticeAcksChanged = fn
}

// RecordNoticeDelivery counts one notice a forwarder actually surfaced
// in this viewer (ticket 12): the viewer-local In-counter the claimant
// ordering reads. Deliberately a plain counter — no budget, no trust
// write: deliveries are the honest evidence of serving, and the ledger's
// verdict power stays reserved for the audit path. Bounded by the claim
// set: pruneForwardingLocked drops counters for pubkeys that no longer
// hold claim, ack or presence.
func (v *NetworkView) RecordNoticeDelivery(forwarder string) {
	if forwarder == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.noticeDeliveries[forwarder]++
}

// NoticeDeliveryCount reads the viewer-local delivery counter for one
// pubkey — the ordering's In-counter, and the readout the run metrics
// export (the leech's zero share is the honest readout).
func (v *NetworkView) NoticeDeliveryCount(pubkey string) int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.noticeDeliveries[pubkey]
}

// NoticeCoverage returns every currently covered subject mapped to the
// outbox relays of its qualifying claimants — the notice REQ leg's dial
// targets (ticket 06) and the exclusion set's evidence in one read.
//
// A subject is covered when at least two claimants qualify across the two
// claim sources (ticket 12's merge). A wire-claim claimant holds: a claim
// edition (static, from RecordForwarderClaim), a presence edition fresh
// at now (PresenceFreshnessWindow), notice trust at or above
// ServingTrustLine (fail-closed when no reader is installed), and — for
// author and tag subjects — a presence cross-check naming at least one
// relay inside the subject's known outbox set. Thread claims skip the
// cross-check on purpose: a thread participant ingests replies through
// whatever relays already serve the thread's authors, so there is no single
// relay set the claimant must appear in. An ack-backed claimant (from
// RecordNoticeAck) holds a fresh ack and the same trust line, without the
// presence cross-check — the subscriber demand-picked it.
func (v *NetworkView) NoticeCoverage(now time.Time) map[NoticeSubject][]Relay {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pruneForwardingLocked(now)

	coverage := make(map[NoticeSubject][]Relay)
	for subject, claimants := range v.noticeClaimantsLocked(now) {
		var relays []Relay
		for _, claimant := range claimants {
			relays = append(relays, v.claimantOutboxLocked(claimant)...)
		}
		if len(relays) < 2 {
			continue // K=2: one forwarder is no coverage, two is redundancy
		}
		sortRelaysByID(relays)
		coverage[subject] = relays
	}
	return coverage
}

// NoticeClaimants returns every currently-qualifying claimant per subject —
// the notice REQ leg's Authors list (ticket 07): the REQ wants the
// claimants' notices, and the ordinary author-outbox leg resolves where
// they publish. Same gate as NoticeCoverage (shared loop) across both
// claim sources, ordered by the viewer-local delivery count descending
// with pubkey determinism (ticket 12) — the seeds serve first, the
// leeches last. Callers that need the relay projection use NoticeCoverage.
func (v *NetworkView) NoticeClaimants(now time.Time) map[NoticeSubject][]string {
	v.mu.Lock()
	gateStart := time.Now()
	defer func() {
		// The gate's v.mu hold time is the ingest loop's contention
		// budget: the funnel counters showed the pump chain draining at
		// 0.3-0.7 notes/sec, consistent with some v.mu holder taking
		// seconds per acquisition. This line names the gate's share.
		if d := time.Since(gateStart); d > 200*time.Millisecond && os.Getenv("HYFSIM_ACK_TRACE") != "" {
			log.Printf("ack-trace: slow gate hold took=%v", d)
		}
		v.mu.Unlock()
	}()
	v.pruneForwardingLocked(now)
	return v.noticeClaimantsLocked(now)
}

// NoticeAckCount reports how many claimants hold a recorded ack for the
// subject in this view's ack-backed evidence map. Diagnostic seam: a
// zero with acks stored on the hub convicts the hub→subscriber replay
// or the record path; a nonzero with the claimant absent from
// NoticeClaimants convicts the gate's freshness or trust read.
func (v *NetworkView) NoticeAckCount(subject NoticeSubject) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.forwarderAcks[subject.Key()])
}

// NoticeAckAges reports each claimant's recorded-ack age for the subject
// (now minus the ack's creation timestamp). Diagnostic seam: an old age
// against AckFreshnessWindow convicts freshness; a missing claimant with
// acks stored on the hub convicts the record path.
func (v *NetworkView) NoticeAckAges(subject NoticeSubject, now time.Time) map[string]time.Duration {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make(map[string]time.Duration, len(v.forwarderAcks[subject.Key()]))
	for claimant, at := range v.forwarderAcks[subject.Key()] {
		out[claimant] = now.Sub(at)
	}
	return out
}

// noticeClaimantsLocked is the gate's shared loop. Callers hold the write
// lock; claimantOutboxLocked (NoticeCoverage's relay projection) also
// requires it.
func (v *NetworkView) noticeClaimantsLocked(now time.Time) map[NoticeSubject][]string {
	out := make(map[NoticeSubject][]string)
	// The two claim sources share the subject vocabulary, so the union
	// iterates every subject either source names. A claimant counts once
	// even when both sources carry it.
	subjects := make(map[string]NoticeSubject, len(v.forwarderClaims))
	for key := range v.forwarderClaims {
		if s, ok := parseNoticeSubjectKey(key); ok {
			subjects[key] = s
		}
	}
	for key := range v.forwarderAcks {
		if _, claimed := subjects[key]; !claimed {
			if s, ok := parseNoticeSubjectKey(key); ok {
				subjects[key] = s
			}
		}
	}
	for key, subject := range subjects {
		counted := make(map[string]struct{})
		var claimants []string
		for claimant := range v.forwarderClaims[key] {
			if v.wireClaimQualifiesLocked(claimant, subject, now) {
				claimants = append(claimants, claimant)
				counted[claimant] = struct{}{}
			}
		}
		for claimant := range v.forwarderAcks[key] {
			if _, dup := counted[claimant]; dup {
				continue
			}
			if v.ackQualifiesLocked(claimant, key, now) {
				claimants = append(claimants, claimant)
			}
		}
		if len(claimants) < 2 {
			// The hysteresis (the static-overlay study's death-spiral
			// fix): a subject that held two qualifying claimants keeps
			// its last-good set through the renegotiation window — the
			// replan storms' timing gaps starve the claim/presence
			// ingestion for seconds at a time, and without the hold the
			// plan flaps (the trim drops the claimant hubs, the
			// ingestion starves further, the qualifying count falls,
			// the hub returns). Past the window the set opens honestly
			// and the renegotiation decides.
			if graceAt, held := v.coveredGrace[key]; held && now.Sub(graceAt) < RenegotiationWindow {
				if holdSet, ok := v.coveredHold[key]; ok && len(holdSet) >= 2 {
					out[subject] = holdSet
				}
			}
			continue // K=2: one forwarder is no coverage, two is redundancy
		}
		v.coveredGrace[key] = now
		v.coveredHold[key] = claimants
		v.sortNoticeClaimantsLocked(claimants)
		out[subject] = claimants
	}
	return out
}

// sortNoticeClaimantsLocked orders one subject's qualifying claimants by
// the viewer-local delivery count, descending, then pubkey for
// determinism (ticket 12): the seeds — the forwarders this viewer has
// actually been served by — come first, the leeches last. The notice
// leg's Authors list and the renegotiation's designated set inherit the
// order. This is ordering, never a verdict: a claimant that delivers
// nothing still counts toward coverage (the subscriber demanded it), and
// the public condemnation stays reserved for the audit path's proven
// lies.
func (v *NetworkView) sortNoticeClaimantsLocked(claimants []string) {
	sort.Slice(claimants, func(i, j int) bool {
		di, dj := v.noticeDeliveries[claimants[i]], v.noticeDeliveries[claimants[j]]
		if di != dj {
			return di > dj
		}
		return claimants[i] < claimants[j]
	})
}

// NoticeCoveredAuthors returns the covered person subjects as a lookup for
// plan filters that exclude covered authors from the coverage set-cover's
// input (ticket 06).
func (v *NetworkView) NoticeCoveredAuthors(now time.Time) map[string]struct{} {
	return coveredOfType(v.NoticeCoverage(now), ClaimSubjectAuthor)
}

// NoticeCoveredTags returns the covered tag subjects as a lookup.
func (v *NetworkView) NoticeCoveredTags(now time.Time) map[string]struct{} {
	return coveredOfType(v.NoticeCoverage(now), ClaimSubjectTag)
}

// NoticeCoveredThreads returns the covered thread subjects as a lookup.
func (v *NetworkView) NoticeCoveredThreads(now time.Time) map[string]struct{} {
	return coveredOfType(v.NoticeCoverage(now), ClaimSubjectThread)
}

// wireClaimQualifiesLocked is the wire-claim half of the gate (ticket
// 12): fresh presence, trusted notice verdict, and — outside threads — a
// relay the claimant is actually connected to that can see the subject.
// The presence is the honesty anchor of a claim the claimant published
// unprompted. Callers hold the write lock.
//
// Self-claims never qualify, and that is deliberate, not an accident of
// the ingest path's self-echo skip: the rendezvous module records only
// peers' presence editions, so this node's own claims always lack a fresh
// presence entry here — which is exactly right, because a forwarder must
// KEEP standing the relay it claims to serve. If own presence were ever
// recorded locally, the covered set would swallow the claimant's own
// subjects and the forwarder would trim itself out of a job.
func (v *NetworkView) wireClaimQualifiesLocked(claimant string, subject NoticeSubject, now time.Time) bool {
	p, ok := v.forwarderPresence[claimant]
	if !ok || now.Sub(p.at) >= PresenceFreshnessWindow {
		return false // stale or absent presence: the claim is stale with it
	}
	if v.noticeTrustReader == nil || v.noticeTrustReader(claimant) < ServingTrustLine {
		return false
	}
	if subject.Type == ClaimSubjectThread {
		return true // participants see replies through the thread's own relays
	}
	for _, held := range p.relays {
		if v.relaySeesSubject(held, subject) {
			return true
		}
	}
	return false
}

// ackQualifiesLocked is the ack-backed half of the gate (ticket 12): a
// fresh ack and a trusted notice verdict — NO presence cross-check. The
// subscriber demand-picked this claimant (the ack is the commitment the
// subscriber's own want drew), so the subscriber's reach is not evidence
// the reader has to double-check the way it does for an unprompted
// claim; the audit path holds the claimant accountable instead — a fake
// notice still costs W×5 and drops the record through the trust gate.
//
// Freshness borrows presence the way Backfill's designated set does
// (freshness = max(ack receipt, last presence edition) inside
// PresenceFreshnessWindow): a claimant that keeps its presence flowing
// stays qualified without re-acking every window, and one that goes
// quiet — no re-ack, no presence — ages out with the same clock. Callers
// hold the write lock.
// ackQualifiesLocked is one ack-backed claimant's half of the gate: the
// ack's own receipt time fresh within PresenceFreshnessWindow, trust over
// the line. The freshness uses the ACK's own receipt time — the
// subscriber's direct evidence, refreshed by the renegotiation's re-acks
// — NOT the claimant's presence: the presence editions arrive through the
// control plane, whose coverage-planned legs lose the claimant hubs at
// scale (the static-overlay study's bootstrap gap), and a subscriber-side
// coverage test that depends on the subscriber's view of the claimant's
// presence breaks exactly when the control plan trims those hubs. The
// claimant's actual liveness is detected by the delivery shortfall (the
// ordering deprioritizes) and the renegotiation's re-ack absence (the
// ack ages past the window) — both subscriber-side, both robust to the
// control-plan drops.
func (v *NetworkView) ackQualifiesLocked(claimant, subjectKey string, now time.Time) bool {
	at, ok := v.forwarderAcks[subjectKey][claimant]
	if !ok {
		return false
	}
	if now.Sub(at) >= AckFreshnessWindow {
		return false
	}
	if v.noticeTrustReader == nil || v.noticeTrustReader(claimant) < ServingTrustLine {
		return false
	}
	return true
}

// relaySeesSubject reports whether a relay the claimant holds is inside the
// subject's known outbox set — the presence cross-check. An author subject
// resolves against the author's advertised outbox list; a tag subject
// against the relays where the tag has observed activity or adopted
// signals. Unknown outbox sets fail closed: no evidence the claimant can
// see the subject means the claim counts for nothing.
func (v *NetworkView) relaySeesSubject(relayID string, subject NoticeSubject) bool {
	switch subject.Type {
	case ClaimSubjectAuthor:
		for _, r := range v.relayLists[subject.ID] {
			if r.ID == relayID && r.Type == RelayOutbox {
				return true
			}
		}
		return false
	case ClaimSubjectTag:
		if _, active := v.tagActivity[subject.ID][relayID]; active {
			return true
		}
		for _, r := range v.discovered[subject.ID] {
			if r.ID == relayID {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// claimantOutboxLocked returns the qualifying claimant's dialable outbox
// relays for the notice REQ leg, resolved through the registry the way
// relaysOfType does. Callers hold the write lock.
func (v *NetworkView) claimantOutboxLocked(claimant string) []Relay {
	out := make([]Relay, 0, 2)
	for _, r := range v.relayLists[claimant] {
		if r.Type != RelayOutbox {
			continue
		}
		out = append(out, v.relayByID(r.ID))
	}
	return out
}

// pruneForwardingLocked drops presence editions past the freshness window,
// every claim whose claimant no longer has a fresh presence, and — with
// the same clock (ticket 12) — every ack whose receipt-time-plus-presence
// freshness has expired, plus the delivery counters of pubkeys that no
// longer hold claim, ack or presence. Claims borrow their liveness from
// presence, acks borrow theirs from receipt-plus-presence, so everything
// ages out together and no background reaper exists. Callers hold the
// write lock.
func (v *NetworkView) pruneForwardingLocked(now time.Time) {
	for claimant, p := range v.forwarderPresence {
		if now.Sub(p.at) >= PresenceFreshnessWindow {
			delete(v.forwarderPresence, claimant)
		}
	}
	for key, byClaimant := range v.forwarderClaims {
		for claimant := range byClaimant {
			if _, fresh := v.forwarderPresence[claimant]; !fresh {
				delete(byClaimant, claimant)
			}
		}
		if len(byClaimant) == 0 {
			delete(v.forwarderClaims, key)
		}
	}
	for key, byClaimant := range v.forwarderAcks {
		for claimant, at := range byClaimant {
			last := at
			if p, present := v.forwarderPresence[claimant]; present && p.at.After(last) {
				last = p.at
			}
			if now.Sub(last) >= PresenceFreshnessWindow {
				delete(byClaimant, claimant)
			}
		}
		if len(byClaimant) == 0 {
			delete(v.forwarderAcks, key)
		}
	}
	live := make(map[string]struct{}, len(v.forwarderPresence))
	for claimant := range v.forwarderPresence {
		live[claimant] = struct{}{}
	}
	for _, byClaimant := range v.forwarderClaims {
		for claimant := range byClaimant {
			live[claimant] = struct{}{}
		}
	}
	for _, byClaimant := range v.forwarderAcks {
		for claimant := range byClaimant {
			live[claimant] = struct{}{}
		}
	}
	for claimant := range v.noticeDeliveries {
		if _, keep := live[claimant]; !keep {
			delete(v.noticeDeliveries, claimant)
		}
	}
}

// parseNoticeSubjectKey splits a claim d-tag back into its subject.
func parseNoticeSubjectKey(key string) (NoticeSubject, bool) {
	for i := range key {
		if key[i] == ':' {
			subject := NoticeSubject{Type: key[:i], ID: key[i+1:]}
			if !ValidClaimSubject(subject.Type) || subject.ID == "" {
				return NoticeSubject{}, false
			}
			return subject, true
		}
	}
	return NoticeSubject{}, false
}

// coveredOfType projects a coverage map onto one subject type's lookup.
func coveredOfType(coverage map[NoticeSubject][]Relay, subjectType string) map[string]struct{} {
	out := make(map[string]struct{})
	for subject := range coverage {
		if subject.Type == subjectType {
			out[subject.ID] = struct{}{}
		}
	}
	return out
}

// sortRelaysByID orders a relay slice by ID for deterministic plans.
func sortRelaysByID(relays []Relay) {
	sort.Slice(relays, func(i, j int) bool { return relays[i].ID < relays[j].ID })
}
