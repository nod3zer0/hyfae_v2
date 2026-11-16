package network

import (
	"sync"
	"time"
)

// Subscriber is a BackgroundService that holds a caller's standing subscriptions
// — "these tags", "this user" — as live streams, and folds what arrives on them
// back into the network's own bookkeeping. It is the managed counterpart to the
// raw ConnectionManager.Subscribe, where "managed" means everything it does to the
// events, not that it keeps the sockets up.
//
// What it adds above a raw Subscribe: one fan-in queue with a Drain() pull API
// across several subscriptions, dedup, the mirror and fulfiller routing, and — the
// part nothing else does — the ingest below, which is why the pump does not simply
// replace it.
//
// What it has never done, for the record: re-establish anything when a relay drops
// or rotates. This comment said it did for a long time; nothing did. A dropped
// socket is now answered one layer down, where the drop is actually visible
// (streamFromRelay, subscription_liveness.go), and a plan that has gone stale is
// still answered by the caller subscribing again — the ingestion pump has
// pin/follow/convergence triggers for exactly that, and a Subscriber caller has
// whatever trigger it uses to change its tags.
//
// Every note it observes is folded back into NetworkView: its tags are recorded
// against the relay it arrived on (building the tag-activity map that drives
// topical relay selection), and relay-coordination events (congestion /
// migration) are ingested — trust-gated inside the view — so peer signals shape
// future relay choices.
type Subscriber struct {
	conn *ConnectionManager
	view *NetworkView

	// mirror, when set, is offered every observed content note so trusted ones can
	// be amplified to other relays. Optional.
	mirror *Mirror

	// store, when set, retains every observed content note whole (merging its
	// provenance across relays) so it can later be republished verbatim. Shared
	// with mirror, which reads the stored original when amplifying. Optional.
	store *NoteStore

	// fulfiller, when set, is handed the request and coordination events this client
	// observes, so it can answer peers' historical content requests. Optional.
	fulfiller *Fulfiller

	// requester, when set, is handed the discovery/negotiation responses to our own
	// requests (Have, FetchReject), so the two-phase requester can advance. Optional.
	requester Requester

	// incoming funnels notes from every active subscription's goroutine into the
	// single Loop, so ingest is serialised without locking the whole view.
	incoming chan Note

	mu   sync.Mutex
	subs []*Subscription
	// watermarks is the latest event timestamp observed on each live
	// subscription — this package's only per-subscription equivalent of
	// streamFromRelay's per-leg watermark (which is a goroutine-local
	// variable, not exposed). RebalanceReads reads it to seed a redirect's
	// Since the restandSince way, so moving a subscription to a better
	// relay costs no backlog refetch. Entries are removed when their
	// subscription is cancelled or replaced, so this cannot outlive what
	// it describes.
	watermarks map[*Subscription]time.Time
	// queue holds notes confirmed for delivery to the caller.
	queue []Note
	// seen deduplicates notes arriving from multiple relays.
	seen map[string]struct{}

	done chan struct{}
}

// NewSubscriber creates a Subscriber that runs against conn.
func NewSubscriber(conn *ConnectionManager) *Subscriber {
	return &Subscriber{
		conn:       conn,
		view:       conn.view,
		incoming:   make(chan Note),
		watermarks: make(map[*Subscription]time.Time),
		seen:       make(map[string]struct{}),
		done:       make(chan struct{}),
	}
}

// SetMirror attaches an amplifier that observed content notes are offered to, so
// trusted ones are copied to relays lacking them. Pass nil to disable.
func (s *Subscriber) SetMirror(m *Mirror) {
	s.mirror = m
}

// SetStore attaches the note store, populated from every observed content note,
// so notes can later be republished verbatim. Share the same store with the
// Mirror (via Mirror.SetStore) so amplification copies the stored original. Pass
// nil to disable storing.
func (s *Subscriber) SetStore(store *NoteStore) {
	s.store = store
}

// SetFulfiller attaches the responder that answers peers' content requests. Once
// set, observed request and coordination events are routed to it. Pass nil to stop
// serving requests.
func (s *Subscriber) SetFulfiller(f *Fulfiller) {
	s.fulfiller = f
}

// Requester is the two-phase requester side that our own outbound requests get
// their responses routed to: Have answers (kind 21003) accumulate the ids peers
// hold, FetchReject answers (kind 21005) drive transport re-negotiation,
// FulfillmentMarkers (kind 21001) name who is answering our outstanding fetch
// handles — the contribution ledger's requester-side attribution
// (main-functions ticket 05) — and Referrals (kind 21007) supply the relay to
// ask next when nobody had the bytes (relays-as-trackers ticket 02). Backfill
// implements it. Kept as an interface so the Subscriber does not depend on
// Backfill concretely.
type Requester interface {
	RecordHave(Note)
	RecordReject(Note)
	RecordMarker(Note)
	RecordReferral(Note)
	// RecordFollowObserved folds a peer's kind-30009 report into the
	// follow-observed comparison (network-pooling ticket 08): stamps the
	// peer holds ahead of ours become author-shaped gap wants.
	RecordFollowObserved(Note)
	// HasReconciliation reports whether a reconciliation handle is this
	// node's own outstanding session (network-pooling ticket 09) — the
	// routing test the frame case uses to pick requester over responder.
	HasReconciliation(handle string) bool
	// RecordReconciliationFrame folds one claimant frame into that
	// session: the next round, or the done marker with the difference.
	RecordReconciliationFrame(Note)
}

// SetRequester attaches the requester that observed discovery/negotiation
// responses are routed to. Pass nil to stop tracking responses.
func (s *Subscriber) SetRequester(r Requester) {
	s.requester = r
}

// Subscribe registers filter as a standing subscription and returns its live
// handle. Notes matching it are forwarded into Loop for ingest; the subscription
// is kept alive until Cancel (or Stop).
func (s *Subscriber) Subscribe(filter Filter) (*Subscription, error) {
	sub, err := s.conn.Subscribe(filter)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.subs = append(s.subs, sub)
	s.mu.Unlock()

	go s.forward(sub)
	return sub, nil
}

// forward pumps a subscription's notes into the shared incoming channel until the
// subscription closes or the Subscriber stops. It also advances sub's watermark
// (RebalanceReads' Since source on redirect) as notes arrive — the one place
// every note on this subscription is guaranteed to pass through with sub still
// known.
func (s *Subscriber) forward(sub *Subscription) {
	for {
		select {
		case n, alive := <-sub.Notes:
			if !alive {
				return
			}
			s.recordWatermark(sub, n.Timestamp)
			select {
			case s.incoming <- n:
			case <-s.done:
				return
			}
		case <-s.done:
			return
		}
	}
}

// recordWatermark advances sub's latest-seen timestamp, never backwards —
// notes can arrive out of order across a subscription's relay legs.
func (s *Subscriber) recordWatermark(sub *Subscription, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.After(s.watermarks[sub]) {
		s.watermarks[sub] = t
	}
}

// Cancel removes a standing subscription and releases its relay resources.
func (s *Subscriber) Cancel(sub *Subscription) {
	sub.Cancel()
	s.mu.Lock()
	for i, existing := range s.subs {
		if existing == sub {
			s.subs = append(s.subs[:i], s.subs[i+1:]...)
			break
		}
	}
	delete(s.watermarks, sub)
	s.mu.Unlock()
}

// RebalanceReads implements ReadRebalancer: Healer calls this once it has
// already decided congested has a genuinely better alternative (for its own
// publish-migration purposes) — this is the read-subscription side of that
// same decision, not a second congestion judgment. Every live subscription
// currently running on congested is offered a redirect; each one decides for
// itself whether re-planning its own filter actually finds somewhere better
// to go (relays-as-trackers ticket 20, fixing ticket 11).
func (s *Subscriber) RebalanceReads(congested, alternative Relay) {
	s.mu.Lock()
	var affected []*Subscription
	for _, sub := range s.subs {
		if containsStr(sub.Relays, congested.ID) {
			affected = append(affected, sub)
		}
	}
	s.mu.Unlock()

	for _, sub := range affected {
		s.redirectSubscription(sub, congested.ID)
	}
}

// redirectSubscription moves sub off relayID, but only if re-planning its own
// filter — through the same congestion-aware ranking every plan already goes
// through (CongestionPenalty, applied by rankEndpoints regardless of caller)
// — actually excludes relayID. A filter whose only real source is the
// congested relay is left exactly where it is: tearing it down would trade
// "slow" for "nothing", the ticket's own "only act when a materially better
// alternative exists" rule applied per-filter rather than assumed from
// Healer's single alternative pick.
//
// The redirect is "new subscription first, cancel old second": a brief
// overlap where both are live is harmless (Subscriber.ingest already
// deduplicates by note id across relays) and strictly safer than a gap where
// neither is.
func (s *Subscriber) redirectSubscription(sub *Subscription, relayID string) {
	plan := s.conn.readPlan(sub.Filter)
	for _, ep := range plan {
		if ep.Relay.ID == relayID {
			return
		}
	}

	s.mu.Lock()
	watermark := s.watermarks[sub]
	s.mu.Unlock()

	f := sub.Filter
	f.Since = s.conn.restandSince(watermark)
	next, err := s.conn.Subscribe(f)
	if err != nil {
		// Leave the old (congested but live) subscription running rather
		// than losing coverage on a failed redirect.
		return
	}

	s.mu.Lock()
	for i, existing := range s.subs {
		if existing == sub {
			s.subs = append(s.subs[:i], s.subs[i+1:]...)
			break
		}
	}
	s.subs = append(s.subs, next)
	s.watermarks[next] = watermark
	delete(s.watermarks, sub)
	s.mu.Unlock()

	go s.forward(next)
	sub.Cancel()
}

// Start launches Loop in the background.
func (s *Subscriber) Start() error {
	go s.Loop()
	return nil
}

// Loop drains notes from active subscriptions and ingests each one. Runs until
// Stop.
func (s *Subscriber) Loop() {
	for {
		select {
		case <-s.done:
			return
		case n := <-s.incoming:
			s.ingest(n)
		}
	}
}

// ingest folds one observed note into the view and, unless it is a coordination
// event, promotes it to the delivery queue (deduplicated).
func (s *Subscriber) ingest(n Note) {
	// Record where each of the note's tags was seen, feeding tag-activity routing.
	for _, tag := range n.Tags {
		for _, relayID := range n.SeenOn {
			s.view.RecordTagActivity(tag, relayID)
		}
	}
	// Follow-observed stamps (network-pooling ticket 08): the newest note
	// timestamp seen from each followed author — bounded by the tracked set
	// (TrackFollows seeds exactly the follow graph), so this call is a
	// no-op map miss for strangers however many of their notes stream past.
	s.view.RecordFollowObserved(n.Author.Node.Pubkey, n.Timestamp)

	// Coordination events shape relay choices rather than reaching the caller.
	switch n.Kind {
	case KindRelayCongestion:
		if notice, ok := ParseCongestion(n); ok {
			s.view.RecordCongestion(notice)
		}
		return
	case KindRelayMigration:
		if m, ok := ParseMigration(n); ok {
			s.view.RecordMigration(m)
		}
		return
	case KindWantList:
		// A peer is asking who holds content (phase A); let the Fulfiller answer
		// with the ids it holds.
		if s.fulfiller != nil {
			s.fulfiller.OfferDiscovery(n)
		}
		return
	case KindHave:
		// A discovery response: it feeds the responder's delta-suppression and the
		// requester's set of ids to fetch.
		if s.fulfiller != nil {
			s.fulfiller.RecordHave(n)
		}
		if s.requester != nil {
			s.requester.RecordHave(n)
		}
		return
	case KindReferral:
		// A discovery answer of the "I don't hold it, but look here" kind
		// (relays-as-trackers ticket 02): only our own requester consumes it.
		// Deliberately not stored and not offered to the Mirror — a hint is a
		// lead for the node that asked for it, and re-gossiping one is how a
		// directory turns into an echo. Dying with the listener is this plane's
		// loop guard, and why the kind carries no hop count.
		if s.requester != nil {
			s.requester.RecordReferral(n)
		}
		return
	case KindFetchRequest:
		// A peer is asking for specific ids over a transport (phase B); let the
		// Fulfiller deliver them or reject with an alternative.
		if s.fulfiller != nil {
			s.fulfiller.OfferFetch(n)
		}
		return
	case KindFulfillmentMarker:
		// A peer is (or is about to be) delivering a fetch; count it for the cap,
		// and let our own requester attribute the serving (ticket 05's ledger).
		if s.fulfiller != nil {
			s.fulfiller.RecordMarker(n)
		}
		if s.requester != nil {
			s.requester.RecordMarker(n)
		}
		return
	case KindFetchReject:
		// A responder can't carry our transport: it feeds the responder's reject
		// dedup and the requester's transport re-negotiation.
		if s.fulfiller != nil {
			s.fulfiller.RecordReject(n)
		}
		if s.requester != nil {
			s.requester.RecordReject(n)
		}
		return
	case KindFollowObserved:
		// A peer's follow-observed report (network-pooling ticket 08): the
		// observer-side gap signal. The requester compares our stamps with
		// the peer's and author-shaped wants close any gap the comparison
		// found — the ordinary two-phase path, never a new mechanism. A
		// report is never mirrored or re-gossiped (the coordination rule).
		if s.requester != nil {
			s.requester.RecordFollowObserved(n)
		}
		return
	case KindReconciliation:
		// A reconciliation frame (network-pooling ticket 09): frames for
		// handles this node opened feed the requester half; every other
		// frame is offered to the fulfiller — the responder half, where a
		// broadcast open any capable holder may answer becomes a session
		// and the requester's claimant lock keeps later frames pairwise.
		if f, ok := ParseReconciliationFrame(n); ok {
			if s.requester != nil && s.requester.HasReconciliation(f.Handle) {
				s.requester.RecordReconciliationFrame(n)
			} else if s.fulfiller != nil {
				s.fulfiller.OfferReconciliation(n)
			}
		}
		return
	case KindRelayVerdict:
		// A peer's relay verdict (network-pooling ticket 04): dead or
		// wiped, one-hop and trust-gated inside the view, activated by K=2
		// agreement — never mirrored, never re-gossiped (the coordination
		// rule).
		if verdict, ok := ParseRelayVerdict(n); ok {
			s.view.RecordRelayVerdict(verdict)
		}
		return
	}

	// Retain the whole note (merging provenance across relays) before offering it,
	// so the mirror can copy the stored original verbatim with its full SeenOn set.
	if s.store != nil {
		s.store.Put(n)
	}

	// Content note: offer it for amplification (Mirror trust-gates and dedups).
	if s.mirror != nil {
		s.mirror.Offer(n)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if n.ID != "" {
		if _, dup := s.seen[n.ID]; dup {
			return
		}
		s.seen[n.ID] = struct{}{}
	}
	s.queue = append(s.queue, n)
}

// Drain returns the notes confirmed for delivery since the last call and clears
// the queue.
func (s *Subscriber) Drain() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.queue
	s.queue = nil
	return out
}

// Stop signals Loop to exit and cancels all active subscriptions.
func (s *Subscriber) Stop() error {
	close(s.done)
	s.mu.Lock()
	subs := s.subs
	s.subs = nil
	s.mu.Unlock()
	for _, sub := range subs {
		sub.Cancel()
	}
	return nil
}
