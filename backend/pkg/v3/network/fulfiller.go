package network

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Fulfiller is the responder side of content requests (NIP-HR). Fed the request
// and coordination events the Subscriber observes, it answers peers in two phases:
//
//   - Discovery (kind 30008 → Have 21003): "which events matching this filter do
//     you hold?" It replies with the ids it holds, announcing only ids not already
//     announced for the request (delta-suppression), so many peers can contribute
//     to a complete id set without a hard cap.
//   - Fetch (kind 21004 → verbatim delivery, or FetchReject 21005): "send me these
//     ids over one of these transports." It delivers the matching originals
//     verbatim if it can serve a requested transport — behind a jitter + marker cap
//     so only a couple of peers send the same bytes — otherwise it rejects with the
//     transports it does support so the requester can re-issue over a compatible one.
//     A served ask is then remembered by its content — requester, named ids,
//     transports — for AnswerTTL, so a requester whose sweeps re-ask the same
//     gap under fresh handles is answered once, not once per sweep.
//
// It is a BackgroundService only for housekeeping: Loop periodically prunes the
// per-request coordination memory. The actual answering runs in a short-lived
// goroutine per request so ingest never blocks on the jitter wait.
type Fulfiller struct {
	conn  *ConnectionManager
	store ContentSource
	self  social.Contact

	// serveGate is the serve-participation switch's read side (the
	// resource policy's one posture-independent gate): OnDiscovery
	// declines every want while it answers false. Nil = serving on.
	serveGate func() bool

	// Signer signs the coordination notes this component emits. nil
	// leaves them unsigned — a test posture: eventNote-built notes carry
	// no Raw, and wssConn.Publish refuses Raw-less notes by doctrine
	// ("carry, don't transcode", ADR 0006), so an unsigned emission dies
	// at the dialer exactly as it did before this seam existed (the
	// dead-wire bug pkg/hyfsim/signedcoord_test.go guards). The
	// production composition root sets it; see SignNote. Only our own
	// answer events (Have, marker, FetchReject) go through it — the
	// delivered content originals already carry their own signatures and
	// are never re-signed (verbatim contract).
	Signer SignerOfEvents

	// serve is the serving policy (relays-as-trackers ticket 05): the one author
	// of "what may I say to this pubkey", asked once per request at each of the
	// two rungs — locations at OnDiscovery, bytes at OnFetch. nil keeps the
	// posture above, which is what makes the config flag's off setting today's
	// behaviour rather than a new path shaped like it.
	serve ServePolicy
	// meter is the welcome window's bookkeeping, when the installed policy has
	// one. Judgement and spending are separate interfaces on purpose (see
	// ContentMeter): asking a question must cost the requester nothing, so the
	// only call that spends runs at the last moment before bytes go out.
	meter ContentMeter

	// searchNames resolves a name-search want's query to event ids
	// (user-search ticket 01): the ids of the kind-0 events this node
	// holds for locally-name-matching authors. A host hook, not a
	// ContentSource method, because the nodes table it reads lives on
	// the module side of the storage split — the composition root
	// wires it to the repository's node search. nil (unwired) means
	// name-search wants are not answered by this peer.
	searchNames func(query string, limit int) []string

	// searchContent resolves a kind-1 query against this node's
	// own FTS index. Like searchNames it is a host hook because persistent
	// content storage lives across the module/repository boundary. Answers are
	// inherently partial: they describe this node's interest-based cache, not
	// a global index or DHT (ADR 0048). nil means this peer answers no content
	// searches; it never falls back to matching arbitrary Snapshot fields.
	searchContent func(query string, kind int, limit int) []string

	// searchDTag resolves a d-tag want's (d-tag, kind) to event ids
	// (the wiki ghost-node fetch): the ids of the revisions this node
	// holds under the wanted d-tag. A host hook for the same reason as
	// searchNames — wiki revisions live on the module side of the
	// storage split, and Snapshot deliberately excludes them (ADR 0016
	// has no enumerable "list everything" query for revisions), so the
	// note matcher cannot answer a d-tag want on its own. nil (unwired)
	// means d-tag wants are not answered by this peer.
	searchDTag func(dTag string, kind int) []string

	// emission is the want-list flood gate (flood-control ticket 01,
	// wired here by relays-as-trackers ticket 12): every subscriber of the
	// coordination plane pays the processing cost of every want it sees, so
	// the cap lives on the receiving side, keyed by the want's own sender,
	// not on Backfill's own emission. Never nil — NewFulfiller always
	// constructs one, the same "per-module instance, not a shared
	// singleton" choice ticket 01 made elsewhere, since kind numbers are
	// globally unique across this codebase's registry.
	emission *EmissionLimiter

	// announced is the cross-handle delta ledger: the ids this node has
	// already named for a want's CONTENT identity (wantKey), across the
	// fresh handles every re-ask mints. Per-handle haveSeen alone cannot
	// advance a repeat: the requester's sweep re-asks under a new handle,
	// the per-handle set is empty, and the answer names the same first
	// BudgetWantIDsPerRequest ids of the store's stable order forever —
	// the requester starves past the clip even though the repeat path is
	// the protocol's stated way to pull the rest. Keyed by content so a
	// narrowed ask (Until moved) starts its own ledger.
	announced      map[string]map[string]struct{}
	announcedOrder []string
	// haves is the discovery answer's own budget ledger (ticket 07's
	// BudgetHaveAnswersPerWantPerRelay): how many Haves one want — by
	// content identity, not handle — has drawn from this node per relay in
	// the current AnswerTTL window. This ledger caps the inventory answers
	// the same gap keeps earning across fresh-handle sweeps. Under f.mu like
	// the rest.
	haves haveLedger

	// coord is the diagnostics recorder (ticket 08): every serve, decline
	// and answer below reports to it. Defaults to (*NetState)(nil) — the
	// nil-receiver-safe zero — so the increments are unconditional calls
	// rather than a guard at each point.
	coord CoordRecorder

	// recordServing is the contribution ledger's responder-side
	// writer (main-functions ticket 05): fired once per fetch this
	// node actually delivers, with the requester's pubkey and the
	// served ids. nil means serving is not recorded — the ledger's
	// own-experience anchor stays dark without changing the
	// protocol's behavior.
	recordServing func(requester string, ids []string)
	// observeServing receives the exact resource decisions that produced a
	// completed delivery. It is local operator evidence, not wire telemetry.
	observeServing func(ServeObservation)

	// participationSink is the participation ledger's writer
	// (relays-as-trackers ticket 05): fired for the verified serving and
	// coordination events this component observes — a delivered fetch
	// (event plane, out), a Have that answered a peer's want (relay
	// plane, out), a want the gate refused (relay plane, declined). nil
	// means participation is not recorded.
	participationSink func(record ParticipationRecord)

	// servedRequesters is the peers this node has completed a delivery
	// to (relays-as-trackers ticket 07): only their markers advance the
	// per-fetch deliverer cap, so a set of never-served sybils cannot
	// fill the cap and suppress a real deliverer. Bounded at
	// maxAnswered, oldest evicted; noteServedRequester owns the bound.
	servedRequesters map[string]struct{}
	servedOrder      []string
	// intake is the per-sender coordination-event budget
	// (relays-as-trackers ticket 07). nil-safe at every call site.
	intake *IntakeLimiter
	// haveDedup is the consumer-level note-ID dedup, the requester's
	// mirror: several legs can deliver the same Have to this fulfiller.
	haveDedup *consumerDedup

	// serveQueue is the fair serving queue (relays-as-trackers ticket
	// 06): its Begin/End bracket each delivered fetch so the share
	// arithmetic counts in-flight work, and its junk strikes ride the
	// malformed-want declines. nil keeps the pre-queue posture: the
	// serving policy alone decides.
	serveQueue *ServeQueue

	// JitterMax is the responder decorrelation window; the actual wait is
	// random(0, JitterMax). MaxFulfillers is the soft cap on peers delivering one
	// fetch, defaulted from the ratchet's BudgetDirectDeliveriesPerFetch (the
	// field stays settable for tests; the literal may not come back). MaxHandlers
	// bounds concurrently-running request handlers. ServeTTL is
	// how long coordination memory is retained.
	JitterMax     time.Duration
	MaxFulfillers int
	MaxHandlers   int
	ServeTTL      time.Duration

	// AnswerTTL is how long a served fetch request's content identity
	// suppresses re-serving (relay-robustness ticket 03). It must exceed
	// the requester's sweep period (Backfill's is 2 minutes in the app) so
	// the re-asks one unfilled gap generates collapse into one verbatim
	// publish; a gap still open after AnswerTTL lost its answer for real
	// and is served again.
	AnswerTTL time.Duration

	// sleep and rng are injectable so tests run deterministically (zero jitter).
	sleep func(time.Duration)
	rng   func(int64) int64

	mu sync.Mutex
	// states holds the per-request coordination memory, keyed by request handle.
	// One map replaces the parallel marker/served/haveSeen/rejected maps: a handle
	// is either a discovery handle (uses haveSeen) or a fetch handle (uses
	// markers/served/rejected), and unused fields stay zero.
	states map[string]*handleState
	// answered remembers the content identity (fetchKey) of fetch requests
	// already served, with the time they were served: a requester's
	// sweeps re-ask an unfilled gap under a fresh handle and a fresh
	// event id every tick, which the per-handle claim cannot see, so the
	// identity a re-ask does not change — requester, named ids, asked
	// transports — is what suppresses the re-serving. answerOrder is the
	// FIFO eviction order bounding the set under a flood of fresh
	// identities; entries age out on AnswerTTL in prune.
	answered    map[string]time.Time
	answerOrder []string
	// active counts request handlers currently running, bounding concurrency to
	// MaxHandlers so a request flood cannot exhaust goroutines before trust checks.
	active int
	// reconciliations are the responder's per-handle reconciliation
	// sessions (network-pooling ticket 09), LRU-bounded by
	// serverReconciliationMax: the sealed author set materialized once
	// per session and the library instance bound to it.
	reconciliations map[string]*serverReconciliation

	tick *time.Ticker
	done chan struct{}
}

// handleState is the coordination memory for one request handle. touched records
// the last mutation so a single prune loop can age every handle out on ServeTTL.
type handleState struct {
	markers  map[string]struct{} // distinct responder pubkeys delivering a fetch
	haveSeen map[string]struct{} // event ids already announced for a discovery
	served   bool                // we have claimed (are answering) this fetch
	answered bool                // the want was answered once (the arrival dedupe)
	rejected bool                // a transport reject was seen or sent for this fetch
	touched  time.Time           // last mutation, for TTL pruning
}

// NewFulfiller creates a responder that serves matching notes from store over
// conn, authoring its coordination events and deliveries as self. Serving
// policy: a host that wants the three-verdict form calls SetServing with a
// ServePolicy; without one the no-policy posture answers (see ask).
func NewFulfiller(conn *ConnectionManager, store ContentSource, self social.Contact) *Fulfiller {
	return &Fulfiller{
		conn:             conn,
		store:            store,
		self:             self,
		JitterMax:        5 * time.Second,
		MaxFulfillers:    BudgetDirectDeliveriesPerFetch,
		MaxHandlers:      64,
		ServeTTL:         30 * time.Second,
		AnswerTTL:        BudgetAnswerSuppression,
		servedRequesters: make(map[string]struct{}),
		intake:           NewIntakeLimiter(BudgetIntakePerSenderMinute, 1024),
		haveDedup:        newConsumerDedup(1024),
		sleep:            time.Sleep,
		rng:              rand.Int63n,
		states:           make(map[string]*handleState),
		announced:        make(map[string]map[string]struct{}),
		answered:         make(map[string]time.Time),
		emission:         NewEmissionLimiter(nil),
		done:             make(chan struct{}),
		// The counting zero, not a nil interface: see CoordRecorder.
		coord: (*NetState)(nil),
	}
}

// SetServing installs the serving policy (relays-as-trackers ticket 05) and the
// welcome window it spends from. Both belong to one call for one reason: the
// policy is the thing that decides an unevidenced requester may have 32 items,
// and the meter is the thing that knows 30 of them are already gone. Installing
// one without the other, or with a meter from a different policy, gives a node a
// budget no screen can account for — so there is no way to ask for that
// combination one field at a time.
//
// meter may legitimately be nil with a non-nil policy: a policy that grants no
// welcome allowance has nothing to meter, and the fulfiller then serves content
// exactly as far as Decision.Content says and no further. policy nil is the
// legacy posture — the numeric threshold above, byte-identical to every build
// before this ticket — which is what the config flag's off setting installs.
//
// Call before Start: like the other hooks here it is unsynchronized, because it
// belongs to the composition root and not to the request path.
func (f *Fulfiller) SetServing(policy ServePolicy, meter ContentMeter) {
	f.serve = policy
	f.meter = meter
}

// SetServeGate wires the serve-participation switch's read side (the
// resource policy's posture-independent gate): OnDiscovery declines
// every want while it answers false. Nil restores serving-on — the
// default policy's shape.
func (f *Fulfiller) SetServeGate(allowed func() bool) {
	f.serveGate = allowed
}

// SetCoordRecorder installs the node's diagnostics recorder (ticket 08).
// Everything the fulfiller decides — answered, declined and why — is reported
// there; pass nil (or leave it unset) to count nothing.
func (f *Fulfiller) SetCoordRecorder(rec CoordRecorder) {
	if rec == nil {
		f.coord = (*NetState)(nil)
		return
	}
	f.coord = rec
}

// SetNameSearcher wires the name-search hook OnDiscovery resolves a
// Query-carrying want through. search returns the ids of the kind-0
// events this node holds for authors the local nodes-table matcher
// matches; pass nil to stop answering name-searches.
func (f *Fulfiller) SetNameSearcher(search func(query string, limit int) []string) {
	f.searchNames = search
}

// SetContentSearcher wires the local target-text FTS hook for a Query want.
// kind selects one primary content kind; mixed or unsupported kinds are
// declined before the hook. Pass nil to answer no content queries.
func (f *Fulfiller) SetContentSearcher(search func(query string, kind int, limit int) []string) {
	f.searchContent = search
}

// SetDTagSearcher wires the d-tag hook OnDiscovery resolves a DTag-carrying
// want through. search returns the ids of the wiki-revision events this node
// holds under the wanted d-tag (kind-filtered by the caller); pass nil to
// stop answering d-tag wants.
func (f *Fulfiller) SetDTagSearcher(search func(dTag string, kind int) []string) {
	f.searchDTag = search
}

// SetServeRecorder wires the contribution ledger's responder-side
// writer (main-functions ticket 05): fired once per fetch this node
// delivers, with the requester's pubkey and the served ids — the
// matched-to-want serving the fn:contribution axis counts (anti-gaming
// rule a: volume serves only wants this node actually saw). Pass nil
// to stop recording.
func (f *Fulfiller) SetServeRecorder(record func(requester string, ids []string)) {
	f.recordServing = record
}

// SetServeObservationRecorder installs the local per-resource activity sink.
func (f *Fulfiller) SetServeObservationRecorder(record func(ServeObservation)) {
	f.observeServing = record
}

// SetParticipationSink wires the participation ledger's writer
// (relays-as-trackers ticket 05): fired for each verified event this
// component contributes to the ledger — the delivered fetches (out, event
// plane, items and bytes) and the want-list outcomes (out, relay plane,
// answered or declined). Pass nil to stop recording.
func (f *Fulfiller) SetParticipationSink(sink func(record ParticipationRecord)) {
	f.participationSink = sink
}

// SetServeQueue installs the fair serving queue (relays-as-trackers
// ticket 06): Begin/End bracket each delivered fetch, and the malformed
// want declines feed the junk strikes. nil keeps the pre-queue posture.
func (f *Fulfiller) SetServeQueue(q *ServeQueue) {
	f.serveQueue = q
}

// recordParticipation hands one verified event to the sink, stamped with
// the delivery time. nil-safe, like every recorder seam here.
func (f *Fulfiller) recordParticipation(rec ParticipationRecord) {
	if f.participationSink == nil {
		return
	}
	if rec.At.IsZero() {
		rec.At = time.Now()
	}
	f.participationSink(rec)
}

// OfferDiscovery hands the Fulfiller a discovery request to consider, answering in
// its own goroutine so the caller's ingest loop is never blocked on the jitter.
// The handler runs only if a worker slot is free (bounded by MaxHandlers); under a
// request flood the offer is dropped rather than spawning unbounded goroutines —
// the requester re-publishes, so a dropped answer is not lost.
func (f *Fulfiller) OfferDiscovery(request Note) {
	if !f.acquire() {
		return
	}
	go func() {
		defer f.release()
		f.OnDiscovery(request)
	}()
}

// OfferFetch hands the Fulfiller a fetch request to consider, answering in its own
// goroutine, subject to the same MaxHandlers bound as OfferDiscovery.
func (f *Fulfiller) OfferFetch(request Note) {
	if !f.acquire() {
		return
	}
	go func() {
		defer f.release()
		f.OnFetch(request)
	}()
}

// shortID keeps receiver-side logs readable and keeps full pubkeys out
// of ordinary output: coordination is about behavior, not identity dumps.
func shortID(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// acquire reserves one of the MaxHandlers worker slots, reporting false when they
// are all in use so the caller drops the request instead of spawning a goroutine.
// Reading MaxHandlers live lets tests set a small bound after construction.
func (f *Fulfiller) acquire() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.MaxHandlers > 0 && f.active >= f.MaxHandlers {
		return false
	}
	f.active++
	return true
}

// release returns a worker slot when a handler finishes.
func (f *Fulfiller) release() {
	f.mu.Lock()
	if f.active > 0 {
		f.active--
	}
	f.mu.Unlock()
}

// OnDiscovery answers a discovery request: it announces the ids it holds that
// match the request's filter and have not already been announced for it. Reports
// whether it announced anything (false = ignored, gated, or nothing new to add).
// Split from OfferDiscovery so tests can drive it deterministically.
//
// The serve-participation gate reads first, before any parse or
// accounting: a user who switched serving off asked the device to stop
// answering, and that answer must not depend on what the want asks for.
// The decline records as ordinary (the want ledger sees a node that
// says nothing, the same shape an offline node presents). Nil gate =
// serving on (the default policy's shape).
func (f *Fulfiller) OnDiscovery(request Note) bool {
	if f.serveGate != nil && !f.serveGate() {
		return false
	}
	w, ok := ParseWantList(request)
	if !ok {
		return false
	}
	f.coord.RecordReceived("discovery")
	log.Printf("coord: want received from=%s relays=%v handle=%s kinds=%v query=%q dtag=%q\n",
		shortID(w.From), request.SeenOn, w.Handle, w.Kinds, w.Query, w.DTag)
	if w.Retracted {
		// Nothing answer, by construction (relays-as-trackers ticket
		// 12): a retraction carries no constraint worth consulting the
		// store over, and recording it as a normal decline would conflate
		// "this requester withdrew its own want" with every other reason
		// this node has nothing to say.
		f.coord.RecordDeclined("discovery-retracted")
		if f.serveQueue != nil {
			// The junk strike (relays-as-trackers ticket 06): a retracted
			// want is the requester withdrawing its own ask — unwanted
			// traffic by the sender's own word, and the queue's demotion
			// input.
			f.serveQueue.NoteJunk(w.From)
		}
		log.Printf("coord: want declined reason=discovery-retracted from=%s relays=%v\n",
			shortID(w.From), request.SeenOn)
		return false
	}
	handle := handleOf(request, w.Handle)
	if handle == "" {
		f.coord.RecordDeclined("discovery-missing-handle")
		if f.serveQueue != nil {
			// A malformed want is the other junk shape: unanswerable, and
			// repeated it is noise, not a request.
			f.serveQueue.NoteJunk(w.From)
		}
		log.Printf("coord: want declined reason=discovery-missing-handle from=%s relays=%v\n",
			shortID(w.From), request.SeenOn)
		return false
	}
	// The arrival dedupe (the live report: the same want delivered by
	// four relays is one request): a handle whose want this node already
	// ANSWERED is skipped — the have went out once and delta-suppression
	// holds from there. A handle answered=false (refused or gated on an
	// earlier relay) is processed again: the retry may land on a relay
	// whose policy accepts it.
	f.mu.Lock()
	duplicate := f.states[handle] != nil && f.states[handle].answered
	f.mu.Unlock()
	if duplicate {
		f.coord.RecordDeclined("discovery-duplicate")
		return false
	}
	// The location rung of the gate (ticket 05): a peer with evidence gets our
	// Have announcements; silence is reserved for the cases that earned it — a
	// distrusted requester, and one whose welcome window is spent. The last of
	// those is why the capability comes from the policy rather than being read
	// off the verdict here: a spent window is a rate limit on someone we hold no
	// grudge against.
	dec := f.discoveryAsk(ServeRequest{Requester: w.From, Class: AskLocation, Resource: DiscoveryResource(w)})
	// Default sharing rules keep the want plane open. An explicit resource or
	// audience discovery rule may narrow it; candidates are checked again
	// individually below so a broad want cannot disclose an excluded object.
	if !dec.Locations {
		f.coord.RecordDeclined(dec.Reason)
		// The relay-plane declined row (relays-as-trackers ticket 05): a
		// well-formed want the gate refused. The score never counts a
		// decline — the field exists so the service ratio can show it.
		f.recordParticipation(ParticipationRecord{
			Peer:      w.From,
			Direction: ParticipationOut,
			Plane:     ParticipationPlaneRelay,
			Requests:  1,
			Declined:  1,
		})
		log.Printf("coord: want declined reason=%s from=%s relays=%v query=%q\n",
			dec.Reason, shortID(w.From), request.SeenOn, w.Query)
		return false
	}
	// The want plane carries NO hourly cap (the owner's 2026-11-22
	// decision, revising flood-control ticket 01's want-plane gates):
	// "you should be able to send and receive with any hyfae user; the
	// WoT assigns free bandwidth — prioritize known, unprioritize
	// unknown". Trust still decides REFUSAL (distrusted requesters get
	// silence, the refuse shortcut below) and the byte meter on OnFetch
	// allocates the unknown tier's free share — but a want is answered
	// whatever the clock says. The dedupe below keeps the cost honest:
	// the same want delivered by four relays is one request.
	// Trust decides priority and bytes, not this want plane (the
	// owner's decision, extended to the distrusted tier by the same
	// sentence: "the WoT is mainly used for ranking"): every want is
	// answered; the distrusted requester's serve rides the queue's last
	// priority and OnFetch's meter allocates their bytes last. The
	// refuse shortcut below therefore only fires for the rungs the
	// policy itself refuses (never on trust alone).
	refuse := ""
	// A name-search answer is directory work, not inventory: the ids it
	// returns point at public kind-0s, and the query itself says what the
	// asker is looking for. The trust gate's unknown posture exists to
	// keep expensive inventory bytes behind a relationship; refusing the
	// directory before the hook runs made every same-relay stranger search
	// look like "no responder". Name search therefore bypasses only this
	// refuse shortcut; distrusted requesters still receive nothing.
	isNameSearch := false
	if w.Query != "" {
		_, contentSearch := w.contentSearchKind()
		isNameSearch = !contentSearch
	}
	if isNameSearch && dec.Verdict == VerdictUnknown {
		refuse = ""
	}
	hookResolved := false
	// The want's content identity PLUS the audience it was seen on — the
	// same two axes the answer budget binds — key the cross-handle delta
	// ledger: a re-ask under a fresh handle must ADVANCE past what
	// earlier handles already announced to this audience, not repeat
	// their prefix, while the same want heard on a relay that never saw
	// it still earns its own first answer.
	key := wantKey(w) + "\x00" + fieldJoin(request.SeenOn)

	// A Query-carrying want never touches the note matcher: kind 0 selects
	// the name index, while kind 1 selects the local content FTS hook.
	// Content-search results are partial by design: one peer's cached corpus
	// is not a DHT or a network-wide completeness claim (ADR 0048).
	//
	// A name-search want (user-search ticket 01) never touches the
	// note matcher: the answer set is resolved against the answering
	// peer's own nodes table (profile metadata), not against note
	// fields -- a query matching "alice" is answered with the ids of
	// alice's kind-0 events, not the ids of notes whose text mentions
	// alice. The searcher is a host hook rather than a ContentSource
	// method because the nodes table lives on the module side of the
	// storage split; nil means this peer cannot answer name-searches
	// (the degrade is an empty answer, never a failed protocol).
	//
	// A d-tag want is the same shape (user-search's wiki sibling, the
	// ghost-node fetch): wiki revisions are excluded from Snapshot by
	// design, so the note matcher cannot answer it either; the host
	// hook resolves the wanted d-tag against the wiki store instead.
	// The fetch path itself needs no hook — heldNotes goes through
	// ContentSource.Get, which already bridges wiki revisions.
	//
	// held is what the note matcher found before delta-suppression, and only
	// the default branch fills it: it is nil for the hook-resolved wants and
	// for a requester the gate will not give an inventory to.
	var ids, held []string
	// nameSearchAuthors: the kind-0 authors behind a name-search
	// answer's ids (user-search fix 2026-11-22). The Have carries them
	// so the requester can run a recent-mode metadata query — the
	// fetch-handshake delivery publishes the originals verbatim, and a
	// profile's ORIGINAL kind-0 predates the requester's pump watermark,
	// so the relay's since filter drops it and the profile never
	// ingests (the "search found it, UI shows nothing" report).
	var nameSearchAuthors []string
	switch {
	case refuse != "":
		// The matcher is not consulted for a refused requester: the gate has
		// already decided this request.
	case w.Query != "":
		kind, contentSearch := w.contentSearchKind()
		unsupported := !contentSearch && len(w.Kinds) > 0 &&
			(len(w.Kinds) != 1 || w.Kinds[0] != 0)
		if unsupported {
			f.coord.RecordDeclined("unsupported-query-kind")
			return false
		}
		limit := w.Limit
		if limit <= 0 {
			limit = 20 // the soft cap the discovery answer set's own size discipline uses
		}
		if contentSearch {
			if f.searchContent == nil {
				f.coord.RecordDeclined("no-content-index")
				return false
			}
			found := f.searchContent(w.Query, kind, limit)
			// A peer answers only its own local index, never fabricating a
			// result or assuming the network as a whole has no match.
			f.coord.RecordSearch("content", len(found))
			hookResolved = true
			ids = f.undiscoveredHandleOnly(handle, found)
			break
		}
		if f.searchNames == nil {
			f.coord.RecordDeclined("no-name-index")
			log.Printf("coord: want declined reason=no-name-index from=%s relays=%v query=%q\n",
				shortID(w.From), request.SeenOn, w.Query)
			return false
		}
		found := f.searchNames(w.Query, limit)
		log.Printf("coord: name search handled query=%q hits=%d from=%s relays=%v\n",
			w.Query, len(found), shortID(w.From), request.SeenOn)
		// The hit/miss split is the diagnostic: a name-search want that
		// always misses means the index behind the hook is empty or stale,
		// which looks identical to "nobody asked" from the wire.
		f.coord.RecordSearch("name", len(found))
		hookResolved = true
		ids = f.undiscoveredHandleOnly(handle, found)
		if len(ids) > 0 {
			for _, n := range f.heldNotes(ids) {
				if pk := n.Author.Node.Pubkey; pk != "" && !slices.Contains(nameSearchAuthors, pk) {
					nameSearchAuthors = append(nameSearchAuthors, pk)
				}
			}
		}
	case w.DTag != "":
		if f.searchDTag == nil {
			f.coord.RecordDeclined("no-dtag-index")
			return false
		}
		kind := 0
		if len(w.Kinds) == 1 {
			kind = w.Kinds[0]
		}
		found := f.searchDTag(w.DTag, kind)
		f.coord.RecordSearch("dtag", len(found))
		hookResolved = true
		ids = f.undiscoveredHandleOnly(handle, found)
	default:
		held = w.matchingIDs(f.store.Snapshot())
		ids = f.undiscovered(handle, key, held)
	}
	ids = f.filterDiscovery(w.From, ids)
	if len(ids) == 0 {
		// Nothing to announce. A refused requester keeps the gate's reason;
		// a genuine miss is "nothing-new".
		decline := "nothing-new"
		if refuse != "" {
			decline = refuse
		}
		f.coord.RecordDeclined(decline)
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("coord: want declined reason=%s from=%s handle=%s\n", decline, shortID(w.From), shortID(w.Handle))
		}
		return false
	}

	// Jitter, then re-check the delta: peers announcing during our wait shrink it.
	f.sleep(f.jitter())
	ids = f.undiscovered(handle, key, ids)
	if len(ids) == 0 {
		f.coord.RecordDeclined("nothing-new")
		return false
	}
	// The emission cap (relays-as-trackers ticket 07): a broad want can
	// match thousands of held ids, and a Have naming all of them is an
	// oversized event no receiver will accept past its own clip. The
	// emission names the budget's prefix — the requester's own sweeps and
	// re-asks pull the rest, which is what the two-phase protocol's
	// repeat path is for.
	if len(ids) > BudgetWantIDsPerRequest {
		ids = ids[:BudgetWantIDsPerRequest]
	}

	// The answer budget is claimed per relay the answer would go to, before
	// anything more is spent on it: a want whose window of Haves is already
	// spent on every relay it was seen on is declined here, and one spent on
	// part of its audience is answered only where it still has answers left.
	// The claim rides the "tried counts" rule of claimFetch — a Have we then
	// could not sign still spent the budget, because the storm's cost is
	// deciding to answer, and a free retry path would route around the cap.
	// An empty SeenOn publishes nowhere either way, so it skips the ledger
	// rather than earning a decline for a silence that changed nothing.
	audience := request.SeenOn
	if len(audience) > 0 {
		audience = f.claimHaves(wantKey(w), audience, time.Now())
		if len(audience) == 0 {
			f.coord.RecordDeclined("answer-budget")
			if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
				log.Printf("coord: want declined reason=answer-budget from=%s handle=%s\n", shortID(w.From), shortID(w.Handle))
			}
			return false
		}
	}
	// Record our own announcement so a repeat request sees it, then announce it. The
	// answer goes only to the relay(s) we saw the request on (SeenOn), narrowed by
	// the budget claim — never a destination named in the payload (that is the
	// reflection hole). That is both where the requester reads and where peers
	// still choosing their own delta see what we already claimed.
	haveKey := key
	if hookResolved {
		haveKey = handle
	}
	f.recordHave(handle, haveKey, ids)
	nameSearchQuery := ""
	if isNameSearch {
		nameSearchQuery = w.Query
	}
	have := Have{Request: handle, IDs: ids, Authors: nameSearchAuthors, Query: nameSearchQuery}.ToNote(f.self)
	if signed, ok := f.signEmit(have); ok {
		// Inside the ok: an answer we could not sign never left the process,
		// and counting it would inflate the very amplification figure the
		// snapshot exists to bound.
		f.coord.RecordEmitted("have")
		f.coord.RecordAnswered("have")
		// The relay-plane participation row (relays-as-trackers ticket 05):
		// a want that got its answer, verified the same way the
		// contribution ledger's matched-to-want rule verifies a delivery.
		// The help event counts as the row's item — the relay plane's
		// volume is its help count, and the ledger's rows are one event
		// each.
		f.recordParticipation(ParticipationRecord{
			Peer:      w.From,
			Direction: ParticipationOut,
			Plane:     ParticipationPlaneRelay,
			Items:     1,
			Requests:  1,
			Answered:  1,
		})
		_ = f.conn.Fulfill([]Note{signed}, audience)
	}
	f.mu.Lock()
	f.mkStateLocked(handle).answered = true
	f.mu.Unlock()
	return true
}

// OnFetch answers a fetch request: it delivers the requested originals verbatim if
// it holds them and can serve a preferred transport, else it rejects with the
// transports it can serve. Reports whether it delivered (false = ignored, gated,
// nothing held, already served, capped, rejected, or every send attempt failed —
// the marker may have gone out, but no content did, so no ledger row either).
func (f *Fulfiller) OnFetch(request Note) bool {
	fr, ok := ParseFetchRequest(request)
	if !ok {
		return false
	}
	f.coord.RecordReceived("fetch")
	log.Printf("coord: fetch received from=%s relays=%v handle=%s ids=%d transports=%v\n",
		shortID(fr.From), request.SeenOn, fr.Handle, len(fr.IDs), fr.Transports)
	handle := handleOf(request, fr.Handle)
	if handle == "" {
		f.coord.RecordDeclined("fetch-missing-handle")
		return false
	}
	// The broad answer supplies a diagnostic reason only. Final denial happens
	// per held note in charge: a specific allow may precede a broader deny.
	dec := f.ask(BareServeRequest(fr.From, AskContent))
	held := f.heldNotes(fr.IDs)
	if len(held) == 0 {
		f.coord.RecordDeclined("nothing-held")
		log.Printf("coord: fetch declined reason=nothing-held self=%s from=%s handle=%s ids=%d", shortID(f.self.Node.Pubkey), shortID(fr.From), shortID(handle), len(fr.IDs))
		return false // nothing we can offer
	}
	if !f.claim(handle) {
		f.coord.RecordDeclined("handle-already-claimed")
		log.Printf("coord: fetch declined reason=handle-already-claimed from=%s handle=%s", shortID(fr.From), shortID(handle))
		return false // already answered this handle
	}
	if !f.claimFetch(fetchKey(fr)) {
		// The same ask again under a fresh handle — the requester's
		// sweeps re-publish while a fill is outstanding, minting a new
		// handle and a new event id each time, which the claim above
		// cannot see. Already served; the publish stays one. (Ticket 03,
		// finding RL-S 7.)
		f.coord.RecordDeclined("already-served")
		log.Printf("coord: fetch declined reason=already-served from=%s handle=%s", shortID(fr.From), shortID(handle))
		return false
	}

	// Deliver only to the relay(s) we saw the fetch on (SeenOn), never a payload
	// destination — that confines a delivery to relays in honest read sets instead
	// of letting a requester aim the content at an arbitrary victim.
	targets := request.SeenOn
	prefer, servable := f.serveTransport(fr.Transports, targets)
	if !servable {
		// We hold the content but cannot carry any requested transport: negotiate.
		f.coord.RecordDeclined("transport-unsupported")
		f.rejectFetch(handle, request.SeenOn)
		return false
	}

	// Jitter, then re-check the cap: peers that claimed during our wait back us off.
	f.sleep(f.jitter())
	if f.markerCount(handle) >= f.MaxFulfillers {
		f.coord.RecordDeclined("fulfiller-cap")
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("coord: fetch declined reason=fulfiller-cap from=%s handle=%s", shortID(fr.From), shortID(handle))
		}
		return false
	}

	// Metered delivery (ticket 05): the last moment before anything is spent. An
	// unevidenced requester's ask is truncated to what its welcome window still
	// holds rather than refused whole — a partial answer is how a fresh identity
	// pulls the graph it needs without anyone donating an archive — and a
	// requester with nothing left in the window gets silence here too.
	//
	// The "nothing-held" test ran above, before any of this, which is what keeps
	// the two declines apart on the panel: reaching this line with a non-empty
	// `held` means an empty answer from here down came from the budget.
	send, booked := f.charge(fr.From, held)
	if len(send) == 0 {
		f.coord.RecordDeclined(dec.Reason)
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("coord: fetch declined reason=%s (charge zero, held=%d) from=%s handle=%s", dec.Reason, len(held), shortID(fr.From), shortID(handle))
		}
		return false
	}

	// Publish our marker to the request's home relays so still-waiting peers count
	// it, then deliver the originals verbatim over the chosen transport.
	// The fair queue's Begin/End bracket the delivery: the share arithmetic
	// counts what is actually in flight on the event plane
	// (relays-as-trackers ticket 06), and the delivery is the unit. The
	// Begin's class rides to the End: a junk demotion between the two must
	// not decrement the new class's counter.
	var queueClass ServeClass
	if f.serveQueue != nil {
		queueClass = f.serveQueue.Begin(fr.From, AskContent)
	}
	marker := FulfillmentMarker{Request: handle}.ToNote(f.self)
	if signed, ok := f.signEmit(marker); ok {
		f.coord.RecordEmitted("marker")
		f.coord.RecordAnswered("marker")
		// Fulfill is best-effort by its own doc (an error means every
		// relay refused); nothing here would change behavior on that
		// error besides what the coordination bookkeeping above already
		// recorded the attempt as.
		_ = f.conn.Fulfill([]Note{signed}, request.SeenOn)
	}
	err := f.conn.FulfillOn(send, targets, prefer)
	if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
		log.Printf("coord: fetch fulfilled from=%s handle=%s ids=%d targets=%v err=%v\n",
			shortID(fr.From), fr.Handle, len(send), targets, err)
	}
	if f.serveQueue != nil {
		f.serveQueue.End(fr.From, AskContent, queueClass)
	}
	if err != nil {
		// Every endpoint's send failed (FulfillOn errors only when
		// sent == 0; a partial success is a delivered fetch): nothing
		// was served, so no ledger row — a failed delivery is not
		// contribution — and no charge either, since the requester's
		// window should not remember bytes it never received. The
		// handle stays claimed and no reject is sent: this fulfiller
		// tried and failed, and the requester's own cap/timeout
		// machinery owns the recovery, same as a crash mid-delivery
		// would. Loud, because a silently failed delivery is
		// indistinguishable from an absent holder on the requester's
		// side — the relay-run harness chased this as a missing-post
		// bug for an hour before the rate-limit rejections surfaced.
		log.Printf("coord: fetch delivery failed from=%s handle=%s ids=%d targets=%v last=%v\n",
			shortID(fr.From), fr.Handle, len(send), targets, err)
		f.refund(booked)
		// The fetchKey claim releases too: it exists to collapse
		// re-asks while a fill is OUTSTANDING, and a delivery that
		// produced nothing is not a fill — suppressing the next ask
		// for the same ids would leave the gap closed by nobody
		// until the TTL expired (the relay-amnesia scenario's finding:
		// post-wipe re-asks all read "already-served" while every
		// delivery failed, and the follower's recovery starved).
		f.releaseFetch(fetchKey(fr))
		f.coord.RecordDeclined("delivery-failed")
		return false
	}
	f.coord.RecordServed(fr.From, len(send))
	// The ledger row (ticket 05): one record per delivered fetch, naming
	// the served ids. The delivery is matched to a want by construction
	// — OnFetch only runs on requests peers published — so this is the
	// verifiable serving the contribution axis counts. A truncated
	// delivery names only what went out: a welcome fetch that got 5 of
	// 40 ids must not read in the ledger as 40 served.
	if f.recordServing != nil {
		served := make([]string, len(send))
		for i, n := range send {
			served[i] = n.ID
		}
		f.recordServing(fr.From, served)
	}
	// The participation row (relays-as-trackers ticket 05): the same
	// delivered fetch as an event-plane out row, with the bytes that
	// actually went out — the amounts are what moved, not what was asked.
	f.recordParticipation(ParticipationRecord{
		Peer:      fr.From,
		Direction: ParticipationOut,
		Plane:     ParticipationPlaneEvent,
		Items:     len(send),
		Bytes:     notesBytes(send),
	})
	if f.observeServing != nil {
		for _, booking := range booked {
			f.observeServing(ServeObservation{
				Requester: fr.From, Resource: booking.request.Resource, Class: AskContent,
				Direction: "out", Items: booking.used.Items, Bytes: booking.used.Bytes,
				RuleID: booking.decision.RuleID, Reason: booking.decision.Reason,
			})
		}
	}
	return true
}

// RecordMarker folds a peer's fulfillment marker into the per-fetch count so the
// cap check can see how many peers are already delivering — but only from
// requesters this node has actually served before (relays-as-trackers
// ticket 07): the marker cap is an amplification bound, and a set of
// sybils we have never served must not be able to fill it and suppress a
// real deliverer. An unproven sender's marker is still recorded as a
// received event; it just does not advance the cap. The served set is
// bounded like the answered ledger, oldest evicted.
func (f *Fulfiller) RecordMarker(note Note) {
	m, ok := ParseMarker(note)
	if !ok {
		return
	}
	if !f.intake.allowIntake(m.From) {
		f.coord.RecordDeclined("marker-intake-budget")
		return
	}
	f.coord.RecordReceived("marker")
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.mkStateLocked(m.Request)
	if st.markers == nil {
		st.markers = make(map[string]struct{})
	}
	if _, served := f.servedRequesters[m.From]; served {
		st.markers[m.From] = struct{}{}
	}
}

// noteServedRequester records that this node completed a delivery to
// requester, admitting their future markers to the cap arithmetic. Called
// from the delivery path, under mu.
func (f *Fulfiller) noteServedRequester(requester string) {
	if f.servedRequesters == nil {
		f.servedRequesters = make(map[string]struct{})
	}
	if _, known := f.servedRequesters[requester]; !known {
		f.servedOrder = append(f.servedOrder, requester)
	}
	f.servedRequesters[requester] = struct{}{}
	for len(f.servedRequesters) > maxAnswered && len(f.servedOrder) > 0 {
		oldest := f.servedOrder[0]
		f.servedOrder = f.servedOrder[1:]
		delete(f.servedRequesters, oldest)
	}
}

// RecordHave folds a peer's discovery response into our per-request id memory so
// our own delta-suppression does not re-announce ids a peer already announced.
func (f *Fulfiller) RecordHave(note Note) {
	h, ok := ParseHave(note)
	if !ok {
		return
	}
	// The consumer-level dedup, the requester's mirror: the same Have
	// through several legs must not re-spend the sender's intake budget.
	if !f.haveDedup.firstTime(note.ID) {
		return
	}
	if !f.intake.allowIntake(note.Author.Node.Pubkey) {
		f.coord.RecordDeclined("have-intake-budget")
		return
	}
	f.coord.RecordReceived("have")
	f.recordHave(h.Request, h.Request, h.IDs)
}

// RecordReject notes that a peer has already rejected a fetch handle on transport
// grounds, so we suppress our own duplicate rejection — one alternative is enough.
func (f *Fulfiller) RecordReject(note Note) {
	r, ok := ParseFetchReject(note)
	if !ok {
		return
	}
	f.coord.RecordReceived("reject")
	f.mu.Lock()
	f.mkStateLocked(r.Request).rejected = true
	f.mu.Unlock()
}

// ask is the serving question for one request, at one rung.
//
// With a policy installed it is the policy's answer, unchanged — including its
// Reason, which is what reaches the snapshot, so the panel says what the gate
// decided rather than a label this file invented for it.
//
// With none installed the no-policy posture answers (legacyServing describes
// it): the pre-ticket node had no byte cap for anybody and never gated a
// hint, so its yes is an uncapped, locations-open yes — turning it into a
// capped, silent yes would be a behaviour change hidden inside a refactor.
// (The old numeric trust gate that used to share this seam is deleted: no
// caller ever installed its oracle — both constructors passed nil, 0 — and
// the float could not tell "never heard of you" from "you behave badly"
// anyway.)
func (f *Fulfiller) ask(request ServeRequest) Decision {
	if f.serve != nil {
		return f.serve.Decide(request)
	}
	return legacyServing(request)
}

// discoveryAsk preserves the owner's legacy open-want posture only for the
// legacy classifier. Managed sharing rules own their discovery answer.
func (f *Fulfiller) discoveryAsk(request ServeRequest) Decision {
	decision := f.ask(request)
	if !decision.PolicyManaged {
		decision.Locations = true
	}
	return decision
}

// charge books this fetch against the requester's welcome window and returns the
// notes that fit, plus the part of the booking still spent when the call returns
// — which is what a failed delivery hands back through refund.
//
// Nothing else in OnFetch spends. That is the whole reason Reserve is a separate
// call on a separate interface rather than a side effect of Decide: a request
// declined for transport reasons, or beaten to the handle by a faster peer, or
// backed off by the fulfiller cap, must leave its requester's window untouched,
// and this call site is after every one of those reasons.
//
// A trusted requester — or any policy that capped nothing — takes the first
// branch and touches no bookkeeping at all; Fit still runs on it, so there is one
// delivery path rather than two that could drift.
type allowanceBooking struct {
	request  ServeRequest
	decision Decision
	used     Allowance
	reserved bool
}

// charge evaluates and reserves each note independently. One fetch may cross
// authors, tags, or protection boundaries; using one broad decision for all of
// them would serve the wrong objects under the wrong rule's allowance.
func (f *Fulfiller) charge(requester string, held []Note) ([]Note, []allowanceBooking) {
	send := make([]Note, 0, len(held))
	bookings := make([]allowanceBooking, 0, len(held))
	for _, note := range held {
		request := ServeRequest{Requester: requester, Class: AskContent, Resource: ResourceFromNote(note)}
		decision := f.ask(request)
		if decision.Verdict == VerdictDistrusted || decision.Content.IsZero() {
			continue
		}
		request.DecisionRuleID = decision.RuleID
		candidate := []Note{note}
		var delivered []Note
		reserved := false
		if f.meter == nil || decision.Content.Uncapped() {
			delivered = decision.Content.Fit(candidate)
		} else {
			granted := f.meter.Reserve(request, 1, noteBytes(note))
			delivered = granted.Fit(candidate)
			reserved = !granted.Uncapped()
			used := Allowance{Items: len(delivered), Bytes: notesBytes(delivered)}
			f.meter.Release(request, granted.Items-used.Items, granted.Bytes-used.Bytes)
		}
		used := Allowance{Items: len(delivered), Bytes: notesBytes(delivered)}
		if used.IsZero() {
			continue
		}
		send = append(send, delivered...)
		bookings = append(bookings, allowanceBooking{request: request, decision: decision, used: used, reserved: reserved})
	}
	return send, bookings
}

// refund returns bookings whose bytes never went out. Each reservation retains
// its matched rule, so a live policy edit during delivery cannot refund into a
// different rule's pool.
func (f *Fulfiller) refund(booked []allowanceBooking) {
	if f.meter == nil {
		return
	}
	for _, booking := range booked {
		if booking.reserved && !booking.used.IsZero() {
			f.meter.Release(booking.request, booking.used.Items, booking.used.Bytes)
		}
	}
}

// filterDiscovery applies policy to each resolved object before a Have reveals
// it. Search hooks may return public directory IDs with no note row; those use
// the broad directory decision and still pass through per-item byte policy later.
func (f *Fulfiller) filterDiscovery(requester string, ids []string) []string {
	byID := make(map[string]Note)
	for _, note := range f.store.Snapshot() {
		byID[note.ID] = note
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		note, ok := f.store.Get(id)
		if !ok {
			note, ok = byID[id]
		}
		request := BareServeRequest(requester, AskLocation)
		if ok {
			request.Resource = ResourceFromNote(note)
		}
		if f.discoveryAsk(request).Locations {
			out = append(out, id)
		}
	}
	return out
}

// heldNotes returns the stored notes for the requested ids that we actually hold.
// Delivered verbatim, so each carries its original Raw bytes.
func (f *Fulfiller) heldNotes(ids []string) []Note {
	var out []Note
	for _, id := range ids {
		if n, ok := f.store.Get(id); ok {
			out = append(out, n)
		}
	}
	return out
}

// serveTransport picks the first requested transport we can both dial and route to
// a delivery target. It returns the chosen single-transport preference (nil when
// the request names none) and whether delivery is possible at all.
func (f *Fulfiller) serveTransport(prefer []Transport, targets []string) ([]Transport, bool) {
	if len(prefer) == 0 {
		// No preference: deliver over whatever the targets' addresses allow.
		return nil, len(f.conn.resolveEndpoints(targets)) > 0
	}
	for _, t := range prefer {
		if !f.conn.view.TransportUsable(t) {
			continue
		}
		if len(f.conn.resolveEndpointsOn(targets, []Transport{t})) > 0 {
			return []Transport{t}, true
		}
	}
	return nil, false
}

// rejectFetch publishes a transport-negotiation rejection for a fetch we hold
// content for but cannot route, unless a peer already rejected the same handle.
// Like every answer, it goes only to the relay(s) the fetch was seen on.
func (f *Fulfiller) rejectFetch(handle string, seenOn []string) {
	if !f.claimReject(handle) {
		return // a peer already offered an alternative for this handle
	}
	reject := FetchReject{Request: handle, Supported: f.usableTransports()}.ToNote(f.self)
	if signed, ok := f.signEmit(reject); ok {
		f.coord.RecordEmitted("reject")
		f.coord.RecordAnswered("reject")
		// Same best-effort shape as sendOrReject's marker publish above:
		// Fulfill only errors when every relay refused the send.
		_ = f.conn.Fulfill([]Note{signed}, seenOn)
	}
}

// signEmit routes one outgoing coordination note through SignNote. ok
// reports whether the note may be emitted at all: a set Signer that
// fails to sign drops the note with a log rather than publishing bytes
// the dialer will refuse; a nil Signer passes the note through unsigned
// (the legacy test posture documented on the field).
func (f *Fulfiller) signEmit(note Note) (Note, bool) {
	if f.Signer == nil {
		return note, true
	}
	signed, err := SignNote(f.Signer, note)
	if err != nil {
		log.Printf("network: fulfiller: %v", err)
		return Note{}, false
	}
	return signed, true
}

// usableTransports lists the transports this responder can currently deliver over,
// filling a FetchReject so the requester can re-issue over a compatible one.
func (f *Fulfiller) usableTransports() []Transport {
	var out []Transport
	for _, t := range allTransports {
		if f.conn.view.TransportUsable(t) {
			out = append(out, t)
		}
	}
	return out
}

// mkStateLocked returns handle's coordination state, creating it if absent, and
// stamps touched so any mutation keeps the handle alive for a full ServeTTL. The
// caller must hold f.mu.
func (f *Fulfiller) mkStateLocked(handle string) *handleState {
	st := f.states[handle]
	if st == nil {
		st = &handleState{}
		f.states[handle] = st
	}
	st.touched = time.Now()
	return st
}

// undiscovered filters ids down to those not already announced for handle,
// and not announced for the want's content identity under any earlier
// handle — the cross-handle half is what makes a re-ask advance instead of
// repeating the same prefix (see the announced ledger's comment).
func (f *Fulfiller) undiscovered(handle, contentKey string, ids []string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.states[handle]
	if st != nil && st.haveSeen != nil {
		var out []string
		for _, id := range ids {
			if _, seen := st.haveSeen[id]; !seen {
				out = append(out, id)
			}
		}
		ids = out
	}
	seen := f.announced[contentKey]
	if len(seen) == 0 {
		return ids
	}
	var out []string
	for _, id := range ids {
		if _, was := seen[id]; !was {
			out = append(out, id)
		}
	}
	return out
}

// undiscoveredHandleOnly filters ids against the per-handle announcement
// set alone. The hook-resolved answers (name search, content search, d-tag)
// use it: their result sets are a responder's own directory view, not an
// inventory delta — a re-ask SHOULD relearn the result, and the
// cross-handle ledger would freeze the answer at its first edition.
func (f *Fulfiller) undiscoveredHandleOnly(handle string, ids []string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.states[handle]
	if st == nil || st.haveSeen == nil {
		return ids
	}
	var out []string
	for _, id := range ids {
		if _, seen := st.haveSeen[id]; !seen {
			out = append(out, id)
		}
	}
	return out
}

// recordHave marks ids as announced for handle, and for the want's content
// identity across handles — the ledger later deltas read.
func (f *Fulfiller) recordHave(handle, contentKey string, ids []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.mkStateLocked(handle)
	if st.haveSeen == nil {
		st.haveSeen = make(map[string]struct{})
	}
	seen := f.announced[contentKey]
	if seen == nil {
		seen = make(map[string]struct{})
		f.announced[contentKey] = seen
		f.announcedOrder = append(f.announcedOrder, contentKey)
	}
	for _, id := range ids {
		st.haveSeen[id] = struct{}{}
		seen[id] = struct{}{}
	}
	// Bounded like every ledger here: the oldest content identity expires
	// first, and a stale entry's cost is one re-announced id the
	// requester already holds (RecordHave's held-check drops it).
	for len(f.announced) > maxAnswered && len(f.announcedOrder) > 0 {
		oldest := f.announcedOrder[0]
		f.announcedOrder = f.announcedOrder[1:]
		delete(f.announced, oldest)
	}
}

// claim records that we are answering a fetch handle, returning false if we were.
func (f *Fulfiller) claim(handle string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.mkStateLocked(handle)
	if st.served {
		return false
	}
	st.served = true
	return true
}

// maxAnswered bounds the served-request memory (relay-robustness ticket
// 03): a FIFO of the most recent request identities, evicted oldest-first,
// so a flood of distinct fresh asks cannot grow the set without limit —
// the same shape as the sim's bounded seen-set.
const maxAnswered = 4096

// fetchKey is the content identity of a fetch request: requester, named
// ids, and asked-for transports, each order-normalized so a re-ask of the
// same gap keys the same however its lists were assembled. It excludes the
// handle and event id on purpose — issueFetch mints a fresh one of each per
// sweep, so those distinguish every re-ask rather than collapsing it — and
// it includes From on purpose, so two requesters wanting the same note are
// each served. Transports are in the key because a re-issue over an
// untried transport after a FetchReject is a genuinely different ask, and
// transport negotiation must stay open.
//
// The key is hashed before it becomes a map key or a ledger row
// (relays-as-trackers ticket 07): the raw material is attacker-shaped
// (handles and id strings a hostile peer chooses), and the ledger's key
// space is bounded memory only when the keys are fixed-length. The hash is
// over the canonical form above, so two spellings of one ask still collide
// the way the dedupe needs.
func fetchKey(fr FetchRequest) string {
	ids := append([]string(nil), fr.IDs...)
	slices.Sort(ids)
	trs := make([]string, len(fr.Transports))
	for i, t := range fr.Transports {
		trs[i] = strconv.Itoa(int(t))
	}
	slices.Sort(trs)
	raw := fr.From + "\x00" + strings.Join(ids, ",") + "\x00" + strings.Join(trs, ",")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// claimFetch records that this fetch request's content has been answered,
// reporting false when an identical ask was served less than AnswerTTL
// ago — the suppression of finding RL-S 7's re-serving loop. A hit does not
// refresh the memory: it ages from the serve that earned it, so a
// persistent re-ask cannot hold a gap unserved forever. After AnswerTTL the
// gap is still open on the requester's side, which means the answer was
// really lost, and the ask is served again. Like the per-handle claim, a
// claim here survives a failed delivery: this fulfiller tried and failed,
// and the requester's own sweep owns the recovery — at worst after
// AnswerTTL.
func (f *Fulfiller) claimFetch(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	if at, ok := f.answered[key]; ok && now.Sub(at) < f.AnswerTTL {
		return false
	}
	if _, fresh := f.answered[key]; !fresh {
		f.answerOrder = append(f.answerOrder, key)
	}
	f.answered[key] = now
	for len(f.answered) > maxAnswered && len(f.answerOrder) > 0 {
		oldest := f.answerOrder[0]
		f.answerOrder = f.answerOrder[1:]
		delete(f.answered, oldest) // a queue entry already expired from the map: no-op
	}
	return true
}

// releaseFetch drops one fetchKey claim whose delivery produced
// nothing — the suppression exists to collapse re-asks while a fill is
// outstanding, and a failed delivery is not a fill. Without this, the
// first post-failure re-ask reads "already-served" for the whole TTL
// while the gap it names stays open (the relay-amnesia scenario's
// starved follower recovery).
func (f *Fulfiller) releaseFetch(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.answered, key)
}

// wantKey is a discovery want's content identity for the answer budget: the
// requester plus every filter field that changes the answer set, each list
// sorted so the same gap in another order is the same want. The handle and
// the event id are deliberately OUT — a sweep mints a fresh pair per re-ask
// by design, and keying on them would split one gap into a new want per
// sweep, which is exactly the amplification this key exists to see through.
// Pagination (Since/Until/Limit) is out for the same reason a second time:
// re-asking the same gap with a moved cursor is the same gap, and a budget
// you widen by paginating is not one.
func wantKey(w WantList) string {
	field := func(ss []string) string {
		out := append([]string(nil), ss...)
		slices.Sort(out)
		return strings.Join(out, ",")
	}
	kinds := make([]string, len(w.Kinds))
	for i, k := range w.Kinds {
		kinds[i] = strconv.Itoa(k)
	}
	return w.From + "\x00" + field(w.IDs) + "\x00" + field(w.Authors) + "\x00" +
		field(kinds) + "\x00" + field(w.Tags) + "\x00" + field(w.RefEvents) + "\x00" +
		field(w.RefPubkeys) + "\x00" + w.DTag + "\x00" + w.Query
}

// fieldJoin is the sorted-join the ledger keys share.
func fieldJoin(ss []string) string {
	out := append([]string(nil), ss...)
	slices.Sort(out)
	return strings.Join(out, ",")
}

// haveLedger is the discovery phase's per-want answer budget
// (BudgetHaveAnswersPerWantPerRelay, ticket 07): how many Haves one want has
// drawn from this node on one relay inside the current AnswerTTL window.
type haveLedger struct {
	spent map[haveKey]*haveSpend
	// order is the FIFO eviction order, bounded by the same maxAnswered the
	// fetch memory shares: one number for how much coordination history this
	// node keeps.
	order []haveKey
}

// haveKey is one (want identity, relay) pair: the audience one Have costs.
// The relay is in the key because the emission the budget binds happens per
// destination — a want heard on two relays is two answers on the wire, and
// silencing the second relay's first ask would read as a saving only on
// paper.
type haveKey struct {
	want  string
	relay string
}

// haveSpend is the window's tally: answers given, and when the window
// started. The fetch-phase rule holds — a hit never refreshes; only expiry
// (or the prune pass) reopens the window.
type haveSpend struct {
	count int
	at    time.Time
}

// claimHaves spends one Have per relay in seenOn that still has budget for
// this want, returning the audience the answer may go to. A want whose
// window is spent on every relay it was seen on gets an empty audience and
// is declined by the caller; budget is per key, so a relay hearing the want
// for the first time is answered however stormed the others are.
func (l *haveLedger) claimHaves(want string, seenOn []string, now time.Time, ttl time.Duration, budget int) []string {
	if l.spent == nil {
		l.spent = make(map[haveKey]*haveSpend)
	}
	var out []string
	for _, relay := range seenOn {
		key := haveKey{want: want, relay: relay}
		sp, ok := l.spent[key]
		if ok && now.Sub(sp.at) >= ttl {
			delete(l.spent, key)
			ok = false
		}
		if !ok {
			sp = &haveSpend{at: now}
			l.spent[key] = sp
			l.order = append(l.order, key)
			for len(l.order) > maxAnswered {
				drop := l.order[0]
				l.order = l.order[1:]
				delete(l.spent, drop) // already aged out of the map: a no-op
			}
		}
		if sp.count >= budget {
			continue
		}
		sp.count++
		out = append(out, relay)
	}
	return out
}

// prune drops windows old enough that a re-ask would be answered again, run
// from the fulfiller's one aging pass so "one bounded answer per window" and
// "forget the window" cannot drift apart.
func (l *haveLedger) prune(now time.Time, ttl time.Duration) {
	for key, sp := range l.spent {
		if now.Sub(sp.at) >= ttl {
			delete(l.spent, key)
		}
	}
}

// claimHaves takes the fulfiller lock around the ledger: the budget is
// coordination memory like the rest.
func (f *Fulfiller) claimHaves(want string, seenOn []string, now time.Time) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.haves.claimHaves(want, seenOn, now, f.AnswerTTL, BudgetHaveAnswersPerWantPerRelay)
}

// claimReject records that we are rejecting a fetch handle, returning false if a
// rejection for it was already seen or sent.
func (f *Fulfiller) claimReject(handle string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.mkStateLocked(handle)
	if st.rejected {
		return false
	}
	st.rejected = true
	return true
}

// markerCount is the number of distinct peers seen delivering a fetch handle.
func (f *Fulfiller) markerCount(handle string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if st := f.states[handle]; st != nil {
		return len(st.markers)
	}
	return 0
}

// jitter returns a wait uniformly in [0, JitterMax).
func (f *Fulfiller) jitter() time.Duration {
	if f.JitterMax <= 0 {
		return 0
	}
	return time.Duration(f.rng(int64(f.JitterMax)))
}

// Start launches the housekeeping loop in the background.
func (f *Fulfiller) Start() error {
	if f.tick == nil {
		f.tick = time.NewTicker(f.ServeTTL)
	}
	go f.Loop()
	return nil
}

// Loop prunes expired coordination memory on every tick until Stop.
func (f *Fulfiller) Loop() {
	for {
		select {
		case <-f.done:
			return
		case now := <-f.tick.C:
			f.prune(now)
		}
	}
}

// prune drops per-request coordination state untouched for a full ServeTTL,
// bounding memory. One loop covers every dimension: markers, discovery ids, and
// the served/rejected flags all live in one handleState aged by its touched time.
// The served-request memory (answered) ages on its own AnswerTTL — it must
// outlive a sweep period, not a coordination round — and the FIFO queue is
// compacted against the map so it cannot accumulate entries whose keys have
// already aged out.
func (f *Fulfiller) prune(now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for handle, st := range f.states {
		if now.Sub(st.touched) >= f.ServeTTL {
			delete(f.states, handle)
		}
	}
	for key, servedAt := range f.answered {
		if now.Sub(servedAt) >= f.AnswerTTL {
			delete(f.answered, key)
		}
	}
	keep := f.answerOrder[:0]
	for _, key := range f.answerOrder {
		if _, ok := f.answered[key]; ok {
			keep = append(keep, key)
		}
	}
	f.answerOrder = keep
	// The have budget ages on the one AnswerTTL for the same reason, same
	// sentence: a capped answer per window means this node also forgets the
	// window, or the cap becomes a ban.
	f.haves.prune(now, f.AnswerTTL)
	// The cross-handle delta ledger ages the same way: an entry that
	// outlived the window would read as "nothing new" forever for a
	// requester whose re-asks legitimately start over after the budget's
	// own expiry — the ledger's whole point is advancing a repeat inside
	// a live exchange, not remembering it across windows.
	for key := range f.announced {
		delete(f.announced, key)
	}
	f.announcedOrder = f.announcedOrder[:0]
}

// Stop signals Loop to exit.
func (f *Fulfiller) Stop() error {
	close(f.done)
	// Same runtime-timer leak the Backfill fix covers: stop the ticker.
	if f.tick != nil {
		f.tick.Stop()
	}
	return nil
}
