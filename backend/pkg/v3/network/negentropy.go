package network

import (
	"log"
	"os"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip77/negentropy"
	"github.com/nbd-wtf/go-nostr/nip77/negentropy/storage/vector"
)

// Negentropy reconciliation for want-lists (network-pooling ticket 09,
// grilled 2026-11-16): author-scoped, one-way set reconciliation between
// two peers, replacing the O(matching-set) Have enumeration with
// O(difference) frame exchanges — the go-nostr nip77 core over our own
// coordination plane. As grilled:
//
//   - Frames ride kind 21009, handle-keyed, p-tagged at the counterparty
//     (the open at the known-capable reporter; later rounds at the
//     first-responder claimant — a p-tag is metadata, every subscribed
//     peer still sees the frame, so the claim still governs).
//   - One-way: the requester learns the ids the responder holds that it
//     lacks (its HaveNots) and fetches them through the ordinary
//     phase-B path. Frames replace phase A only.
//   - Missing capability = no attempt (a plain author want); the
//     AnswerTTL fallback fires only when a capable reporter stays
//     silent — one timer, on this path only.
//   - Privacy (accepted, documented): the opening frame carries the
//     requester's set fingerprints, so the responder learns
//     approximately which of the author's notes the requester holds.
//     Bounded to one author's set; the future work lands in the
//     capabilities document's map keys.

// KindReconciliation is the frame event's ephemeral kind — 21009, after
// the verdict (21008), inside the coordination family's neighborhood.
const KindReconciliation = 21008 + 1

const (
	// reconciliationFrameLimit is the hex-byte ceiling per frame note —
	// safely under the smallest max_message_length the bootstrap
	// measurements saw, while keeping the fingerprint block granularity
	// fine enough that author sets converge in a handful of rounds.
	reconciliationFrameLimit = 4096
	// reconciliationSetCap bounds the responder's materialized set: an
	// author's held notes beyond this are answered with a plain Have —
	// the protocol's advantage shrinks as sets grow, and the cap is the
	// responder's DoS ceiling.
	reconciliationSetCap = 10000
	// serverReconciliationMax bounds the responder's per-handle sessions
	// (LRU): a handle a requester abandons ages out rather than pinning
	// memory.
	serverReconciliationMax = 8
)

// ReconciliationAnswerTTL is how long the requester waits for a capable
// peer's first frame before degrading to the plain author want. A var
// (the WatermarkCadence rule) so tests shrink it; production matches the
// fetch family's five minutes.
var ReconciliationAnswerTTL = 5 * time.Minute

// ReconciliationFrame is the wire payload: one negentropy frame for one
// handle's one author-scoped reconciliation. Peer is the routing-only
// p-tag target (the open's reporter, later rounds' claimant) — payload
// internal, never serialized.
type ReconciliationFrame struct {
	From   string `json:"from"`
	Handle string `json:"handle"`
	Author string `json:"author"`
	Frame  string `json:"frame"`
	peer   string `json:"-"`
}

func (f ReconciliationFrame) ToNote(author social.Contact) Note {
	f.From = author.Node.Pubkey
	note := eventNote(author, KindReconciliation, f)
	note.Mentions = []string{f.peer}
	note.ExtraTags = nostr.Tags{nostr.Tag{"handle", f.Handle}}
	return note
}

func (f *ReconciliationFrame) stampFrom(pubkey string) { f.From = pubkey }

// ParseReconciliationFrame decodes a frame note. ok is false for a wrong
// kind, malformed JSON, or a frame missing its handle, author, or body.
func ParseReconciliationFrame(note Note) (ReconciliationFrame, bool) {
	return parseEvent[ReconciliationFrame](note, KindReconciliation, func(f ReconciliationFrame) bool {
		return f.Handle != "" && f.Frame != "" && f.Author != ""
	})
}

// authorSet builds the sealed vector of one author's held 64-hex ids —
// the Storage seam's store side. Ids of any other shape (test fixtures,
// malformed rows) are skipped, not crashed on: the library panics on bad
// id sizes, and a foreign-shaped id is not a reconcilable item.
func authorSet(store ContentSource, author string) *vector.Vector {
	vec := vector.New()
	for _, note := range store.Snapshot() {
		if note.Author.Node.Pubkey != author || len(note.ID) != 64 {
			continue
		}
		vec.Insert(nostr.Timestamp(note.Timestamp.Unix()), note.ID)
	}
	vec.Seal()
	return vec
}

// authorSetForRequester is the responder-side, policy-filtered counterpart of
// authorSet. Negentropy compresses inventory; it must not bypass per-item Have
// rules merely because its wire shape is not a list of ids.
func (f *Fulfiller) authorSetForRequester(requester, author string) *vector.Vector {
	vec := vector.New()
	for _, note := range f.store.Snapshot() {
		if note.Author.Node.Pubkey != author || len(note.ID) != 64 {
			continue
		}
		decision := f.discoveryAsk(ServeRequest{Requester: requester, Class: AskLocation, Resource: ResourceFromNote(note)})
		if decision.Locations {
			vec.Insert(nostr.Timestamp(note.Timestamp.Unix()), note.ID)
		}
	}
	vec.Seal()
	return vec
}

// pendingReconciliation is the requester's one outstanding session.
type pendingReconciliation struct {
	handle   string
	author   string
	peer     string // the capable reporter the open was aimed at
	claimant string // first responder — the lock; once set, only its frames count
	neg      *negentropy.Negentropy
	timer    *time.Timer
	// exchangeMu serializes the library's Reconcile calls: the response
	// broker's fan-in can deliver the same coordination frame twice
	// (several legs see it), the first delivery concludes and drops the
	// session (closing the library's channels), and the second's
	// Reconcile on the closed session panics inside go-nostr. Holding
	// exchangeMu across Reconcile and re-checking session liveness
	// under b.mu afterwards closes the race.
	exchangeMu sync.Mutex
	// outcome records the session's per-author verdict for the batch
	// summary (subscription-liveness ticket 09). Written by the session's
	// own paths under b.mu; read through FollowReconciliationVerdicts.
	outcome string
	// concludedAt is when the session reached its verdict (completion,
	// unsupported, timeout, or failure). Zero while open.
	concludedAt time.Time
}

// reconciliationVerdictTTL bounds how long one per-author verdict stays
// queryable after its session concluded — the batch summary reads
// current evidence, not a session log. A var (test-shrinkable), derived
// from the answer TTL like the other window family members.
var reconciliationVerdictTTL = ReconciliationAnswerTTL * 2

type reconciliationVerdict struct {
	outcome string
	peer    string
	at      time.Time
}

// Reconciliation verdict values — the per-author outcomes ticket 09's
// batch summaries select candidate work from. Equivalence is never
// permanent proof: a summary verdict is cheap evidence, re-evaluated on
// the follow window's next pass.
const (
	// ReconciliationFresh: the sets reconciled to no difference.
	ReconciliationFresh = "fresh"
	// ReconciliationDeficit: the peer held ids we lack (the fetch path
	// owns the gap); the session itself completed.
	ReconciliationDeficit = "peer-ahead"
	// ReconciliationUnsupported: the peer never claimed the capability —
	// no session was opened, the plain want is the path.
	ReconciliationUnsupported = "unsupported"
	// ReconciliationNoEvidence: the session opened but no frame ever came
	// back within the answer window — capable-but-silent.
	ReconciliationNoEvidence = "no-evidence"
	// ReconciliationFailed: the session's own exchange errored (a
	// malformed frame, a broken library call).
	ReconciliationFailed = "failed"
)

// RequestAuthorReconciliation opens one reconciliation with peer for
// author's held notes: only when peer published the negentropy capability
// (the grilled missing-capability default — a stock client is never
// asked), one outstanding per (author, peer), the opening frame p-tagged
// at peer. The requester's set is what it already holds by that author,
// so the difference the protocol computes is exactly the gap the
// follow-observed report named.
func (b *Backfill) RequestAuthorReconciliation(author, peer string) {
	if b.queue == nil || author == "" || peer == "" {
		return
	}
	if !b.conn.view.PeerHasCapability(peer, CapNegentropy) {
		return // missing capability: no attempt, no timer — the plain want path
	}

	b.mu.Lock()
	for _, p := range b.reconciliations {
		if p.author == author && p.peer == peer {
			b.mu.Unlock()
			return // one outstanding per (author, peer)
		}
	}
	if b.reconciliations == nil {
		b.reconciliations = map[string]*pendingReconciliation{}
	}
	held := b.store
	if b.heldSource != nil {
		held = b.heldSource
	}
	vec := authorSet(held, author)
	p := &pendingReconciliation{
		handle: b.newHandle(),
		author: author,
		peer:   peer,
		neg:    negentropy.New(vec, reconciliationFrameLimit),
	}
	b.reconciliations[p.handle] = p
	b.mu.Unlock()

	// The session's HaveNots drain: the library's Reconcile sends every
	// missing id to an unbuffered channel while the caller invokes it
	// synchronously, so a large difference deadlocks the exchange at the
	// first channel send — the requester's Reconcile never returns, the
	// session never concludes, and the recovery silently hangs (the
	// negentropy verification run's root cause, 2026-11-30). The drainer
	// queues the missing ids for the sweep's fetch, the same flow the
	// conclusion's sweepNow would run, and exits when the library closes
	// the channels at session end — or after a bounded lifetime if the
	// session died without closing them.
	go func() {
		deadline := time.After(10 * time.Minute)
		for {
			select {
			case id, open := <-p.neg.HaveNots:
				if !open {
					b.sweepNow()
					return
				}
				b.mu.Lock()
				if !b.held(id) {
					b.wanted[id] = b.now()
				}
				b.mu.Unlock()
			case <-deadline:
				return
			}
		}
	}()

	// The capable-but-silent fallback: one timer, only on this path. A
	// claim inside the window stops it; silence degrades to the plain
	// author want the gap flow always had.
	p.timer = time.AfterFunc(ReconciliationAnswerTTL, func() {
		b.mu.Lock()
		if p.claimant == "" {
			p.outcome = ReconciliationNoEvidence
			p.concludedAt = b.now()
			delete(b.reconciliations, p.handle)
			author := p.author
			b.mu.Unlock()
			b.RequestAuthorSince(author, time.Time{})
			return
		}
		b.mu.Unlock()
	})

	// The verdict stays open (empty) until the session concludes; the
	// frame exchange paths below record it.
	p.outcome = ""
	p.concludedAt = time.Time{}
	b.emitFrame(ReconciliationFrame{
		Handle: p.handle, Author: author, Frame: p.neg.Start(),
	}, peer)
}

// HasReconciliation reports whether the requester holds a pending
// session for handle — the subscriber's routing test: frames for handles
// this node opened feed the requester, all others are offered to the
// fulfiller (or ignored).
func (b *Backfill) HasReconciliation(handle string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.reconciliations[handle]
	return ok
}

// emitFrame signs and publishes one frame note at the counterparty.
func (b *Backfill) emitFrame(f ReconciliationFrame, peer string) {
	f.peer = peer
	if signed, ok := b.signEmit(f.ToNote(b.self)); ok {
		b.coord.RecordEmitted("reconciliation")
		b.queue.Enqueue(signed)
	}
}

// RecordReconciliationFrame folds one incoming frame into the requester
// side: only the claimant's frames count (the first-responder lock — a
// second peer interleaving rounds would corrupt the protocol), the
// library computes the next frame or the done marker, and the
// difference's ids go through the ordinary wanted/fetch path.
func (b *Backfill) RecordReconciliationFrame(note Note) {
	f, ok := ParseReconciliationFrame(note)
	if !ok || f.From == b.self.Node.Pubkey {
		return // malformed, or our own frame echoing back on a shared relay
	}
	if !b.reconciliationDedup.firstTime(note.ID) {
		return // the response broker and coordination REQ delivered one frame twice
	}

	b.mu.Lock()
	p, pending := b.reconciliations[f.Handle]
	if !pending {
		b.mu.Unlock()
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("recon-trace: frame for unknown handle=%.8s from=%.8s\n", f.Handle, f.From)
		}
		return
	}
	if p.claimant == "" {
		p.claimant = f.From
		if p.timer != nil {
			p.timer.Stop()
		}
	} else if p.claimant != f.From {
		b.mu.Unlock()
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("recon-trace: late second responder handle=%.8s from=%.8s\n", f.Handle, f.From)
		}
		return // a late second responder: not the claimant, ignored
	}
	b.mu.Unlock()

	// One exchange at a time: the broker's fan-in can deliver the same
	// frame twice (several legs see it), the first delivery concludes
	// and drops the session (closing the library's channels), and a
	// second Reconcile on the closed session panics inside go-nostr.
	// The exchange holds the session's own mutex, and the liveness
	// re-check below drops a delivery that raced a concluded session.
	p.exchangeMu.Lock()
	b.mu.Lock()
	if _, still := b.reconciliations[f.Handle]; !still {
		b.mu.Unlock()
		p.exchangeMu.Unlock()
		return // a duplicate racing the session's own conclusion
	}
	b.mu.Unlock()

	output, err := p.neg.Reconcile(f.Frame)
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		log.Printf("recon-trace: requester round handle=%.8s err=%v outLen=%d done=%v\n", f.Handle, err, len(output), output == "")
	}
	if err != nil {
		b.mu.Lock()
		p.outcome = ReconciliationFailed
		p.concludedAt = b.now()
		b.mu.Unlock()
		b.recordReconciliationVerdict(p.author, p.claimant, ReconciliationFailed)
		b.dropReconciliation(f.Handle)
		p.exchangeMu.Unlock()
		return
	}
	if output == "" {
		// Done: the library closed Haves/HaveNots — drain the ids we lack
		// and hand them to the ordinary fetch path. The drop stays under
		// exchangeMu: a duplicate delivery must find the session gone at
		// its own liveness check, never Reconcile on closed channels.
		ids := make([]string, 0, 16)
		for id := range p.neg.HaveNots {
			ids = append(ids, id)
		}
		verdict := ReconciliationFresh
		if len(ids) > 0 {
			verdict = ReconciliationDeficit
		}
		b.mu.Lock()
		p.outcome = verdict
		p.concludedAt = b.now()
		b.mu.Unlock()
		b.recordReconciliationVerdict(p.author, p.claimant, verdict)
		b.dropReconciliation(f.Handle)
		p.exchangeMu.Unlock()
		if len(ids) == 0 {
			return
		}
		b.mu.Lock()
		now := b.now()
		for _, id := range ids {
			if !b.held(id) {
				b.wanted[id] = now
			}
		}
		b.mu.Unlock()
		b.sweepNow()
		return
	}
	// The intermediate round releases the exchange before its own
	// emission: the next frame's delivery re-enters through the same
	// serialized path.
	b.emitFrame(ReconciliationFrame{Handle: f.Handle, Author: f.Author, Frame: output}, p.claimant)
	p.exchangeMu.Unlock()
}

func (b *Backfill) dropReconciliation(handle string) {
	b.mu.Lock()
	if p, ok := b.reconciliations[handle]; ok && p.timer != nil {
		p.timer.Stop()
	}
	delete(b.reconciliations, handle)
	b.mu.Unlock()
}

// recordReconciliationVerdict writes one concluded session's per-author
// outcome. The peer with the shortest id wins a tie so concurrent
// sessions for one author converge instead of flip-flopping.
func (b *Backfill) recordReconciliationVerdict(author, peer, outcome string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.reconciliationVerdicts == nil {
		b.reconciliationVerdicts = make(map[string]reconciliationVerdict)
	}
	if existing, ok := b.reconciliationVerdicts[author]; ok && existing.peer < peer && outcome == existing.outcome {
		return // keep the incumbent's fresher evidence
	}
	b.reconciliationVerdicts[author] = reconciliationVerdict{outcome: outcome, peer: peer, at: b.now()}
}

// FollowReconciliationVerdicts snapshots the per-author reconciliation
// outcomes still inside the verdict TTL: exactly the evidence a batch
// summary selects candidate work from — fresh authors skip, deficit and
// no-evidence authors re-enter, unsupported authors route to the plain
// want. The map is a copy; callers cannot mutate the ledger.
func (b *Backfill) FollowReconciliationVerdicts() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]string, len(b.reconciliationVerdicts))
	now := b.now()
	for author, v := range b.reconciliationVerdicts {
		if now.Sub(v.at) > reconciliationVerdictTTL {
			delete(b.reconciliationVerdicts, author)
			continue
		}
		out[author] = v.outcome
	}
	return out
}

// serverReconciliation is the responder's per-handle session: the sealed
// author set (materialized once per reconciliation) and the library
// instance bound to it.
type serverReconciliation struct {
	neg     *negentropy.Negentropy
	touched time.Time
}

// OfferReconciliation answers one frame as the responder: the location
// rung of the serve gate (frames are id knowledge — the Have rung), the
// set cap falling back to a plain Have (the answer the requester would
// have gotten without the capability, correlated by the handle), and the
// response frame published on the relays the request arrived on — the
// Have rule, verbatim.
func (f *Fulfiller) OfferReconciliation(note Note) {
	frame, ok := ParseReconciliationFrame(note)
	if !ok || frame.From == f.self.Node.Pubkey {
		return
	}
	f.coord.RecordReceived("reconciliation")

	// The location rung, with the emission gate on its verdict — the same
	// discipline OnDiscovery applies to every want it sees: a frame flood
	// from one sender is capped like one want flood.
	dec := f.discoveryAsk(ServeRequest{Requester: frame.From, Class: AskLocation, Resource: Resource{Author: frame.Author}})
	if !dec.Locations {
		f.coord.RecordDeclined(dec.Reason)
		return
	}
	if !f.emission.Allow(frame.From, KindReconciliation, dec.Verdict, EmissionBudgetDiscovery) {
		f.coord.RecordDeclined("reconciliation-emission-budget")
		return
	}

	f.mu.Lock()
	if f.reconciliations == nil {
		f.reconciliations = map[string]*serverReconciliation{}
	}
	srv := f.reconciliations[frame.Handle]
	if srv == nil {
		vec := f.authorSetForRequester(frame.From, frame.Author)
		if vec.Size() > reconciliationSetCap {
			f.mu.Unlock()
			f.offerAuthorHave(note, frame)
			return
		}
		srv = &serverReconciliation{neg: negentropy.New(vec, reconciliationFrameLimit)}
		f.reconciliations[frame.Handle] = srv
		for len(f.reconciliations) > serverReconciliationMax {
			var oldestKey string
			var oldest time.Time
			for k, v := range f.reconciliations {
				if oldest.IsZero() || v.touched.Before(oldest) {
					oldestKey, oldest = k, v.touched
				}
			}
			delete(f.reconciliations, oldestKey)
		}
	}
	srv.touched = time.Now()
	f.mu.Unlock()

	output, err := srv.neg.Reconcile(frame.Frame)
	if err != nil {
		// A malformed frame dies with its session; the requester's own
		// timeout is the recovery, never a protocol error on the wire.
		f.mu.Lock()
		delete(f.reconciliations, frame.Handle)
		f.mu.Unlock()
		return
	}
	if output == "" {
		return // the requester told us it is done
	}
	resp := ReconciliationFrame{Handle: frame.Handle, Author: frame.Author, Frame: output}
	f.answerFrame(note, resp)
}

// answerFrame publishes one response frame on the relays the request
// arrived on — SeenOn, the Have rule — through the same Fulfill path
// every directed answer takes.
func (f *Fulfiller) answerFrame(request Note, resp ReconciliationFrame) {
	if signed, ok := f.signEmit(resp.ToNote(f.self)); ok {
		f.coord.RecordEmitted("reconciliation")
		_ = f.conn.Fulfill([]Note{signed}, request.SeenOn)
	}
}

// offerAuthorHave answers a capped-out reconciliation with the ordinary
// discovery answer for the author, correlated by the session handle — the
// requester's RecordHave drops the pending session on that correlation,
// so the fallback lands as ids, never as a silent timeout.
func (f *Fulfiller) offerAuthorHave(request Note, frame ReconciliationFrame) {
	ids := make([]string, 0, 16)
	for _, note := range f.store.Snapshot() {
		if note.Author.Node.Pubkey == frame.Author && len(note.ID) == 64 {
			ids = append(ids, note.ID)
		}
	}
	ids = f.filterDiscovery(frame.From, ids)
	if len(ids) == 0 {
		return
	}
	f.recordHave(frame.Handle, frame.Handle, ids)
	have := Have{Request: frame.Handle, IDs: ids}.ToNote(f.self)
	if signed, ok := f.signEmit(have); ok {
		f.coord.RecordEmitted("have")
		f.coord.RecordAnswered("have")
		_ = f.conn.Fulfill([]Note{signed}, request.SeenOn)
	}
}
