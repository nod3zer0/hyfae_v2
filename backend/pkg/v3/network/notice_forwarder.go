package network

import (
	"log"
	"os"
	"sort"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// NoticeForwarder is the forwarder half of the negotiation loop
// (post-notice forwarding ticket 05): the local matcher that turns
// peers' subscription wants into serving state, acks, forwarder claims,
// and post notices.
//
// The shape is Fulfiller's — a network component fed by the Subscriber's
// ingest path, not a module — because its inputs already arrive on
// existing legs. A subscriber's notice want is an ordinary kind:30008
// want-list; the Subscriber already routes every observed want to the
// Fulfiller's discovery half, and the same case now also offers it here
// (ObserveNoticeWant, via Subscriber.SetNoticeWantObserver). A claimed
// subject's posts arrive through the ordinary pump — the noticeforward
// module declares subscriptions whose filters are the node's live claims
// and hands each matched note to OnPost — so the forwarder invents no new
// wire traffic to discover anything: it answers what the negotiation
// loop's other half already publishes.
//
// Claims are demand-driven and self-selected, the spec's own reading of
// "published when the relationship starts": the relationship — this node
// serving a subject's notices — begins when the first want for that
// subject arrives AND the node can actually serve it (the claimable set,
// wired as SetClaimSource: the subjects whose content this node already
// pulls through its own standing subscriptions). A want for a subject the
// node cannot serve is ignored, so hostile or random wants cannot inflate
// the claim set; a want for a servable subject publishes one
// parameterized-replaceable claim per subject, static while the
// relationship holds, retracted when the capability ends (RefreshClaims
// reconciles on the composition root's follow/interest hooks). Emission
// arithmetic falls out of that shape: claims are bounded by real demand,
// acks are one per (subject, subscriber, want handle) — the receiver-side
// gates (EmissionBudgetSocialSignal for claims and notices,
// EmissionBudgetCoordinationSignal for acks) see family-shaped traffic.
//
// The subscriber half of the loop — ack consumption, the K-designated
// set, and handle-rotation renegotiation — lives on Backfill, which owns
// the want ledger those rotations rewrite. The two halves share only the
// wire kinds.
//
// Ranking claimants for preference (spec: "next claimant ranked by
// fn:notifications trust × presence freshness") is deliberately NOT
// machinery here or on Backfill: claims are self-selected, so the
// subscriber's "preference" is informational only — the covered-set gate
// (NoticeCoverage) is the authoritative read of who qualifies, and
// renegotiation is a republish, not a selection. If a selection order is
// ever needed, it reads the same gate's inputs; nothing here pre-computes
// it.
type NoticeForwarder struct {
	self  social.Contact
	queue *DeliveryQueue

	// Signer signs the claim and ack notes this component emits. nil
	// leaves them unsigned — Backfill's own test posture (eventNote-built
	// notes carry no Raw and wssConn.Publish refuses them), so an
	// unsigned emission dies at the dialer exactly as it did before the
	// SignNote seam existed. The production composition root sets it.
	Signer SignerOfEvents

	// claimSource reports the subjects this node could serve notices for
	// — the standing content coverage its own subscriptions already
	// pull. Read on RefreshClaims, never on the want path: the source
	// may cross a store boundary (the retention sibling's interests
	// read), and a want burst must not turn into a query storm. Set via
	// SetClaimSource; nil keeps the claimable set empty, which makes the
	// forwarder observe wants and serve nothing — the honest off state.
	claimSource func() ([]NoticeSubject, error)

	mu sync.Mutex
	// snapshot is the last RefreshClaims' claimable set, copy-on-write:
	// readers (the want path, OnPost, the module's filter closures) take
	// the pointer without copying, writers rebuild it whole.
	snap *claimSnapshot
	// claims are the live claim editions this node has published, keyed
	// by subject (ClaimDTag form). A claim is static while the
	// relationship holds; the only transitions are publish (first want
	// for a servable subject) and retract (RefreshClaims saw the
	// capability end).
	claims map[string]struct{}
	// matcher is the local subject → interested followers map the spec's
	// negotiation loop names: subscriber pubkey → the want handle this
	// node last acked for that subscriber, so a retransmitted want
	// edition re-acks nothing and a renegotiated one (fresh handle)
	// re-acks exactly once. Bounded at noticeMatcherBound entries total;
	// a full matcher declines to ack rather than growing.
	matcher map[string]map[string]string
	// onChange is the claims-changed callback, fired whenever the
	// live claim set gains or loses a subject — the composition root
	// hooks the pump replan there, exactly as it hooks OnFollowsChanged.
	onChange func()
	// claimsDirty (ticket 12) marks the claim source's in-memory inputs
	// as changed since the last snapshot. The observed-authors source
	// grows per served note, and a snapshot rebuild per observation
	// would replan the pump per note; instead the want path reads the
	// flag: a want whose subject is missing from the snapshot forces
	// exactly one reconcile before the capability check answers, so a
	// demand-driven claim is never refused for snapshot staleness and an
	// observation storm costs no rebuilds.
	claimsDirty bool
	// ackClock is the per-(subject, subscriber) last-ack-emission time
	// the republish cadence reads: RefreshClaims re-issues an ack whose
	// age passes AckRepublishCadence, refreshing the subscriber's
	// receipt-time freshness without a want retransmission. Keyed the
	// same way matcher is; an entry's removal follows the matcher's.
	ackClock map[string]map[string]time.Time
	// republishCursor rotates the republish batch through the (subject,
	// subscriber) matrix so each tick re-acks at most
	// AckRepublishBatch pairs and successive ticks cover different
	// pairs. Without it one tick re-acks the whole matrix: at a 10s
	// study cadence that is ~330 emissions per claimant per tick, each
	// fanned out per-subscriber hub-side — the goroutine storm the
	// static-overlay study measured (~10k goroutines/s process-wide).
	// The batch keeps every pair's refresh cycle at
	// (matrix/batch)×cadence, far inside AckFreshnessWindow.
	republishCursor int
}

// AckRepublishBatch caps one republish tick's emissions. Sized so the
// full matrix still cycles well inside AckFreshnessWindow at the
// default cadence: a 44-pair matrix at batch 16 re-acks each pair
// every ~15 minutes against a 60-minute freshness window (ADR 0048:
// every emission rate is a named constant).
const AckRepublishBatch = 16

// noticeMatcherBound caps the matcher's total (subject, subscriber)
// entries — maxAnswered's scale for the same reason: beyond it a matcher
// is not memory this node agreed to spend, and an unacked want is the
// requester's own renegotiation problem, not our memory leak.
const noticeMatcherBound = 4096

// NoMatchToken is the stand-in value an empty claim set puts into a
// subject filter so the filter matches nothing: it can never equal a
// pubkey, tag, or event id, so an author/tag/root list containing only it
// selects no event at all — the alternative, an empty filter dimension,
// would match everything and make an unclaiming node ingest the whole
// firehose. It never reaches a wire REQ (the filter shapes it lives in
// are evaluated locally per event; the wire legs it could join are
// collapsed by the untagged consumers that already own those kinds).
const NoMatchToken = "\x00none"

// claimSnapshot is one RefreshClaims' read-side view: the subjects this
// node can serve — the demand-driven capability set the want path checks
// against. The notice emission's own gate is the LIVE claim set
// (ClaimedAuthors and friends, OnPost), not this snapshot: under the
// observed-authors claim source (ticket 12) the capability set holds
// every author the serve-read firehose observed, and announcing notices
// for all of them unasked would spend the family's emission tier on
// subjects nobody subscribed to. Immutable once built; RefreshClaims
// swaps the pointer.
type claimSnapshot struct {
	subjects map[string]NoticeSubject // ClaimDTag key → subject
}

// NewNoticeForwarder builds the forwarder over the shared outbound path.
// queue may be nil in tests — emissions then skip silently, the same
// posture every emitter in this package takes toward an unwired queue.
func NewNoticeForwarder(self social.Contact, queue *DeliveryQueue) *NoticeForwarder {
	return &NoticeForwarder{
		self:     self,
		queue:    queue,
		claims:   make(map[string]struct{}),
		matcher:  make(map[string]map[string]string),
		ackClock: make(map[string]map[string]time.Time),
		snap:     &claimSnapshot{subjects: map[string]NoticeSubject{}},
	}
}

// SetClaimSource wires the claimable-subject read. Composition time,
// like every other installer; nil keeps the forwarder inert.
func (f *NoticeForwarder) SetClaimSource(src func() ([]NoticeSubject, error)) {
	f.mu.Lock()
	f.claimSource = src
	f.mu.Unlock()
}

// SetOnClaimsChanged wires the callback fired whenever a claim is
// published or retracted. The composition root wires the pump replan —
// the post-source subscriptions' routing is re-evaluated per event
// anyway, but the replan keeps the wire plan honest about what the node
// now serves, exactly as OnFollowsChanged does for the follow set. nil
// clears it.
func (f *NoticeForwarder) SetOnClaimsChanged(fn func()) {
	f.mu.Lock()
	f.onChange = fn
	f.mu.Unlock()
}

// ClaimedAuthors lists the LIVE author claims' subject ids (ticket 12) —
// the noticeforward module's author-shaped post filter, and the emission
// gate OnPost re-checks. The live claim set, not the claimable snapshot,
// is what makes emission honest under the observed-authors claim source:
// a forwarder observes hundreds of authors on its serve-read firehose and
// must announce only the ones a subscriber's want actually drew it to
// serve. The returned slice is fresh per call: read it, never append to it.
func (f *NoticeForwarder) ClaimedAuthors() []string {
	return claimedSubjectIDs(f, ClaimSubjectAuthor)
}

// ClaimedTags lists the live tag claims' subject ids.
func (f *NoticeForwarder) ClaimedTags() []string {
	return claimedSubjectIDs(f, ClaimSubjectTag)
}

// ClaimedThreadRoots lists the live thread claims' root event ids.
func (f *NoticeForwarder) ClaimedThreadRoots() []string {
	return claimedSubjectIDs(f, ClaimSubjectThread)
}

// MatcherEntries reports how many (subject, subscriber) pairs the matcher
// holds — the diagnostic read the studies use to see whether a want
// actually reached a claimant.
func (f *NoticeForwarder) MatcherEntries() int {
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, bySub := range f.matcher {
		n += len(bySub)
	}
	return n
}

// claimedSubjectIDs projects the live claim set onto one subject type,
// sorted for deterministic filters. An empty set yields NoMatchToken so
// the filter can match nothing, never everything.
func claimedSubjectIDs(f *NoticeForwarder, subjectType string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.claims))
	for key := range f.claims {
		if s, ok := parseNoticeSubjectKey(key); ok && s.Type == subjectType {
			out = append(out, s.ID)
		}
	}
	if len(out) == 0 {
		return []string{NoMatchToken}
	}
	sort.Strings(out)
	return out
}

// MarkClaimsDirty records that the claim source's in-memory inputs
// changed since the last snapshot (ticket 12). Nil-safe.
func (f *NoticeForwarder) MarkClaimsDirty() {
	if f == nil {
		return
	}
	f.mu.Lock()
	f.claimsDirty = true
	f.mu.Unlock()
}

// RefreshClaims re-reads the claim source and reconciles the live claim
// set against it: a claim whose subject this node can no longer serve
// gets its Retracted edition published (the supersede mechanism — the
// stale claim would otherwise keep answering the covered-set gate
// forever) and its matcher entries dropped; everything else is left
// exactly as it was. Claims are static while the relationship holds, so
// this is the only reconcile the claim set ever needs, and it runs on
// the composition root's follow/interest hooks — never on a timer, the
// family's no-periodic-emission rule.
//
// A source error is logged and ignored: the previous snapshot stands,
// because retracting live claims on a transient store failure would
// trade a read error for silent coverage loss. Best-effort, like every
// sweep leg in this package.
func (f *NoticeForwarder) RefreshClaims() {
	if f == nil {
		return
	}
	f.mu.Lock()
	src := f.claimSource
	f.mu.Unlock()
	if src == nil {
		return
	}
	subjects, err := src()
	if err != nil {
		log.Printf("network: notice forwarder: claim source: %v", err)
		return
	}
	snap := &claimSnapshot{subjects: make(map[string]NoticeSubject, len(subjects))}
	for _, s := range subjects {
		if s.ID == "" || !ValidClaimSubject(s.Type) {
			continue
		}
		snap.subjects[s.Key()] = s
	}

	f.mu.Lock()
	var retracted []string
	for key := range f.claims {
		if _, capable := snap.subjects[key]; !capable {
			retracted = append(retracted, key)
		}
	}
	for _, key := range retracted {
		delete(f.claims, key)
		delete(f.matcher, key)
		delete(f.ackClock, key)
	}
	f.snap = snap
	f.claimsDirty = false // the reconcile just re-read the source; staleness ends here
	onChange := f.onChange
	// The republish cadence reads the matcher's standing relationships:
	// an ack older than AckRepublishCadence re-issues, refreshing the
	// subscriber's receipt-time freshness. Collected under the lock, the
	// emissions happen after it — the same discipline the retraction
	// emissions follow.
	var republish []NoticeSubject
	var republishSubs [][]string
	now := time.Now()
	for key, bySub := range f.matcher {
		subject, ok := parseNoticeSubjectKey(key)
		if !ok {
			continue
		}
		clock := f.ackClock[key]
		for sub, at := range clock {
			if now.Sub(at) < AckRepublishCadence {
				continue
			}
			if _, standing := bySub[sub]; !standing {
				continue
			}
			republish = append(republish, subject)
			republishSubs = append(republishSubs, []string{sub})
		}
	}
	// The rotated batch: at most AckRepublishBatch emissions per tick,
	// starting where the last tick stopped, so successive ticks cover
	// different (subject, subscriber) pairs and the whole matrix cycles
	// within its freshness window instead of one tick re-acking
	// everything (the flood the static-overlay study measured).
	if len(republish) > AckRepublishBatch {
		offset := f.republishCursor % len(republish)
		f.republishCursor += AckRepublishBatch
		rotated := make([]NoticeSubject, 0, AckRepublishBatch)
		rotatedSubs := make([][]string, 0, AckRepublishBatch)
		for i := 0; i < AckRepublishBatch; i++ {
			idx := (offset + i) % len(republish)
			rotated = append(rotated, republish[idx])
			rotatedSubs = append(rotatedSubs, republishSubs[idx])
		}
		republish, republishSubs = rotated, rotatedSubs
	}
	f.mu.Unlock()

	for i, subject := range republish {
		signed, ok := f.signEmit(SubscriptionAck{
			SubjectType: subject.Type,
			SubjectID:   subject.ID,
			Subscriber:  republishSubs[i][0],
		}.ToNote(f.self))
		if !ok {
			continue
		}
		f.mu.Lock()
		if f.ackClock[subject.Key()] == nil {
			f.ackClock[subject.Key()] = make(map[string]time.Time)
		}
		f.ackClock[subject.Key()][republishSubs[i][0]] = time.Now()
		f.mu.Unlock()
		f.emitAsync(signed)
	}

	for _, key := range retracted {
		subject, ok := parseNoticeSubjectKey(key)
		if !ok {
			continue
		}
		if signed, ok := f.signEmit(ForwarderClaim{
			SubjectType: subject.Type, SubjectID: subject.ID, Retracted: true,
		}.ToNote(f.self)); ok {
			f.emitAsync(signed)
		}
	}
	// The callback fires after the state change is durable in memory and
	// the retractions are handed off — a replanning listener sees the
	// shrunk claim set, never the pre-reconcile one.
	if onChange != nil {
		onChange()
	}
}

// ObserveNoticeWant folds one peer's subscription want into the matcher:
// a notice-shaped want (Kinds exactly [KindPostNotice]) naming exactly
// one subject this node can serve records the subscriber under that
// subject, publishes the forwarder claim if the relationship is new, and
// answers the addressed SubscriptionAck — once per want handle, so
// retransmitted editions re-ack nothing and a renegotiated want (fresh
// handle) re-acks exactly once.
//
// Deliberately narrow on three axes, each a flood bound rather than a
// convenience: a retracted want names no subject (Retracted alone is
// valid) and is ignored — an unsubscription is the subscriber's ledger
// business, not a matcher event; a want naming several subjects is
// ignored, because one want minting a claim per named author would let a
// single hostile ask grow the claim set unboundedly; and a subject
// outside the claimable set is ignored, because serving what this node
// cannot see is exactly the lie the covered-set gate's presence
// cross-check exists to catch on the reader's side — refusing it here
// keeps the lie off the wire in the first place.
func (f *NoticeForwarder) ObserveNoticeWant(want WantList) {
	if f == nil {
		return
	}
	if want.Retracted || want.From == "" || want.From == f.self.Node.Pubkey {
		return // our own edition echoing back, or nobody to serve
	}
	subject, ok := noticeWantSubject(want)
	if !ok {
		return
	}
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		log.Printf("notice-trace: want self=%.8s from=%.8s subject=%.8s retracted=%v",
			f.self.Node.Pubkey[:8], want.From[:8], subject.ID[:8], want.Retracted)
	}
	key := subject.Key()

	f.mu.Lock()
	if _, capable := f.snap.subjects[key]; !capable && f.claimsDirty {
		// The claim source's in-memory inputs changed since the last
		// snapshot (ticket 12): the serve-read may have observed this
		// subject after the snapshot was built. One reconcile re-reads
		// the source — the dirty flag keeps an observation storm from
		// rebuilding per note, and the want path pays the read only when
		// the source actually moved. Never holding f.mu across the
		// reconcile (RefreshClaims takes it itself).
		f.mu.Unlock()
		f.RefreshClaims()
		f.mu.Lock()
	}
	if _, capable := f.snap.subjects[key]; !capable {
		// The transport-loss retry (the static-overlay study): the
		// serve-read's REQ may have missed the subject's posts under
		// connection churn (ticket 13), leaving the snapshot stale even
		// though the claim source's inputs include the subject. One
		// reconcile as a retry — the cost is one source read per refused
		// want, bounded by the matcher's entry cap.
		f.mu.Unlock()
		f.RefreshClaims()
		f.mu.Lock()
		if _, capable := f.snap.subjects[key]; !capable {
			f.mu.Unlock()
			return
		}
	}
	bySub := f.matcher[key]
	if bySub == nil {
		if f.matcherEntriesLocked() >= noticeMatcherBound {
			f.mu.Unlock()
			return // matcher full: decline silently, the requester renegotiates
		}
		bySub = make(map[string]string)
		f.matcher[key] = bySub
	}
	if bySub[want.From] == want.Handle {
		f.mu.Unlock()
		return // this want edition is already acked; re-acking burns the ack tier for nothing
	}
	bySub[want.From] = want.Handle
	newlyClaimed := false
	if _, live := f.claims[key]; !live {
		f.claims[key] = struct{}{}
		newlyClaimed = true
	}
	// The ack clock starts here: the want path's ack is the first
	// emission, the republish cadence counts its age from it.
	if f.ackClock[key] == nil {
		f.ackClock[key] = make(map[string]time.Time)
	}
	f.ackClock[key][want.From] = time.Now()
	onChange := f.onChange
	f.mu.Unlock()

	go func() {
		// The claim goes out before the ack: the public declaration that
		// makes the covered-set gate able to count this node precedes
		// the addressed promise to the one subscriber who asked. Both
		// are best-effort emissions (unsigned-only when no signer is
		// wired, retried by the queue when no relay answers), and the
		// matcher record above is already durable — a lost emission
		// costs the subscriber one renegotiation window, never a stuck
		// state.
		if newlyClaimed {
			if onChange != nil {
				onChange()
			}
			if signed, ok := f.signEmit(ForwarderClaim{
				SubjectType: subject.Type,
				SubjectID:   subject.ID,
			}.ToNote(f.self)); ok && f.queue != nil {
				// Both enqueues run on this one goroutine, so the claim's
				// publish attempt precedes the ack's — the same hand this
				// goroutine was spawned for, never two racing ones.
				f.queue.Enqueue(signed)
			}
		}
		if signed, ok := f.signEmit(SubscriptionAck{
			SubjectType: subject.Type,
			SubjectID:   subject.ID,
			Subscriber:  want.From,
		}.ToNote(f.self)); ok && f.queue != nil {
			f.queue.Enqueue(signed)
		}
	}()
}

// noticeWantSubject extracts the single notice-subscription subject a
// want names, rejecting everything the matcher must not treat as one
// ask: non-notice wants, retractions, and wants whose subject is
// ambiguous (several values, or two dimensions at once).
func noticeWantSubject(w WantList) (NoticeSubject, bool) {
	if w.Retracted || len(w.Kinds) != 1 || w.Kinds[0] != KindPostNotice {
		return NoticeSubject{}, false
	}
	switch {
	case len(w.Authors) == 1 && w.Authors[0] != "" && len(w.Tags) == 0 && len(w.RefEvents) == 0:
		return NoticeSubject{Type: ClaimSubjectAuthor, ID: w.Authors[0]}, true
	case len(w.Tags) == 1 && w.Tags[0] != "" && len(w.Authors) == 0 && len(w.RefEvents) == 0:
		return NoticeSubject{Type: ClaimSubjectTag, ID: w.Tags[0]}, true
	case len(w.RefEvents) == 1 && w.RefEvents[0] != "" && len(w.Authors) == 0 && len(w.Tags) == 0:
		return NoticeSubject{Type: ClaimSubjectThread, ID: w.RefEvents[0]}, true
	default:
		return NoticeSubject{}, false
	}
}

// OnPost folds one pump-delivered note into notice emission: a post or
// comment whose author, topic tags, or thread root matches a LIVE claim
// announces itself as a replaceable-latest PostNotice — one
// edition per (this forwarder, author), so a burst of posts by the same
// author collapses into the last one at every relay that holds the
// d-tag. The notice carries a pointer, never content; its subject
// coordinates (author, tags, thread root) are what a subscriber's want
// matches, which is why they ride the wire as tags and not only in the
// payload.
//
// The gate is the live claim set, not the claimable snapshot (ticket
// 12): under the observed-authors claim source a forwarder's capability
// set holds every author its serve-read firehose observed, and
// announcing notices for subjects nobody subscribed to would spend the
// emission tier unasked. A claim exists exactly when a subscriber's want
// drew it — the commitment "this node forwards this subject" — and the
// claim is recorded synchronously at want observation, so a post
// arriving between "want observed" and "claim published" still emits.
// Posts by this node itself are
// skipped — the author needs no notice about their own post.
func (f *NoticeForwarder) OnPost(note Note) {
	if f == nil || note.ID == "" {
		return
	}
	author := note.Author.Node.Pubkey
	if author == "" || author == f.self.Node.Pubkey {
		return
	}
	root := noticeThreadRoot(note)

	f.mu.Lock()
	matched := f.liveMatchedSubjectsLocked(author, note.Tags, root)
	f.mu.Unlock()
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		log.Printf("notice-trace: onpost self=%.8s author=%.8s kind=%d matched=%d claims=%d",
			f.self.Node.Pubkey[:8], author[:8], note.Kind, len(matched), len(f.claims))
	}
	if len(matched) == 0 {
		return // no live claim names this note's subjects: capability is not commitment
	}
	notice := PostNotice{
		Author:      author,
		PostID:      note.ID,
		NoteKind:    note.Kind,
		Tags:        clipStrings(note.Tags, BudgetNoticeTags),
		RootID:      root,
		PublishedAt: note.Timestamp,
	}
	if signed, ok := f.signEmit(notice.ToNote(f.self)); ok {
		f.emitAsync(signed)
	}
}

// liveMatchedSubjectsLocked returns the live-claim subject keys the note
// names — its author's claim, any claimed topic tag, its claimed thread
// root. Callers hold the write lock.
func (f *NoticeForwarder) liveMatchedSubjectsLocked(author string, tags []string, root string) []string {
	var out []string
	authorKey := (NoticeSubject{Type: ClaimSubjectAuthor, ID: author}).Key()
	if _, claimed := f.claims[authorKey]; claimed {
		out = append(out, authorKey)
	}
	for _, tag := range tags {
		key := (NoticeSubject{Type: ClaimSubjectTag, ID: tag}).Key()
		if _, claimed := f.claims[key]; claimed {
			out = append(out, key)
		}
	}
	if root != "" {
		key := (NoticeSubject{Type: ClaimSubjectThread, ID: root}).Key()
		if _, claimed := f.claims[key]; claimed {
			out = append(out, key)
		}
	}
	return out
}

// noticeThreadRoot resolves the thread root a note replies into, for the
// notice's RootID reference. Notes that already carry a ReplyTo (the
// modules' stored shapes) answer from it; wire-observed notes do not —
// NoteFromEvent never reads e tags — so the root is derived from the
// event's own tags, walked exactly as the ingest paths walk them:
// kind 1111's E tag names the root (last occurrence wins, NIP-22's
// multi-context allowance, WithThreadRefs' rule), and kind 1's NIP-10
// root marker wins, with a lone unmarked e tag counting as both parent
// and root. Anything ambiguous is answered with "no root" rather than a
// guess: a notice that names no thread matches no thread want, which is
// the honest failure.
func noticeThreadRoot(n Note) string {
	if n.ReplyTo != nil {
		if n.ReplyTo.Root != "" {
			return n.ReplyTo.Root
		}
		return ""
	}
	switch n.Kind {
	case KindComment:
		var root string
		for _, tag := range n.ExtraTags {
			if len(tag) >= 2 && tag[0] == "E" && tag[1] != "" {
				root = tag[1]
			}
		}
		return root
	case KindTextNote:
		var root string
		var unmarked []string
		for _, tag := range n.ExtraTags {
			if len(tag) < 2 || tag[0] != "e" || tag[1] == "" {
				continue
			}
			marker := ""
			if len(tag) >= 4 {
				marker = tag[3]
			} else if len(tag) == 3 {
				marker = tag[2]
			}
			switch marker {
			case "root":
				root = tag[1] // last root-marked tag wins, same rule as the E walk
			case "":
				unmarked = append(unmarked, tag[1])
			}
		}
		if root == "" && len(unmarked) == 1 {
			return unmarked[0] // a single-parent reply replies into that parent's thread
		}
		return root
	default:
		return ""
	}
}

// matcherEntriesLocked counts the matcher's total subscriber entries.
// Callers hold the write lock.
func (f *NoticeForwarder) matcherEntriesLocked() int {
	total := 0
	for _, bySub := range f.matcher {
		total += len(bySub)
	}
	return total
}

// signEmit routes one outgoing note through SignNote; the ok semantics
// are Backfill's (nil Signer = unsigned pass-through that dies at the
// dialer, failed signature = dropped with a log).
func (f *NoticeForwarder) signEmit(note Note) (Note, bool) {
	if f.Signer == nil {
		return note, true
	}
	signed, err := SignNote(f.Signer, note)
	if err != nil {
		log.Printf("network: notice forwarder: %v", err)
		return Note{}, false
	}
	return signed, true
}

// emitAsync hands a signed note to the delivery queue off the caller's
// goroutine — the follow.publishEditionAsync rule: an Enqueue whose
// publish hangs on an unreachable relay must never sit inside the
// subscriber's ingest loop or a module handler.
func (f *NoticeForwarder) emitAsync(note Note) {
	if f.queue == nil {
		return
	}
	go f.queue.Enqueue(note)
}

// ForwarderPresenceAt reports when a pubkey's presence edition was last
// recorded in the view — the subscriber-side read the ack freshness
// borrows (post-notice forwarding ticket 05). An ack is the claimant's
// "I will forward" promise, and like every promise in the family it
// stays credible while the claimant keeps proving it is alive: the
// freshness check on Backfill's designated set takes max(ack time,
// presence time) against PresenceFreshnessWindow, so a claimant whose
// presence keeps flowing never needs to re-ack, and one that goes quiet
// ages out of the designated set with its claims. Absent or
// already-pruned presence reads (zero, false).
//
// It lives beside the covered-set state rather than inside
// notice_coverage.go's file only as a placement fact: the state is the
// same forwarderPresence map that gate reads, and this is the one
// read-only accessor the negotiation loop's subscriber half needs on it.
func (v *NetworkView) ForwarderPresenceAt(pubkey string) (time.Time, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	p, ok := v.forwarderPresence[pubkey]
	if !ok {
		return time.Time{}, false
	}
	return p.at, true
}
