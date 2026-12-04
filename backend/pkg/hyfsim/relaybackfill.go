package hyfsim

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticeforward"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/noticetrust"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	v3retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/nbd-wtf/go-nostr"
)

// relaybackfill.go gives relay-mode personas the third leg of the app's
// network composition the sim used to reduce out: ADR 0015's Backfill (and
// its responder sibling, the Fulfiller), stood per persona exactly the way
// cmd/hyfae_ffi/engine.go's startBackfill stands them for the app. Without
// them the sim cannot answer the question the relay-scale runs exist to
// answer — whether a node that missed content actually heals — because the
// pump's since=now-1min cutoff makes everything older than a minute
// permanently unreachable by construction, while the app hands that
// boundary to the backfill.
//
// The store/sink layering mirrors the app's own choice. The backfill's
// ContentSource is the merged MultiSource(repobridge(store), delivery
// cache) — gap detection and held-checks see repository rows first, then
// everything this node has observed on the wire. The sink (simSink below)
// is where the sim deliberately goes stricter than the app, and one place
// it compensates for a known fidelity gap:
//
//   - The app lands fetched notes in the netNotes cache only; nothing in
//     the FFI root drains that cache into the engine, so a fetched note
//     informs serving and dedup but never reaches a module. The sim's
//     sink hands the fetched note to DeliverEvent — same entry point the
//     pump uses — so "the backfill worked" here means the module actually
//     stored the content, not merely that a cache entry appeared. This is
//     harness wiring, not an engine change: every protocol step in
//     between (gap detection, Layer-1 query, FetchRequest, Fulfiller
//     serving, relay-mediated delivery) runs unmodified.
//   - The app's pump re-reads from persisted since-marks, so a replan
//     re-feeds recently-seen events and an event the modules once refused
//     (a comment or a rating whose post row was missing — the radek FK
//     failure) lands on the retry once its parent exists. The sim pump is live-tail only,
//     so it retains what it delivered in a bounded cache (simIngest) and
//     the sink replays from that cache: when a fetched note arrives, any
//     cached note referencing it is re-delivered. Same healing, paid for
//     with a harness-side re-delivery instead of a relay re-query.
//   - The cache's retained notes carry a derived ReplyTo
//     (network.WithThreadRefs, applied on the pump path), because the wire
//     Note carries none and the comment module that would persist one drops
//     the note when its root is absent — together leaving gap detection
//     structurally blind to the hole the pump just displayed. That blindness
//     is reported as a finding, not silently measured past: see
//     network.WithThreadRefs' own comment. As of relay-robustness ticket 01
//     the keep-and-dispatch and parent-arrival replay are the same
//     network.DispatchSink the app runs (see dispatchsink.go), so these
//     gates pin production code rather than a sim dialect of it.

// simIngest is the persona's single delivery path into its engine: the
// pump's raw subscription events and the backfill sink's fetched notes
// both arrive here, so the dedup is one map and the delivery cache one
// store no matter which path carried the note.
type simIngest struct {
	eng *engine.Engine
	// view is the persona's network view, the recorder the app's pump
	// feeds for every delivered tagged note (see deliver): the want
	// planner's capable-peer routing reads the recency this keeps, and
	// without it the sim's coordination publishes stay homebound while
	// the app's cross hubs.
	view *network.NetworkView
	// cache is the sim's stand-in for the app's netNotes: every note this
	// node delivered, retained whole (FIFO, bounded — sim runs are hours
	// long and unbounded retention would pay for a fidelity feature the
	// fake wire never had). The backfill reads it as part of its
	// ContentSource, which is also what makes a wire-observed comment with
	// a missing parent gap-detectable at all: the module refused the row,
	// but the note is held here, and DetectGaps sees its dangling ref.
	cache *network.NoteStore
	// sink is the production last hop (network.DispatchSink) over this
	// persona's cache and engine — relay-robustness ticket 01 made the
	// keep-and-dispatch and the parent-arrival replay shared network
	// package code, so the green relay gates exercise the app's own
	// implementation, not a sim dialect of it.
	sink *network.DispatchSink

	// store is the persona's SQL store, read after every content-kind
	// dispatch to prove the row landed before the dedup marks the note
	// seen — sink.Keep dispatches handlers synchronously but returns no
	// error, so "dispatched" alone cannot distinguish a persisted row
	// from a handler that failed inside the engine.
	store repository.Store

	mu   sync.Mutex
	seen map[string]struct{}
}

// simIngestSeenBound is the FFI pump's dedup-map bound, kept verbatim: a
// re-seen note after a reset re-delivers harmlessly (module ingest is
// idempotent by content-derived ids).
const simIngestSeenBound = 4096

// simIngestCacheBound bounds the delivery cache. Equal to the dedup bound
// by the same reasoning the dedup bound has: it only needs to cover the
// run's recent working set, and both reset paths are loss-tolerant.
const simIngestCacheBound = 4096

func newSimIngest(eng *engine.Engine, view *network.NetworkView, store repository.Store, self string) *simIngest {
	si := &simIngest{
		eng:   eng,
		view:  view,
		store: store,
		cache: network.NewNoteStore(simIngestCacheBound),
		seen:  make(map[string]struct{}, 256),
	}
	si.sink = &network.DispatchSink{
		Store:   si.cache,
		Deliver: func(evt *nostr.Event) { eng.DeliverEvent(evt) },
	}
	return si
}

// deliver is the pump path: dedup, retain, dispatch. The tag-activity
// half mirrors the app pump's own line (cmd/hyfae_ffi engine.go): every
// delivered tagged note marks its author recently active in that tag —
// the recency the want planner's capable-peer routing reads, which is
// what lets a coordination ask travel to a peer on another hub.
func (s *simIngest) deliver(n network.Note) {
	if os.Getenv("HYFSIM_INGEST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "hyfsim-ingest-trace: deliver kind=%d id=%.8s\n", n.Kind, n.ID)
	}
	if n.ID != "" {
		s.mu.Lock()
		_, dup := s.seen[n.ID]
		s.mu.Unlock()
		if dup {
			return
		}
		// NOT marked seen yet. The mark happens after force() below:
		// the dedup's contract is "don't re-dispatch what already
		// reached the engine," and marking before dispatch broke that
		// contract the other way — a replay whose first delivery died
		// inside the engine (shutdown races, dispatch storms) was
		// skipped forever, leaving the hub's slicestore holding the
		// post while the reader's SQL row never materialized. Marking
		// after dispatch means a failed first delivery is retried on
		// the next replay, which is the correct semantics for
		// at-least-once ingestion. The race window (a concurrent
		// replay dispatching twice) is benign: engine ingest is
		// idempotent by content-derived id.
	}
	if s.view != nil && len(n.Tags) > 0 {
		for _, tag := range n.Tags {
			s.view.RecordPeerTagActivity(tag, n.Author.Node.Pubkey)
		}
	}
	s.force(network.WithThreadRefs(n))
	if n.ID != "" {
		// The dedup mark must not precede proof that the engine actually
		// landed the row. sink.Keep dispatches module handlers
		// synchronously but returns no error, so "dispatched" is not
		// "persisted": a handler that failed silently (shutdown race,
		// dispatch storm) left the row absent while the mark made every
		// later replay skip — the post was lost forever. For the content
		// kinds the proof is a store read: the post's SQL row must
		// exist. Coordination kinds stay unconditional — their handlers
		// are idempotent upserts, and a read-per-event would double the
		// ingest cost of the noisiest plane.
		mark := true
		if n.Kind == simPostKind || n.Kind == 6 || n.Kind == simReactionKind {
			if _, err := s.store.Notes().Get(context.Background(), n.ID); err != nil {
				mark = false
			}
		}
		if mark {
			s.mu.Lock()
			if len(s.seen) > simIngestSeenBound {
				s.seen = make(map[string]struct{}, 256)
			}
			s.seen[n.ID] = struct{}{}
			s.mu.Unlock()
		}
	}
}

// force skips the dedup — it is the re-delivery path (a sink Put for a
// freshly fetched note, or a replay of a note the modules refused once),
// where being unseen is exactly the point. It keeps-and-dispatches through
// the persona's DispatchSink (no replay — that is Put's job); engine
// ingest is idempotent by content-derived id, so a genuinely duplicate
// force costs one no-op insert attempt.
func (s *simIngest) force(n network.Note) {
	if os.Getenv("HYFSIM_INGEST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "hyfsim-ingest-trace: force kind=%d id=%.8s\n", n.Kind, n.ID)
	}
	s.sink.Keep(n)
}

// Forget drops one event id from the ingest dedup — the local-loss
// recovery seam (the relay-amnesia scenario's corrected finding): a
// row deleted from the store must be re-ingestable, and the seen map
// would suppress every replay of the deleted event forever. The app's
// equivalent debt is the same shape: a pump/funnel dedup entry that
// outlives its row makes local-loss recovery impossible by
// construction; a row deletion there must clear the dedup too.
func (s *simIngest) Forget(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	delete(s.seen, id)
	s.mu.Unlock()
}

// simSink is the backfill's NoteSink: it delegates to the persona's
// network.DispatchSink, which lands the fetched note and re-feeds every
// cached note that references it (the reply-to and raw-tag replay lives in
// network.ReferencesNote). DeliverEvent dispatches module handlers
// synchronously, so the keep-before-replay order is the engine actually
// seeing the parent row before the child event. The sim adds only the
// ingest trace line around it.
type simSink struct{ ingest *simIngest }

func (s *simSink) Put(n network.Note) {
	if n.ID == "" {
		return
	}
	if os.Getenv("HYFSIM_INGEST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "hyfsim-ingest-trace: sink.Put kind=%d id=%.8s\n", n.Kind, n.ID)
	}
	s.ingest.sink.Put(n)
}

// simCatchup bundles one persona's backfill machinery for the persona's
// stop sequence.
type simCatchup struct {
	backfill  *network.Backfill
	fulfiller *network.Fulfiller
	sub       *network.Subscriber
	// netState is the per-persona coordination snapshot (ticket 08), built
	// here because this is where the two components that report to it stand.
	netState *network.NetState
	// healer is the relay-robustness stack's probe half (main-functions
	// ticket 06): latency probes plus the canary, whose wiped verdict
	// fires the redeliverer the persona closure holds.
	healer *network.Healer
}

// standSimCatchup mirrors startBackfill's composition for one relay-mode
// persona: the merged source, the Backfill over the stack's conn/queue,
// the Fulfiller (nil trust oracle — serve everyone, the app's own choice),
// and the Subscriber standing on the coordination kinds that feeds both.
// The app's contribution-ledger and name/d-tag searcher hooks are
// deliberately not stood: hyfsim has no contribution_ledger reader and no
// name-search scenario, and the protocol's degrade for an unwired searcher
// is the documented "answers nothing of that shape", not a failure.
//
// The sweep cadence is the one sim-compressed clock here (Config.
// BackfillSweep, default the app's 2 minutes): scripted gates run sweeps
// in seconds; LLM relay runs keep the app's cadence untouched.
//
// The signer is the persona's own device identity, exactly as the app
// passes id.Signer into its startBackfill: coordination events are nostr
// events, and the WSS publish path refuses unsigned ones — without a
// signer this node's fetches never leave the process and its answers
// never reach a requester.
// state is the persona's coordination recorder, built by the caller
// BEFORE the engine boots (the rendezvous module's boot legs publish
// inside engine.New and must count too — ticket 07's milestone finding):
// the fulfiller and backfill count into the same accounting, and it is
// the struct appendNetState exports, so a run reads one number set for
// the whole persona.
func standSimCatchup(ingest *simIngest, stack *relayStack, store repository.Store, self string, signer network.SignerOfEvents, cfg *Config, state *network.NetState, noticeforwardMod *noticeforward.Module, noticeTrustMod *noticetrust.NoticeTrust, followMod *follow.Follow, profileMod *profile.Profile, rendezvousMod *rendezvous.Rendezvous, retentionMod *v3retention.Retention) (*simCatchup, error) {
	source := network.NewMultiSource(repobridge.New(store), ingest.cache)
	selfContact := social.Contact{Node: social.NewNode(self, "")}

	// The participation ledger's writer, mirrored from the FFI root's
	// recordParticipation (verified event → its UTC day bucket, upsert-add;
	// a store without the ledger records nothing — the optional capability
	// assertion keeps fakes narrow). Without it the sim's ledgers stay
	// empty and every serve-edge assertion reads nothing the app would
	// have recorded.
	recordParticipation := func(rec network.ParticipationRecord) {
		if rec.At.IsZero() {
			rec.At = time.Now()
		}
		participation, ok := store.(repository.ParticipationStore)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := participation.Participation().Record(ctx, repository.ParticipationEntry{
			Peer:      rec.Peer,
			Direction: string(rec.Direction),
			Plane:     string(rec.Plane),
			Day:       repository.ParticipationDay(rec.At),
			Items:     int64(rec.Items),
			Bytes:     rec.Bytes,
			Requests:  int64(rec.Requests),
			Answered:  int64(rec.Answered),
			Declined:  int64(rec.Declined),
		}); err != nil {
			log.Printf("Participation ledger write: %v\n", err)
		}
	}

	b := network.NewBackfill(stack.conn, source, &simSink{ingest: ingest}, selfContact, stack.queue)
	b.Signer = signer
	b.SetParticipationSink(recordParticipation)
	// Notice-subscription want projection (notification-forwarding ticket
	// 03), the FFI root's capability assertion: the persisted ledger of
	// subscribed notice scopes. The sim's subscription scenarios publish
	// wants exactly as the app would.
	if subWants, ok := store.(interface {
		SubscriptionWants() network.SubscriptionWantLedger
	}); ok {
		b.SetSubscriptionWants(subWants.SubscriptionWants())
	}
	// The want lease's release half (subscription-liveness ticket 08), the
	// FFI root's wiring: a retracted want clears its journal rows and
	// listener interest at the same moment the retraction leaves.
	b.SetWantResponseLease(stack.conn.PrepareWantResponse, stack.conn.CompleteResponse)
	// The thread-home routing half (subscription-liveness ticket 03), the
	// FFI root's wiring: a RefEvents-shaped want rides the root's own
	// origins — the hub the replies actually live on.
	b.SetWantOrigins(func(ctx context.Context, noteID string) ([]string, error) {
		return store.Notes().OriginsFor(ctx, noteID)
	})
	// The follow-roster batch's peer source (subscription-liveness
	// ticket 09), the FFI root's wiring: the mutual follow edges from
	// the shared live graph. The batch rides the sweep at most once per
	// FollowReconcileWindow.
	b.SetCofollowers(func() []string { return stack.follows.Mutuals(self) })
	// The negotiation loop's subscriber half (ticket 05): ack freshness
	// rides the stack view's presence editions, the same borrowed
	// freshness the app wires. The ack trust classifier stays unwired —
	// every sender reads VerdictUnknown and is metered, the documented
	// nil-seam posture for a component without trust state.
	b.SetNoticePresenceReader(stack.view.ForwarderPresenceAt)
	// The people-discovery serve evidence (network-pooling ticket 01),
	// the FFI root's wiring: a Have answering this persona's tag-shaped
	// want feeds the view's capable-peer recency index, which is what
	// lets a later want aim at hubs where capable peers actually listen.
	// Without it the sim's want planner has no capable-peer leg and a
	// durable watch's ask never leaves its own hub's audience.
	b.SetPeerServeRecorder(stack.view.RecordPeerServe)
	if cfg.BackfillSweep > 0 {
		b.SweepInterval = cfg.BackfillSweep
	}
	if err := b.Start(); err != nil {
		return nil, fmt.Errorf("hyfsim: persona %s: start backfill: %w", self[:8], err)
	}

	ful := network.NewFulfiller(stack.conn, source, selfContact)
	ful.Signer = signer
	ful.SetParticipationSink(recordParticipation)
	if err := ful.Start(); err != nil {
		_ = b.Stop()
		return nil, fmt.Errorf("hyfsim: persona %s: start fulfiller: %w", self[:8], err)
	}

	sub := network.NewSubscriber(stack.conn)
	stack.subscriber = sub
	sub.SetSelf(self)
	sub.SetFulfiller(ful)
	sub.SetRequester(b)
	// The negotiation loop's subscriber-side seams (post-notice forwarding
	// ticket 05), the FFI root's wiring: peers' wants reach the forwarder
	// matcher on the path they already take to the fulfiller, and
	// forwarders' acks land on this backfill. nil noticeforwardMod keeps the
	// matcher unwired (--no-backfill personas), the same nil-seam posture.
	sub.SetNoticeWantObserver(noticeforwardMod)
	sub.SetSubscriptionAckHandler(b)
	// Ticket 12's seams: every recorded ack mirrors into the stack view's
	// ack-backed claim evidence (the covered-set gate counts the forwarder
	// the subscriber demand-picked without waiting on claims-and-presence
	// ingestion that can starve), the noticeforward module counts notice
	// emissions where its forwarder hands one off, and the noticetrust
	// module records surfaced deliveries — the claimant ordering's
	// In-counter — plus files the notice plane's In participation row.
	// The sim's writer is the same ledger the backfill's and fulfiller's
	// sinks feed, so one read answers the notice plane too.
	b.SetNoticeAckSink(stack.view.RecordNoticeAck)
	// The freshness rotation's roster: the followed pubkeys read fresh
	// at each sweep, so a follow added mid-session joins the rotation
	// without a boot (the same live-read contract the ffi root keeps).
	b.SetFollowSource(func() []string { return stack.follows.Following(self) })
	// The tag plane's maintenance turn (subscription-liveness ticket 06):
	// the pinned tags read fresh at each sweep from the retention module —
	// the same live-read contract the follow source keeps. Nil retention
	// (--no-backfill shapes) keeps the tag rotation off.
	if retentionMod != nil {
		b.SetTagSource(retentionMod.SubscribedTags)
	}
	if noticeTrustMod != nil {
		noticeTrustMod.SetDeliveryRecorder(stack.view.RecordNoticeDelivery)
	}
	// The coordination subscription is kinds-only by design (the app's own
	// filter, Since included by its absence): it plans the fallback set —
	// this persona's pinned home — so fetches and their answers ride the
	// hub the persona lives on, which is exactly the pull path the gate
	// scenario drives. A failed dial is the app's logged-degrade, not a
	// persona boot failure: this node simply answers no peer requests (and
	// its own Layer-2 fetches go unserved) until the next boot, which the
	// run's error log records.
	if _, err := sub.Subscribe(network.CoordinationFilter()); err != nil {
		fmt.Fprintf(os.Stderr, "hyfsim: persona %s: wantlist responder not started (%v) — answers no peer requests this session\n", self[:8], err)
	}
	if err := sub.Start(); err != nil {
		_ = sub.Stop()
		_ = ful.Stop()
		_ = b.Stop()
		return nil, fmt.Errorf("hyfsim: persona %s: start wantlist subscriber: %w", self[:8], err)
	}
	// The recorder arrived pre-built (see the signature's doc): point
	// the two legs at it and point it at the backfill, so one read
	// answers "what is this node reading, serving and waiting for" — the
	// figures the run asserts on are these fields, not a recount of
	// events.jsonl.
	b.SetCoordRecorder(state)
	ful.SetCoordRecorder(state)
	// The recovery paths' held-check consults the durable store alone: the
	// delivery cache holds wire-delivered notes the engine's storage filter
	// declined, and answering held for those silences the Have/fetch
	// recovery for exactly the ids the node chose not to keep (the
	// negentropy measurement's unclosable gap, root-caused 2026-11-30).
	b.SetHeldSource(repobridge.New(store))
	state.SetBackfill(b)

	// The participation sink (relays-as-trackers ticket 05), the FFI
	// root's writer shape: the persona's own store is the per-account
	// ledger, and a store without the capability (a fake) records nothing.
	if ps, ok := store.(repository.ParticipationStore); ok {
		ledger := ps.Participation()
		sink := func(rec network.ParticipationRecord) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if rec.At.IsZero() {
				rec.At = time.Now()
			}
			if err := ledger.Record(ctx, repository.ParticipationEntry{
				Peer:      rec.Peer,
				Direction: string(rec.Direction),
				Plane:     string(rec.Plane),
				Day:       repository.ParticipationDay(rec.At),
				Items:     int64(rec.Items),
				Bytes:     rec.Bytes,
				Requests:  int64(rec.Requests),
				Answered:  int64(rec.Answered),
				Declined:  int64(rec.Declined),
			}); err != nil {
				fmt.Fprintf(os.Stderr, "hyfae: persona %s participation ledger write: %v\n", self[:8], err)
			}
		}
		b.SetParticipationSink(sink)
		ful.SetParticipationSink(sink)
	}

	// The relay-robustness stack (main-functions ticket 06, the FFI
	// root's startRelayRobustness): the healer's tick probes every
	// pooled relay for latency and runs the canary — the newest own
	// note per relay plus the per-kind identity targets (profile 0,
	// follow list 3, relay list 10002) — and a wiped verdict fires the
	// redeliverer, which re-seeds the relay with this node's own
	// recent content and a freshly signed state bundle. Without this
	// stack the sim cannot answer the reconciliation-continuity
	// question: a wiped relay is exactly the state the canary exists
	// to notice and the redeliverer exists to repair.
	redeliverer := network.NewRedeliverer(stack.conn, source, self, func() []network.Note {
		var revisions []network.Note
		if evt, ok := profileMod.CurrentMetadata(); ok {
			revisions = append(revisions, network.NoteFromEvent(evt))
		}
		if evt, ok := followMod.CurrentEdition(); ok {
			revisions = append(revisions, network.NoteFromEvent(evt))
		}
		if note, err := rendezvousMod.CurrentWatermark(context.Background()); err == nil {
			revisions = append(revisions, note)
		}
		if note, ok := rendezvousMod.CurrentRelayList(context.Background()); ok {
			revisions = append(revisions, note)
		}
		return revisions
	})
	healer := network.NewHealer(stack.conn, selfContact, stack.queue)
	healer.Signer = signer
	// The wipe scenario's probe needs the canary's verdict inside a
	// sub-minute run; the shrink helper compresses HealerTick with the
	// family (the sim shrinks the var, Start reads it once).
	if err := healer.Start(); err != nil {
		_ = sub.Stop()
		_ = ful.Stop()
		_ = b.Stop()
		return nil, fmt.Errorf("hyfsim: persona %s: start healer: %w", self[:8], err)
	}
	healer.SetWipedCallback(func(relayID string) {
		stack.convergence.Kick()
		// Off the tick goroutine: the healer's Stop waits for its loop,
		// the loop waits for heal(), and an inline Redeliver against a
		// freshly wiped hub (every publish times out) would hold the
		// shutdown past any test budget. The re-push is best-effort by
		// contract; a torn-down world's publish errors are logged and
		// the next boot's re-push covers the remainder.
		go func() {
			if err := redeliverer.Redeliver(relayID); err != nil {
				fmt.Fprintf(os.Stderr, "hyfsim: persona %s re-seed of wiped relay %s failed: %v\n", self[:8], relayID, err)
			}
		}()
	})

	return &simCatchup{backfill: b, fulfiller: ful, sub: sub, netState: state, healer: healer}, nil
}

// stop tears the machinery down in start-reverse order: no new requests
// fed, no new answers offered, no new sweeps — then the sweep loop itself.
func (c *simCatchup) stop() {
	_ = c.healer.Stop()
	_ = c.sub.Stop()
	_ = c.fulfiller.Stop()
	_ = c.backfill.Stop()
}
