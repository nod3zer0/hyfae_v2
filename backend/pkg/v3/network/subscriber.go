package network

import (
	"log"
	"os"
	"sync"
	"sync/atomic"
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
// subscriberIncomingBuffer bounds the Subscriber's incoming channel — the
// funnel between every active subscription's delivery goroutine and the
// single ingest Loop. Sized to absorb a REQ replay burst (the leg's own
// drop-oldest buffer is the same size) so replayed coordination events —
// subscription acks among them — survive the handoff instead of being
// dropped by the leg's overflow while the ingest loop drains.
const subscriberIncomingBuffer = 256

// Every note it observes is folded back into NetworkView: its tags are recorded
// against the relay it arrived on (building the tag-activity map that drives
// topical relay selection), and relay-coordination events (congestion /
// migration) are ingested — trust-gated inside the view — so peer signals shape
// future relay choices.
type Subscriber struct {
	conn *ConnectionManager
	view *NetworkView

	// self is this node's own pubkey, set by SetSelf at composition.
	// The want ingest uses it to drop self-echoed editions: the
	// coordination REQ replays the hub's archive, and the node's own
	// wants ride that replay back - reacting to them means answering
	// one's own name searches (the live-app report).
	self string

	// store, when set, retains every observed content note whole (merging its
	// provenance across relays) so it can later be republished verbatim. Shared
	// with mirror, which reads the stored original when amplifying. Optional.
	store *NoteStore

	// fulfiller, when set, is handed the request and coordination events this client
	// observes, so it can answer peers' historical content requests. Optional.
	fulfiller *Fulfiller

	// requester, when set, is handed discovery/negotiation responses to our own
	// requests (Have, FetchReject), so the two-phase requester can advance. Optional.
	requester Requester
	// ackHandler, when set, is handed forwarders' subscription acks
	// (post-notice forwarding family): the evidence a forwarder picked up
	// one of our subscription wants, feeding the subscriber-local replan.
	// Optional — a node that never subscribes through notices never sets
	// it. Addressing (only the subscriber the ack names) and emission
	// gating are the handler's business.
	ackHandler SubscriptionAckHandler

	// wantObserver, when set, is offered every observed peer want
	// alongside the fulfiller (post-notice forwarding family): the
	// forwarder matcher discovers wants on this same path instead of a
	// REQ of its own. Optional; nil observes nothing.
	wantObserver NoticeWantObserver

	// incoming funnels notes from every active subscription's goroutine into the
	// single Loop, so ingest is serialised without locking the whole view.
	// Bounded (the send blocks when full): an unbuffered channel made every
	// subscription's delivery goroutine wait on the ingest loop's next round
	// trip, and under a replay burst that backpressure propagated to the
	// leg's bounded drop-oldest buffer — replayed coordination events (acks
	// among them) were dropped before the ingest ever saw them,
	// nondeterministically. 256 slots absorb a REQ replay burst while the
	// loop drains at its own pace.
	incoming chan Note
	// replaySeenMux guards replaySeen, the funnel-level replay dedup:
	// coordination REQ re-stands replay the same stored editions over and
	// over, and a per-subscription map resets on every re-stand — the
	// flood returned with each replan. Persistent across re-stands, so
	// one re-stand's replay of an edition already delivered suppresses
	// every later replay of it too. Separate from the ingest-side seen
	// map (the content queue's multi-relay dedup): the funnel and the
	// ingest run on different goroutines and different concerns.
	replaySeenMux sync.Mutex
	replaySeen    map[string]struct{}

	// funnelCounters diagnose the pump chain stage by stage: wsIn is the
	// count of notes the forward goroutine pulled off a subscription
	// (before dedup), deduped counts what survived replaySeen, enqueued
	// counts what made it into the incoming channel. The WS counters
	// (WSReadStats) sit one stage earlier; the ingest trace sits one
	// stage later. The stage whose count collapses is the loss point.
	funnelWSIn     atomic.Int64
	funnelDeduped  atomic.Int64
	funnelEnqueued atomic.Int64
	mu             sync.Mutex
	subs           []*Subscription
	// subFilters remembers the filter each live subscription stood with, so
	// ReplanCoordination can recognise its own legs and re-stand them
	// without the composition root having to keep a handle. Entries are
	// removed when the subscription is cancelled.
	subFilters map[*Subscription]Filter
	// pendingCoordination is a coordination filter whose initial dial failed
	// before a subscription handle existed. ReplanCoordination retries it;
	// without this, a transient startup outage leaves the node deaf forever.
	pendingCoordination *Filter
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
	// seen deduplicates notes arriving from multiple relays. Bounded: it
	// exists to bridge multi-relay fan-in bursts, not to remember history
	// — the store is the durable dedup (event upserts are idempotent by
	// ID), so the oldest IDs drop FIFO once the set passes maxSeen; the
	// cost is one possible duplicate delivery of an aged-out note a
	// second relay re-offers later.
	seen      map[string]struct{}
	seenOrder []string

	done chan struct{}
}

// maxSeen bounds the subscriber's fan-in dedup set (see the seen field's
// comment): 100k event IDs is a generous multi-relay burst window at a
// few dozen bytes each, and a duplicate of anything older costs one
// idempotent store upsert.
const maxSeen = 100_000

// NewSubscriber creates a Subscriber that runs against conn.
func NewSubscriber(conn *ConnectionManager) *Subscriber {
	return &Subscriber{
		conn:       conn,
		view:       conn.view,
		incoming:   make(chan Note, subscriberIncomingBuffer),
		watermarks: make(map[*Subscription]time.Time),
		subFilters: make(map[*Subscription]Filter),
		seen:       make(map[string]struct{}),
		done:       make(chan struct{}),
	}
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
// (main-functions ticket 05). Backfill implements it. Kept as an interface so
// the Subscriber does not depend on Backfill concretely.
type Requester interface {
	RecordHave(Note)
	RecordReject(Note)
	RecordMarker(Note)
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

// SubscriptionAckHandler receives forwarders' subscription acks (post-notice
// forwarding family). Split as an interface so the negotiation state that
// consumes them (Backfill-side ledger) can evolve without the Subscriber
// depending on it concretely, the same split Requester uses.
type SubscriptionAckHandler interface {
	RecordSubscriptionAck(note Note, ack SubscriptionAck)
}

// SetSubscriptionAckHandler registers the handler forwarders' subscription
// acks are routed to. Pass nil to stop tracking acks.
// SetSelf records this node's own pubkey so the want ingest can drop
// self-echoed editions before they reach the fulfiller or the want
// observer. Composition time, like the other installers.
func (s *Subscriber) SetSelf(pubkey string) {
	s.mu.Lock()
	s.self = pubkey
	s.mu.Unlock()
}

func (s *Subscriber) SetSubscriptionAckHandler(h SubscriptionAckHandler) {
	s.ackHandler = h
}

// NoticeWantObserver observes peers' subscription wants on the same path
// that already feeds the Fulfiller's discovery half (post-notice
// forwarding ticket 05): the forwarder matcher needs no wire of its own,
// only a look at what every peer's kind:30008 already says. Split as an
// interface so the matcher can evolve without the Subscriber depending on
// it concretely — the same split Fulfiller and Requester use. The want
// arrives parsed; the observer decides what is notice-shaped about it.
type NoticeWantObserver interface {
	ObserveNoticeWant(want WantList)
}

// SetNoticeWantObserver registers the matcher peers' wants are offered to
// alongside the Fulfiller. Pass nil to observe nothing. The observer is
// called on the ingest path — its work must stay cheap (the forwarder's
// emissions hand off to the delivery queue off-path), the same posture
// every ingest-time hook here keeps.
func (s *Subscriber) SetNoticeWantObserver(o NoticeWantObserver) {
	s.wantObserver = o
}

// Subscribe registers filter as a standing subscription and returns its live
// handle. Notes matching it are forwarded into Loop for ingest; the subscription
// is kept alive until Cancel (or Stop).
func (s *Subscriber) Subscribe(filter Filter) (*Subscription, error) {
	return s.subscribe(filter, true)
}

// subscribe registers one standing subscription. Replacement subscriptions use
// trackPending=false: their predecessor remains live on failure, so queuing a
// second pending retry would duplicate the next replan instead of recovering a
// missing leg.
func (s *Subscriber) subscribe(filter Filter, trackPending bool) (*Subscription, error) {
	sub, err := s.conn.Subscribe(filter)
	if err != nil {
		if trackPending && coordinationOnlyKinds(filter.Kinds) {
			s.mu.Lock()
			s.pendingCoordination = &filter
			s.mu.Unlock()
		}
		return nil, err
	}
	s.mu.Lock()
	if coordinationOnlyKinds(filter.Kinds) {
		s.pendingCoordination = nil
	}
	s.subs = append(s.subs, sub)
	s.subFilters[sub] = filter
	s.mu.Unlock()

	go s.forward(sub)
	return sub, nil
}

// ReplanCoordination tears down and re-stands every coordination-shaped
// subscription this Subscriber holds — the post-notice forwarding
// reception leg's own convergence hook. The coordination REQ's plan reads
// the node's NIP-65 inbox list, and that list GROWS after boot (a
// forwarder's served hubs are relay-added mid-session); without a
// re-stand the leg keeps its boot-time endpoints and a want published
// onto a hub the inbox gained since never reaches the forwarder that
// could serve it. The composition root wires this to the relay module's
// pins-changed signal.
//
// The re-stand is an INCREMENTAL catch-up, not an archive replay: each
// re-stand carries Since = the leg's watermark (the last event actually
// handed to this Subscriber), so the hub replays only what came after
// it. A full-archive replay re-floods the leg's bounded buffer every
// cycle — at boot the coordination archive outgrew the buffer, and each
// replay's burst evicted the previous cycle's undelivered band before
// the pump could drain it, so the newest coordination facts (the acks
// planted latest) stayed perpetually undelivered. The dropped band sits
// AFTER the watermark by construction (drop-oldest evicts the oldest
// unread, which are newer than the last read), so the watermark-resumed
// replay recovers exactly what was lost and nothing else. A sub with no
// watermark yet (the boot stand) replays the full archive once, which
// is the bootstrap.
func (s *Subscriber) ReplanCoordination() {
	s.mu.Lock()
	pending := s.pendingCoordination
	if pending != nil {
		// Take the slot before attempting: the retry's own subscribe
		// re-queues it on failure, and a success must leave the slot
		// cleared — a slot left set across a successful stand makes the
		// next replan queue a second stand for a leg that is already
		// live (two REQs, doubled delivery), and a slot left set after a
		// failure it also caused swallows the next real failure's queue.
		s.pendingCoordination = nil
	}
	s.mu.Unlock()
	if pending != nil {
		if _, err := s.subscribe(*pending, true); err != nil {
			log.Printf("network: subscriber: coordination retry: %v", err)
		}
	}

	s.mu.Lock()
	var replan []*Subscription
	var since time.Time
	for _, sub := range s.subs {
		if f, ok := s.subFilters[sub]; ok && coordinationOnlyKinds(f.Kinds) {
			replan = append(replan, sub)
			if wm := s.watermarks[sub]; wm.After(since) {
				since = wm
			}
		}
	}
	s.mu.Unlock()
	for _, sub := range replan {
		f := CoordinationFilter()
		if !since.IsZero() {
			f.Since = since
		}
		// Stand the replacement before cancelling its predecessor. Have and
		// other ephemeral events cannot be replayed from a watermark, so the
		// old cancel-first order lost anything published between the two calls.
		// Overlapping delivery is safe: forward's replaySeen dedups the band.
		if _, err := s.subscribe(f, false); err != nil {
			log.Printf("network: subscriber: coordination replan: %v", err)
			continue
		}
		s.Cancel(sub)
	}
}

// forward pumps a subscription's notes into the shared incoming channel until the
// subscription closes or the Subscriber stops. It also advances sub's watermark
// (RebalanceReads' Since source on redirect) as notes arrive — the one place
// every note on this subscription is guaranteed to pass through with sub still
//
// The dedup map guards the funnel: a coordination REQ's re-stands replay
// the same stored editions over and over (every replan re-queries the
// archive), and an unbounded replays stream floods the incoming channel
// — at the shrunk cadences one sender's ack family alone replayed 3137
// times in one run, evicting other senders' acks from the leg's bounded
// drop-oldest buffer upstream. Ingest is idempotent per handler, but the
// WIRE cost of the flood is not: dedup at the funnel, bounded like the
// pump's own dedup (a re-seen note after a reset re-delivers harmlessly).
func (s *Subscriber) forward(sub *Subscription) {
	for {
		select {
		case n, alive := <-sub.Notes:
			if !alive {
				return
			}
			s.recordWatermark(sub, n.Timestamp)
			s.funnelWSIn.Add(1)
			if n.ID != "" {
				// Check first; mark only after the handoff below succeeds.
				// Marking at read time would brand an event held-and-lost
				// on cancellation as delivered — the same
				// mark-before-dispatch shape the leg dedup had.
				s.replaySeenMux.Lock()
				if s.replaySeen == nil {
					s.replaySeen = make(map[string]struct{}, 256)
				}
				_, dup := s.replaySeen[n.ID]
				s.replaySeenMux.Unlock()
				if dup {
					continue
				}
			}
			s.funnelDeduped.Add(1)
			select {
			case s.incoming <- n:
				s.funnelEnqueued.Add(1)
				if n.ID != "" {
					s.replaySeenMux.Lock()
					if len(s.replaySeen) > 4096 {
						s.replaySeen = make(map[string]struct{}, 256)
					}
					s.replaySeen[n.ID] = struct{}{}
					s.replaySeenMux.Unlock()
				}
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
	if CoordinationReplanCadence > 0 {
		go s.replanTicker()
	}
	return nil
}

// replanTicker re-stands the coordination-only REQs on
// CoordinationReplanCadence. The coordination REQ carries no Since, so a
// re-stand replays the hub's whole archive; the funnel dedup suppresses
// what was already delivered and delivers exactly the band a replay-burst
// buffer eviction dropped. Without this, a coordination fact dropped at
// the leg buffer stays missing until the process restarts.
func (s *Subscriber) replanTicker() {
	tick := time.NewTicker(CoordinationReplanCadence)
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-tick.C:
			s.ReplanCoordination()
		}
	}
}

// Loop drains notes from active subscriptions and ingests each one. Runs until
// Stop.
func (s *Subscriber) Loop() {
	for {
		select {
		case <-s.done:
			return
		case n := <-s.incoming:
			start := time.Now()
			s.ingest(n)
			// The pump chain's drain rate is the Loop's per-event cost:
			// the funnel counters measured 0.3-0.7 notes/sec through the
			// whole chain, which makes some ingest call take seconds.
			// This line names them.
			if d := time.Since(start); d > 50*time.Millisecond && os.Getenv("HYFSIM_ACK_TRACE") != "" {
				log.Printf("ack-trace: slow ingest id=%.8s kind=%d took=%v", n.ID[:8], n.Kind, d)
			}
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
	s.view.RecordFollowObserved(n.Author.Node.Pubkey, n.Timestamp, n.Kind)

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
		//
		// The freshness gate: the coordination REQ replays the hub's
		// whole archive at every re-stand, so a want edition days old —
		// published by an account that has since gone offline — got
		// re-answered at every boot: acks to dead subscribers, discovery
		// queries for subjects nobody holds. Wants are republished by
		// their owners' sweeps inside WantFreshnessWindow, so an older
		// edition is a dead want: dropped before either consumer runs.
		if time.Since(n.Timestamp) > WantFreshnessWindow {
			return
		}
		if s.self != "" && n.Author.Node.Pubkey == s.self {
			return // our own want echoing back: nobody answers themselves
		}
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			subscriberWantDeliveries.Add(1)
		}
		if s.fulfiller != nil {
			s.fulfiller.OfferDiscovery(n)
		}
		// The forwarder matcher (post-notice forwarding ticket 05) rides
		// this same case: a notice-subscription want reaches it on the
		// path every peer want already takes, no REQ of its own. The want
		// is parsed once here so both consumers share the decode; the
		// observer's own filtering decides what is notice-shaped about
		// it, and its emissions hand off to the delivery queue off this
		// path.
		// The observation runs OFF the ingest loop: the forwarder's
		// capability check re-reads its claim source (up to twice per
		// refused want) and the follow/observed reads contend with the
		// module writers — the slow-ingest trace measured want ingests
		// at 250ms-1.2s, and the ingest loop is the pump chain's drain:
		// every millisecond here throttles ALL coordination delivery.
		// The observation is idempotent (the matcher declines
		// already-acked want editions), so a re-delivered edition costs
		// one no-op dispatch; follow.publishEditionAsync is the same
		// posture.
		if s.wantObserver != nil {
			if want, ok := ParseWantList(n); ok {
				go s.wantObserver.ObserveNoticeWant(want)
			}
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
	case KindFetchRequest:
		// A peer is asking for specific ids over a transport (phase B); let the
		// Fulfiller deliver them or reject with an alternative. Our own fetch
		// can echo through the same coordination REQ; answering it would claim
		// the request as served without delivering anything to its real peer.
		if s.self != "" && n.Author.Node.Pubkey == s.self {
			return
		}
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
	case KindSubscriptionAck:
		// A forwarder's acknowledgment of one of our subscription wants
		// (post-notice forwarding ticket): coverage evidence for the
		// subscriber-local replan. Never mirrored or re-gossiped (the
		// coordination rule). Only the addressed subscriber has state to
		// update, so addressing and emission gating are the handler's
		// business — an ack for someone else is dropped there, not here.
		if os.Getenv("HYFSIM_ACK_TRACE") != "" {
			ack, pok := ParseSubscriptionAck(n)
			sub8 := ""
			if len(ack.Subscriber) >= 8 {
				sub8 = ack.Subscriber[:8]
			}
			log.Printf("ack-trace: id=%.8s parsed=%v handler=%v from=%.8s addressedTo=%.8s",
				n.ID[:8], pok, s.ackHandler != nil, ack.From[:8], sub8)
		}
		if ack, ok := ParseSubscriptionAck(n); ok && s.ackHandler != nil {
			s.ackHandler.RecordSubscriptionAck(n, ack)
		}
		return
	}

	// Retain the whole note (merging provenance across relays) before offering it,
	// so the mirror can copy the stored original verbatim with its full SeenOn set.
	if s.store != nil {
		s.store.Put(n)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if n.ID != "" {
		if _, dup := s.seen[n.ID]; dup {
			return
		}
		s.seen[n.ID] = struct{}{}
		s.seenOrder = append(s.seenOrder, n.ID)
		for len(s.seenOrder) > maxSeen {
			oldest := s.seenOrder[0]
			s.seenOrder = s.seenOrder[1:]
			delete(s.seen, oldest)
		}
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

// subscriberWantDeliveries counts want editions this process's Subscribers
// delivered to the kind switch — the diagnostic counter the studies read
// against the hubs' stored-edition counts to localize reception loss.
var subscriberWantDeliveries atomic.Int64

// SubscriberWantDeliveries reads the diagnostic counter for the studies.
func SubscriberWantDeliveries() int64 { return subscriberWantDeliveries.Load() }

// FunnelReadStats reads the pump-chain diagnostic counters in order:
// (ws-stage input, post-dedup, enqueued-into-incoming). Compare with
// WSReadStats (one stage earlier) and the ingest trace (one stage later)
// to find the stage that drops replayed coordination events.
func (s *Subscriber) FunnelReadStats() (wsIn, deduped, enqueued int64) {
	return s.funnelWSIn.Load(), s.funnelDeduped.Load(), s.funnelEnqueued.Load()
}
