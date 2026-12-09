package network

import (
	"os"

	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Gap is a hole in the history we hold, discovered from the note store: either
// referenced notes we point at but do not have (thread completion) or a per-author
// cursor for fetching older posts (profile backfill).
type Gap struct {
	// IDs are referenced note ids not present in the store (dangling thread refs).
	IDs []string
	// Authors are authors we want deeper history for; Until is the cursor to fetch
	// older than. Set together for a profile backfill gap.
	Authors []string
	Until   time.Time
	// RelayHints are thread-home relays to prefer when fetching, taken from where
	// the notes that referenced the gap were seen.
	RelayHints []string
	// Explicit Shelf asks preserve kind and tag scope. IncludeCursorSecond opts
	// into the contract that rediscovery includes the entire same-second cohort;
	// automatic profile paging retains its legacy older-than behavior.
	Kinds               []int
	Tags                []string
	IncludeCursorSecond bool
}

// toFilter turns a gap into a historical query.
func (g Gap) toFilter() Filter {
	return Filter{
		IDs:        g.IDs,
		Authors:    g.Authors,
		Kinds:      g.Kinds,
		Tags:       g.Tags,
		Until:      g.Until,
		RelayHints: g.RelayHints,
		Mode:       QueryHistorical,
	}
}

// DetectGaps scans the store and returns the history holes worth filling:
//
//   - one gap listing every referenced-but-missing note id (dangling ReplyTo /
//     Root refs), with the thread-home relay hints of the notes that referenced
//     them, so thread completion fetches where the thread lives;
//   - one gap per author, cursored at the oldest note we hold for them, for
//     paging older history.
//
// The result is deterministic (ids and authors sorted) so callers and tests see a
// stable order.
func DetectGaps(store ContentSource) []Gap {
	notes := store.Snapshot()

	missing := make(map[string]struct{})
	hints := make(map[string]struct{})
	oldest := make(map[string]time.Time)

	// The full-cache walk keeps Snapshot deliberately (perf-hardening
	// ticket 04): the walk needs every note's refs AND re-enters the
	// store with Has per ref — a streaming callback that re-enters a
	// lock-holding walk deadlocks, and the copy is intrinsic to a
	// whole-cache consumer anyway.
	for _, n := range notes {
		for _, ref := range refIDs(n) {
			if ref != "" && !store.Has(ref) {
				missing[ref] = struct{}{}
				for _, id := range n.SeenOn {
					hints[id] = struct{}{}
				}
				if n.ReplyTo != nil {
					for _, id := range n.ReplyTo.RelayHints {
						hints[id] = struct{}{}
					}
				}
			}
		}
		if pk := n.Author.Node.Pubkey; pk != "" {
			if t, ok := oldest[pk]; !ok || n.Timestamp.Before(t) {
				oldest[pk] = n.Timestamp
			}
		}
	}

	var gaps []Gap
	if len(missing) > 0 {
		gaps = append(gaps, Gap{IDs: slices.Sorted(maps.Keys(missing)), RelayHints: slices.Sorted(maps.Keys(hints))})
	}
	for _, pk := range slices.Sorted(maps.Keys(oldest)) {
		gaps = append(gaps, Gap{Authors: []string{pk}, Until: oldest[pk]})
	}
	return gaps
}

// refIDs returns the note ids n references: its reply parent and thread root.
func refIDs(n Note) []string {
	if n.ReplyTo == nil {
		return nil
	}
	return []string{n.ReplyTo.ID, n.ReplyTo.Root}
}

// Backfill is a BackgroundService that reconstructs missing history in the
// background so foreground reads stay snappy. It is also the requester side of the
// two-phase content-request protocol (docs/nips/content-requests.md). On each slow
// tick it detects gaps and fills them:
//
//   - Layer 1 (relay-first): a historical Query by id/author, paginating older
//     via a shrinking Until, results merged into the store;
//   - Layer 2 (relay fetch request): for ids still missing after Layer 1 — ids we
//     can name — a FetchRequest (kind 21004) asks WoT peers to publish them
//     verbatim onto an agreed relay.
//
// Reply discovery — "does anyone have replies to this?" — is not gap-detectable
// (we do not know the reply ids), so it is triggered explicitly via RequestReplies,
// which publishes a discovery want-list (kind 30008). Peers answer with Have (kind
// 21003); RecordHave accumulates the newly-learned ids, and the next sweep fetches
// the ones we still lack. A peer that cannot serve our transports answers with a
// FetchReject (kind 21005); RecordReject re-issues the fetch over a transport it
// does support.
type Backfill struct {
	conn  *ConnectionManager
	store ContentSource
	// heldSource, when set, is what "do we hold this id" consults: the
	// durable store, not the delivery cache. The cache holds wire-delivered
	// notes the node's storage filter may have declined — answering held
	// for those silences the Have/fetch recovery for exactly the ids the
	// node chose not to keep.
	heldSource ContentSource

	// followSource reads the followed pubkeys fresh at each sweep - the
	// freshness rotation's roster. Nil keeps the rotation off (the
	// pre-feature shape: the watermark and the live tail only).
	followSource func() []string
	// freshnessCursor is the rotation's position in the follow list.
	// In-memory by design: a boot restarts the rotation from the top,
	// which only re-orders whose ask fires first.
	freshnessCursor int
	// tagSource reads the pinned tags fresh at each sweep — the tag
	// plane's maintenance turn (subscription-liveness ticket 06): the
	// tags REQ is a standing replay at stand time, so material that
	// reaches a selected relay after the subscription stood is invisible
	// to it forever. Nil keeps the tag rotation off (the pre-feature
	// shape: the live tags leg only).
	tagSource func() []string
	// tagCursor is the tag rotation's position in the pinned list — the
	// same fair-turn shape the freshness rotation gives the follow
	// roster. In-memory by the same reasoning.
	tagCursor int
	// coFollowers is the follow-roster reconciliation batch's peer
	// source (subscription-liveness ticket 09): the mutual follow
	// edges, supplied by the composition root from its live graph. Nil
	// keeps the batch off — the per-author flow is the only reconciliation.
	coFollowers func() []string
	// followBatchRanAt anchors the batch's window: one pass per
	// FollowReconcileWindow, so a 2-minute sweep does not open frames
	// every tick. In-memory: a restart runs the batch on its first
	// sweep, which is the state the verdicts' own TTL wants.
	followBatchRanAt time.Time
	sink             NoteSink // where relay-fetched notes land; see NoteSink's own doc comment

	// wantOutcomes is the silence-cost measurement (media-webrtc ticket
	// 11, report-only — nothing here changes protocol behavior): which
	// fraction of this node's published wants ever heard a single Have,
	// how long the silent ones burned before the horizon gave up on
	// them, and how many emissions replaced an unanswered want for the
	// same target. The maps key by handle / target key; prunePending
	// bounds them and converts aged-out unanswered wants into the
	// cumulative dead-end counters.
	wantTrackPublished map[string]wantTrack // handle -> target key + published-at
	wantAnswered       map[string]struct{}  // handles that received at least one Have
	wantTargetPending  map[string]struct{}  // target key with an unanswered want outstanding
	// searchWants is the standing-query ledger (the search-visibility
	// ticket): one row per user-initiated explicit search want
	// (RequestContentSearch's Query shape, RequestTagSearch's
	// tags+search-kind shape) that is still out on the network. It is
	// NOT wantTrackPublished re-used — that map is ticket 11's
	// measurement over every emission including the automatic ones, and
	// overloading it would entangle the two lifecycles. Automatic wants
	// never enter this map: a row exists only because a user asked,
	// which is also why every row is cancelable by construction.
	// Responders records who actually answered (Have), first-observation
	// wins per pubkey.
	searchWants        map[string]searchWant // handle -> live user-initiated search want
	wantDeadEnd        int                   // aged out with zero Haves (cumulative)
	wantDeadEndWait    time.Duration         // total publish→dead-end time burned (cumulative)
	wantReissued       int                   // emissions that replaced an unanswered want for the same target
	wantTotalPublished int                   // every emitted want, cumulative (ticket 11)
	wantTotalAnswered  int                   // every want that ever heard a Have, cumulative (ticket 11)
	// onWantRetracted fires after a Retracted edition for one of this
	// node's own published handles leaves the queue (the response lease's
	// release half, subscription-liveness ticket 08): the composition root
	// points it at ConnectionManager.CompleteResponse so the durable
	// response-journal rows for that handle clear with the want itself —
	// the journal is the record of accepted outstanding publications, and
	// a want that no longer stands must not reattach its listeners at the
	// next boot. Nil (tests, hosts without the journal) records nothing.
	// Set/cleared at composition time; read only from reconcile paths.
	onWantRetracted func(handle string)
	// onSearchWantAnswered fires on the FIRST Have that answers one of
	// the searchWants ledger's live user-initiated wants (the
	// search-answer notification, 2026-12-09): the row's "someone is
	// answering" crossing from nobody to somebody is the moment a
	// reader cares about — the notification center row and the search
	// screen's standing menu both key off it. One fire per
	// (handle, pubkey) pair, ever: re-Haves from the same peer are the
	// count's business, not the bell's. Nil (tests, hosts without
	// notifications wired) is silent. Fired from RecordHave's ledger
	// update on the thread that takes b.mu — keep the callback
	// non-blocking (the composition root's is a store write plus a
	// live forward, no wire work).
	onSearchWantAnswered func(handle, query, pubkey string)
	// wantOrigins resolves the relays a referenced event was observed on
	// (the note_origins rows the node's own deliveries wrote). A
	// RefEvents-shaped want stamped with its root's hints lands on the
	// thread home — the hub the replies actually live on — instead of
	// only the requester's own audience, which is the routing the
	// durable thread watch's recovery needs (subscription-liveness
	// ticket 03). Nil keeps the plain audience plan.
	wantOrigins func(ctx context.Context, noteID string) ([]string, error)
	// onWantPublished is the same seam's publish half: it fires after a
	// signed want edition was emitted (accepted or queued) so the broker
	// learns the handle it must listen for; the mark-accepted half rides
	// the queue's publish receipts as before. Nil keeps the plain
	// emission path.
	onWantPublished func(handle string)

	// recordPeerServe is the people-discovery serve-evidence hook
	// (ticket 01); see SetPeerServeRecorder. Guarded by b.mu like the
	// other put-time recorders.
	recordPeerServe func(tag, peer string)

	// onNameSearchProfiles is the name-search completion hook
	// (user-search fix 2026-11-22): fired when a Have answering one of
	// OUR name-search wants names the kind-0 authors. The composition
	// root points it at a recent-mode profile-metadata query — the
	// fetch handshake's verbatim publish dies on the requester's pump
	// watermark for any profile older than the session, and the search
	// result must not depend on that. nil (tests) records nothing.
	onNameSearchProfiles func(query string, authors []string)

	self  social.Contact
	queue *DeliveryQueue // outbound request publish path

	// Signer signs the coordination notes this component emits. nil
	// leaves them unsigned — a test posture: eventNote-built notes carry
	// no Raw, and wssConn.Publish refuses Raw-less notes by doctrine
	// ("carry, don't transcode", ADR 0006), so an unsigned emission dies
	// at the dialer exactly as it did before this seam existed (the
	// dead-wire bug pkg/hyfsim/signedcoord_test.go guards). The
	// production composition root sets it; see SignNote.
	Signer SignerOfEvents

	// recordServedBy is the contribution ledger's requester-side
	// attribution hook: when a fulfillment marker names one of our
	// outstanding fetch handles, it fires with the serving peer and the
	// ids that fetch asked for. Wired from the composition root (see
	// SetServedRecorder); nil in tests that do not care about
	// attribution, like Fulfiller's own recordServing.
	recordServedBy func(peer string, ids []string)

	// participationSink is the participation ledger's writer
	// (relays-as-trackers ticket 05): fired for the requester-side
	// verified events this component observes — a marker's served fetch
	// (event plane, in) and a Have answering one of our own tracked wants
	// (relay plane, in). Wired from the composition root (see
	// SetParticipationSink); nil in tests that do not care.
	participationSink func(record ParticipationRecord)

	// deliveredPeers is the set of peers with a verified completed
	// delivery to this node (relays-as-trackers ticket 07): a marker or a
	// Have from a peer in this set is honored immediately; one from an
	// unknown peer must prove itself (the marker's ids arriving). Bounded
	// at maxAnswered, oldest evicted; deliveredOrder is the FIFO for that
	// bound.
	deliveredPeers map[string]struct{}
	deliveredOrder []string
	// pendingClaims is the unproven marker claims waiting for their ids
	// to arrive (relays-as-trackers ticket 07). Bounded at maxAnswered;
	// pendingOrder keeps insertion order so the bound evicts the oldest
	// claim first instead of a random map pick.
	pendingClaims map[string]pendingClaim
	pendingOrder  []string
	// intake is the per-sender coordination-event budget
	// (relays-as-trackers ticket 07). nil-safe at every call site.
	intake *IntakeLimiter
	// haveDedup is the consumer-level note-ID dedup: several legs can
	// deliver the same Have to this requester, and a duplicate must not
	// re-spend the sender's intake budget.
	haveDedup *consumerDedup

	// relayRank is the relay-usefulness sink (relays-as-trackers ticket 03):
	// when this node had to go and dig for a note, the relays that actually
	// handed it over get credited, so the next coverage plan prefers them.
	// Wired from the composition root (see SetRelayRanker); a nil *RelayRanker
	// is nil-receiver-safe, which is every test and every host that is not
	// measuring — today's ranking, unchanged.
	relayRank *RelayRanker

	// coord is the diagnostics recorder (ticket 08): every request this node
	// emits and every answer it folds in reports there. Defaults to
	// (*NetState)(nil), the nil-receiver-safe zero, so the calls below are
	// unconditional.
	coord CoordRecorder

	// savedArticles is the wiki library's optional sibling read (relays-
	// as-trackers ticket 19): the saved/bookmarked articles whose missing
	// revisions DetectGaps cannot see on its own (a saved-but-unheld
	// article leaves no note in the store to scan refs from). Nil (the
	// default, and what every composition root leaves until it wires one)
	// skips this gap-detection leg entirely — the pre-ticket-19 behavior,
	// unchanged. Set via SetSavedArticles.
	savedArticles SavedArticleSource

	// requestHistory is the optional durable completion ledger (ticket 23).
	// Nil preserves all live behavior while making history unavailable, the same
	// optional-dependency posture as savedArticles. The composition root wires
	// the SQL implementation without this package importing repository.
	requestHistory RequestHistoryStore

	// subWants is the notice-subscription want ledger's optional seam
	// (notification-forwarding ticket 03): the persisted subscriptions whose
	// persistent kind:30008 wants Backfill publishes once per change and
	// retracts on unsubscribe. Nil (the default) skips the leg entirely,
	// same posture as savedArticles. Set via SetSubscriptionWants.
	subWants SubscriptionWantLedger
	// subWantsMu serializes RefreshSubscriptionWants across its two callers
	// (the sweep and the subscription-change hook on op goroutines); it is
	// the reconcile's own mutex, never held with b.mu.
	subWantsMu sync.Mutex

	// noticeAcks is the subscriber half of the negotiation loop
	// (notification-forwarding ticket 05): subject (ClaimDTag key) →
	// claimant → when that claimant's SubscriptionAck for the subject was
	// last received here. It is the coverage evidence the designated set
	// is built from: up to NoticeDesignatedForwarders distinct claimants
	// whose ack is fresh — where fresh borrows the family's presence rule,
	// so an ack stays credible while the claimant's presence keeps
	// flowing and goes stale with it (see freshNoticeClaimants). In-memory
	// by construction: the evidence is about a live relationship, and a
	// restart without acks costs at most one renegotiation window per
	// subject. Bounded at noticeAckBound entries, oldest evicted.
	// Guarded by b.mu.
	noticeAcks map[string]map[string]time.Time
	// noticePresence is the presence-freshness read the ack freshness
	// borrows — the view's ForwarderPresenceAt, adapted at the
	// composition root. nil makes an ack stand on its own timestamp for
	// one PresenceFreshnessWindow, which is the correct degradation: the
	// evidence then simply expires instead of riding a liveness signal
	// nobody wired. Set via SetNoticePresenceReader.
	noticePresence func(pubkey string) (time.Time, bool)
	// ackEmission gates ack INGEST per sender at the family's
	// coordination tier (post-notice forwarding ticket 01's budget row):
	// a hostile flood of acks costs its sender the tier, and the
	// designated set never grows from rejected evidence. Never nil —
	// NewBackfill constructs one, the per-component-instance rule
	// EmissionLimiter's own doc pins (kind numbers are globally unique,
	// sharing a limiter across components would cross-count).
	ackEmission *EmissionLimiter
	// noticeAckTrust classifies an ack sender for the gate above
	// (ClassifyTrust's three states). nil reads every sender as
	// VerdictUnknown — metered, never rejected for being a stranger,
	// which is the honest default for a component that holds no trust
	// state of its own. Set via SetNoticeAckTrust.
	noticeAckTrust func(pubkey string) Verdict
	// noticeAckSink (ticket 12) mirrors every recorded ack into the
	// view's ack-backed claim evidence — NetworkView.RecordNoticeAck,
	// adapted at the composition root. The Backfill's designated set and
	// the view's covered-set gate then share one evidence trail: the
	// subscriber's want drew the ack, and the covered set counts the
	// forwarder from the ack without waiting on claims-and-presence
	// ingestion that can starve. nil keeps the ack evidence local to
	// this component (the documented test posture).
	noticeAckSink func(subject NoticeSubject, claimant string, at time.Time)

	// MaxPages caps how many older pages Layer 1 fetches per author gap.
	MaxPages int
	// SweepInterval is the Loop's tick period. Zero (the default, and what
	// every composition root leaves) means the 2-minute cadence Start arms;
	// a positive value only shortens the wait between sweeps, never what a
	// sweep does. It exists for callers whose clock is compressed — hyfsim's
	// scripted relay gates run sweeps in seconds, not minutes.
	SweepInterval time.Duration
	// Transports is our fetch delivery preference, most preferred first. Empty means
	// any transport (the responder delivers over whatever the target relays allow).
	Transports []Transport

	// newHandle generates a fresh correlation handle per request; injectable so
	// tests get deterministic handles. Defaults to a random hex token.
	newHandle func() string

	// tagExpander resolves viewer-accepted tag groups immediately before
	// emission so live subscriptions and later regrouping are both honored.
	tagExpander func(context.Context, string) ([]string, error)

	// authorGapFloors remembers, per author, how deep the automatic
	// author-gap pagination has already read: the Until cursor of the
	// last page walk that found nothing older. DetectGaps re-emits an
	// author gap on every sweep (its oldest map has an entry per held
	// author), so without this memory a roster of N authors costs N
	// historical queries per sweep — at the sim's 200ms sweep that is
	// thousands of AIMD-denied asks per second against one relay, and
	// at the app's 2-minute sweep an hourly roster walk re-reads
	// history nobody asked to extend. A page walk that DID find older
	// material clears the floor (it moved the boundary down; the next
	// sweep may find more), and a floor older than the store's own
	// oldest note for that author likewise re-opens the gap: new
	// material below the floor means there is something left to read.
	// Nil map (tests constructing Backfill directly) keeps the legacy
	// re-ask-every-sweep shape.
	authorGapFloors map[string]time.Time

	// maintenanceGate is the resource policy's read side: the sweep
	// consults it once per tick and skips when the device's posture
	// says the proactive half is off. Nil (every pre-policy caller)
	// keeps the gate always-open — the zero posture IS today's shape,
	// so a nil gate and a Full posture are the same behavior by
	// construction, not by coincidence.
	maintenanceGate func() bool
	// rotationScaleHook is the batch-size half of the same posture:
	// 1 keeps the budgets' shape; a source may halve it in a Quiet
	// posture so a dying battery spreads the rotations' coverage
	// ceiling over more sweeps instead of dropping it. Nil = 1.
	rotationScaleHook func() float64

	mu sync.Mutex
	// wanted are ids peers have announced (via Have) that we do not yet hold; the
	// next sweep issues a fetch for them. Value is when the id was first
	// learned — relays-as-trackers ticket 14's itemized readout needs an
	// age for these the same way the on-demand maps already carry one.
	wanted map[string]time.Time
	// reconciliations are this node's outstanding author reconciliations
	// (network-pooling ticket 09), keyed by handle: the requester half of
	// the frame protocol. One outstanding per (author, peer); the
	// first-responder claimant lock lives on each pending.
	reconciliations map[string]*pendingReconciliation
	// reconciliationVerdicts is the per-author outcome ledger the
	// follow-batch summary reads (subscription-liveness ticket 09): last
	// verdict per author, bounded by the session's own conclusion rate
	// (one entry per reconciled author) and aged out by
	// reconciliationVerdictTTL. Guarded by b.mu like reconciliations.
	reconciliationVerdicts map[string]reconciliationVerdict
	// fetches tracks in-flight fetches by handle, so a FetchReject can re-issue the
	// same ids over the next compatible transport without retrying an exhausted one.
	fetches map[string]*fetchState
	// closedWants tracks this node's own outstanding CLOSED discovery
	// want-lists, keyed by Handle — the retraction rule's bookkeeping
	// (relays-as-trackers ticket 12): once a closed want's target is
	// satisfied (every named id held, or — ticket 19's addition — a
	// revision at the named d-tag held), retractSatisfiedWants supersedes
	// it with a Retracted marker at the same d-tag, so a fulfiller
	// querying the relay after the fact (the offline-catch-up read the
	// parameterized-replaceable move exists for) does not waste effort
	// answering a stale claim. OPEN wants (RequestReplies' RefEvents shape
	// today) are never inserted here — they have no satisfied state to
	// detect, and tracking them would only grow this map forever for no
	// behavioral gain.
	closedWants map[string]closedWant
	// pendingIDs and pendingProfiles are ids/pubkeys a RequestByID/
	// RequestProfile call is chasing on demand — the "still loading" state
	// ticket 13 asks for when a client opens something cold, distinct from
	// sweep's own periodic, unannounced background fetching. Value is when
	// the request was made, so a request that never resolves (peer doesn't
	// have it, network partition, no queue configured) ages out via
	// PendingTTL rather than staying pending forever.
	pendingIDs      map[string]time.Time
	pendingProfiles map[string]time.Time
	// pendingReplies is RequestReplies' on-demand bookkeeping (relays-as-
	// trackers ticket 21), the open-want sibling of pendingIDs/
	// pendingProfiles: parent id -> when asked and how many replies to it
	// were already held then. RequestReplies' own want is open and never
	// reaches a satisfied state on its own (see emitWant's doc comment),
	// so a rise in the reply count past the baseline decides whether the
	// root request actually turned up newly held content. Explicit requests
	// poll this within their bounded wait in addition to ordinary sweeps.
	pendingReplies map[string]replyWait
	// pendingShelves retains the exact author/tag/boundary and original held
	// baseline of each explicit scoped Shelf ask. Coalesced asks reuse these.
	pendingShelves map[shelfScope][]shelfWait
	// onProfileReady and onRepliesReady fire once an on-demand request
	// (RequestProfile/RequestReplies) actually turns up new content —
	// "notify the user so they can return to it" (ticket 21). Nil (the
	// default) means no notification, matching every pre-ticket
	// behavior. A timeout (PendingTTL elapsing with nothing new) never
	// fires these: a notification promises something arrived, and a
	// false promise is worse than silence.
	onProfileReady func(pubkey string, requestedAt time.Time)
	onRepliesReady func(queryID, parentID string, requestedAt time.Time)
	// onShelfReady carries the query ID and author/tag navigation scope of the
	// explicit want whose original held baseline rose.
	onShelfReady func(queryID, author, tag string, requestedAt time.Time)
	// PendingTTL bounds how long pendingIDs/pendingProfiles entries survive
	// without resolving — the same aging-out Fulfiller's own coordination
	// state gets via ServeTTL/prune. Checked both lazily (IsPending/
	// IsProfilePending expire an entry the moment they notice it's stale)
	// and proactively (prunePending, run once per sweep), so memory is
	// bounded even for a caller that requests something and never polls
	// again.
	PendingTTL time.Duration
	// now is injectable so tests can control PendingTTL aging
	// deterministically without a real sleep.
	now func() time.Time

	// wg tracks RequestProfile's background goroutines, so Stop can
	// actually wait for them rather than leaving one running past
	// shutdown with the resources it's using possibly already torn down.
	wg sync.WaitGroup

	tick *time.Ticker
	done chan struct{}

	// inFlight marks an early sweep (sweepNow) currently running, so a
	// burst of Have answers collapses into one fetch round.
	inFlight bool
}

// fetchState is one outstanding FetchRequest: the ids it asked for and the
// transports already tried, so a reject picks the next untried compatible one.
type fetchState struct {
	ids  []string
	sent map[Transport]struct{}
}

// wantTrack is one published want's measurement row (media-webrtc
// ticket 11): the target key (first wanted id, or a prefixed d/e/p
// reference) that re-issues are counted against, and when the want
// went out.
type wantTrack struct {
	target      string
	tags        []string
	publishedAt time.Time
}

// searchWant is one user-initiated search want's live row (the
// search-visibility ticket): the query or tags it asked, when it went
// out, and which peers have answered it so far.
type searchWant struct {
	query       string
	kinds       []int
	tags        []string
	publishedAt time.Time
	// responders maps each answering peer to the moment it was first
	// seen answering this handle; the readout caps the rendered list.
	responders map[string]time.Time
	haveCount  int
}

// replyWait is one outstanding RequestReplies ask's baseline: how many
// replies to Parent this node already held at RequestedAt, so a later
// count above that is unambiguously new content, not a re-count of the
// same replies that were already there.
type replyWait struct {
	queryID     string
	requestedAt time.Time
	baseline    int
}

// closedWant is the bookkeeping retractSatisfiedWants needs to decide
// whether one outstanding closed want (relays-as-trackers ticket 12) is
// satisfied, whichever shape it was emitted as: specific ids (the
// IDs-populated shape every closed want had before ticket 19), or an
// author+d-tag address (a saved wiki article's missing revision, ticket
// 19 — satisfied once any revision at that address is held, not any
// particular event id, since the requester does not know the id in
// advance).
type closedWant struct {
	ids         []string
	author      string
	dTag        string
	requestedAt time.Time
}

// RequestHistoryRetention is the completed-request ledger's count bound. The
// screen is a small diagnostic window, not an analytics warehouse: 200 rows
// cover 100 closed two-id wants or a long sequence of on-demand reads while
// keeping startup schema, writes, and every net.state read predictably small.
// Oldest completions are removed on write; no unbounded cleanup scan is needed.
const RequestHistoryRetention = 200

// RequestHistoryStore is the narrow SQL seam for completed standing requests.
// Primitive/network-owned values keep network below the repository package.
// RecordRequestSatisfaction must apply retention as part of the write path.
type RequestHistoryStore interface {
	RecordRequestSatisfaction(ctx context.Context, entry CompletedRequest, retention int) error
	ListRequestHistory(ctx context.Context, limit int) ([]CompletedRequest, error)
}

// SavedArticleSource lists the local wiki library's saved entries so
// Backfill can detect a missing-revision gap for one the same way it
// detects any other (relays-as-trackers ticket 19). A narrow,
// primitive-typed seam rather than a dependency on the wiki/repository
// packages — network imports neither — resolved as an optional sibling
// the composition root wires in, the same shape as SetRelayRanker.
type SavedArticleSource interface {
	// ListSavedArticles returns every article the local user has saved,
	// whoever authored it, with HasRevision true when this node already
	// holds at least one revision for it.
	ListSavedArticles(ctx context.Context) ([]SavedArticle, error)
	// HasRevision reports whether this node now holds a revision at
	// dTag (author-scoped when set) — the live satisfaction check a
	// closed d-tag want is retracted against. Wiki revisions live in
	// the wiki module's own store, never in Backfill's ContentSource
	// (which excludes them by design — see the Fulfiller's own d-tag
	// searcher for the same exclusion on the answering side), so
	// Backfill cannot answer this itself the way it checks a plain id
	// against its own store.
	HasRevision(ctx context.Context, authorPubkey, dTag string) (bool, error)
}

// SavedArticle is one entry Backfill needs from the wiki library to
// decide whether to ask the network for a missing revision.
type SavedArticle struct {
	AuthorPubkey string
	DTag         string
	HasRevision  bool
}

// NewBackfill creates a backfiller that fills store's gaps over conn,
// landing relay-fetched notes in sink, publishing requests through queue
// as self. store and sink are ordinarily the same *NoteStore (which
// satisfies both); passing a wider ContentSource for store (e.g. a
// MultiSource including a repository-backed source) lets gap detection
// and held-content checks see content sink itself was never told about,
// while fetched notes still land in sink specifically.
func NewBackfill(conn *ConnectionManager, store ContentSource, sink NoteSink, self social.Contact, queue *DeliveryQueue) *Backfill {
	b := &Backfill{
		conn:                   conn,
		store:                  store,
		sink:                   sink,
		self:                   self,
		queue:                  queue,
		MaxPages:               4,
		newHandle:              randomHandle,
		wantTrackPublished:     make(map[string]wantTrack),
		reconciliationVerdicts: make(map[string]reconciliationVerdict),
		wantAnswered:           make(map[string]struct{}),
		deliveredPeers:         make(map[string]struct{}),
		pendingClaims:          make(map[string]pendingClaim),
		authorGapFloors:        make(map[string]time.Time),
		intake:                 NewIntakeLimiter(BudgetIntakePerSenderMinute, 1024),
		haveDedup:              newConsumerDedup(1024),
		wantTargetPending:      make(map[string]struct{}),
		searchWants:            make(map[string]searchWant),
		wanted:                 make(map[string]time.Time),
		closedWants:            make(map[string]closedWant),
		noticeAcks:             make(map[string]map[string]time.Time),
		fetches:                make(map[string]*fetchState),
		pendingIDs:             make(map[string]time.Time),
		pendingProfiles:        make(map[string]time.Time),
		pendingReplies:         make(map[string]replyWait),
		pendingShelves:         make(map[shelfScope][]shelfWait),
		PendingTTL:             10 * time.Minute,
		now:                    time.Now,
		done:                   make(chan struct{}),
		// The counting zero, not a nil interface: see CoordRecorder.
		coord: (*NetState)(nil),
	}
	// The ack gate reads Backfill's own clock, not wall time — a
	// compressed clock (a sim, a test) must compress the ack tier with
	// everything else, and the two clocks disagreeing is a second clock
	// by another name.
	b.ackEmission = NewEmissionLimiter(func() time.Time { return b.now() })
	if conn != nil {
		conn.SetResponseHandler(b.deliverResponse)
	}
	return b
}

// SetTagExpander installs the viewer-local accepted-group resolver. It is
// called on every outgoing tag-scoped want, never for non-tag requests. Passing
// nil restores literal-only behavior. Resolver errors retain literal tags.
// SetFollowSource wires the followed-pubkeys read for the freshness
// rotation - the posts plane's proactive net. Nil keeps the rotation
// off; the watermark and the live tail remain the only checks.
func (b *Backfill) SetFollowSource(src func() []string) {
	b.followSource = src
}

// SetMaintenanceGate wires the resource policy's read side for this
// component: the gate closes and opens the sweep per tick (posture
// changes land within one sweep interval, no restart), and the scale
// hook sizes the rotations' per-sweep asks (1 = the budgets' shape;
// a Quiet posture may halve it). Nil restores the always-open default —
// the pre-policy shape.
func (b *Backfill) SetMaintenanceGate(allowed func() bool, rotationScale func() float64) {
	b.maintenanceGate = allowed
	b.rotationScaleHook = rotationScale
}

// rotationScale asks the posture how many asks one sweep's rotation
// turn may carry. The nil-hook shape is 1.
func (b *Backfill) rotationScale() float64 {
	if b.rotationScaleHook == nil {
		return 1
	}
	return b.rotationScaleHook()
}

func (b *Backfill) SetTagExpander(expander func(context.Context, string) ([]string, error)) {
	b.mu.Lock()
	b.tagExpander = expander
	b.mu.Unlock()
}

// SetCoordRecorder installs the node's diagnostics recorder (ticket 08):
// want-lists and fetch requests this node emits, and the Have / marker /
// reject answers it folds back in, all report there. Pass nil to count
// nothing.
func (b *Backfill) SetCoordRecorder(rec CoordRecorder) {
	if rec == nil {
		b.coord = (*NetState)(nil)
		return
	}
	b.coord = rec
}

// randomHandle returns a fresh random correlation handle for a request, used
// before a signing layer assigns note ids.
func randomHandle() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

const defaultBackfillSweepInterval = 2 * time.Minute

// Start launches Loop in the background.
func (b *Backfill) Start() error {
	if b.tick == nil {
		interval := b.SweepInterval
		if interval <= 0 {
			interval = defaultBackfillSweepInterval
		}
		b.tick = time.NewTicker(interval)
	}
	go b.Loop()
	return nil
}

// Loop runs one backfill sweep per tick until Stop.
func (b *Backfill) Loop() {
	for {
		select {
		case <-b.done:
			return
		case <-b.tick.C:
			// The tick path used to call sweep() directly, bypassing the
			// inFlight guard: a tick landing while a Have-triggered
			// sweepNow sweep was still running ran two sweeps at once,
			// exactly the stacking the guard exists to prevent
			// ("only one sweep" is false for ticks otherwise). sweepNow
			// coalesces instead: a skipped tick's ids are picked up by
			// the running sweep's fetchWanted or the next tick.
			//
			// The resource gate reads once per tick: a closed gate skips
			// the sweep and nothing else — Have-triggered sweepNow calls
			// (a peer answered a want) still run, because serving an
			// explicit ask is not the proactive half the posture gates.
			// Nil gate = always open (the default posture's shape).
			b.tickSweep()
		}
	}
}

// tickSweep is the tick path's sweep decision: the maintenance gate
// read plus the coalescing sweepNow. Split from Loop so tests can
// drive one tick deterministically without a real ticker.
func (b *Backfill) tickSweep() {
	if b.maintenanceGate != nil && !b.maintenanceGate() {
		return
	}
	b.sweepNow()
	b.sweepJoin()
}

// sweepJoin waits for an in-flight sweepNow to finish — the test seam
// that makes tickSweep deterministic (the production loop relies on
// the next tick instead). A no-op when nothing is in flight.
func (b *Backfill) sweepJoin() {
	for {
		b.mu.Lock()
		inFlight := b.inFlight
		b.mu.Unlock()
		if !inFlight {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// sweep detects gaps and fills each one, then fetches ids peers have announced
// (via Have) that we still lack. Exposed-by-name for deterministic tests.
func (b *Backfill) sweep() {
	b.checkIDsReady()
	b.checkShelfReady()
	b.prunePending()
	b.promotePendingClaims()
	b.retractSatisfiedWants()
	b.RefreshSubscriptionWants()
	b.reconcileFollowBatchIfDue()
	b.fillGaps()
	b.fillSavedArticleGaps()
	b.rotateAuthorFreshness()
	b.rotateTagFreshness()
	b.fetchWanted()
	b.checkRepliesReady()
}

// fillGaps detects and fills the store's gaps, with one memory the raw
// DetectGaps walk cannot keep: the author-gap floor. DetectGaps emits
// one author gap per held author on every sweep (its oldest map covers
// the whole store), and a page walk whose relay answers "nothing older
// than the cursor" has by definition read that author to the floor —
// re-asking every sweep spends a historical query per author per tick
// for an answer the last tick already got. The floor remembers the
// cursor of the last exhausted walk; the gap re-opens only when the
// store's own oldest note for the author moves below it (new material
// arrived under the floor) or the walk itself found something (it
// cleared the floor in paginateLiteral). IDs/ref gaps are unaffected:
// a dangling ref is a specific missing object, not a walk to a floor.
// Nil authorGapFloors (Backfill built without NewBackfill) keeps the
// legacy every-sweep re-ask.
func (b *Backfill) fillGaps() {
	for _, gap := range DetectGaps(b.store) {
		if len(gap.Authors) == 1 && gap.IDs == nil && b.authorGapFloors != nil {
			b.mu.Lock()
			floor, walked := b.authorGapFloors[gap.Authors[0]]
			b.mu.Unlock()
			if walked && !gap.Until.Before(floor) {
				// The store's oldest note is at or above the recorded
				// floor: nothing arrived below it since the last walk
				// read to the floor. Skip the re-ask.
				continue
			}
		}
		b.fill(gap)
	}
}

// reconcileFollowBatchIfDue runs the follow-roster hub batch at most once
// per FollowReconcileWindow (subscription-liveness ticket 09): the hub
// half of each followed author's bounded maintenance turn, the freshness
// rotation its direct half. A no-op without the co-follower source (the
// documented nil seam) and never a blocker: the batch's own return is the
// pass (the sessions' conclusions ride the frame plane).
func (b *Backfill) reconcileFollowBatchIfDue() {
	b.mu.Lock()
	peers := b.coFollowers
	last := b.followBatchRanAt
	b.mu.Unlock()
	if peers == nil {
		return
	}
	now := b.now()
	if !last.IsZero() && now.Sub(last) < FollowReconcileWindow {
		return
	}
	b.mu.Lock()
	b.followBatchRanAt = now
	b.mu.Unlock()
	batch := b.ReconcileFollowBatch(peers)
	if batch.Opened > 0 || batch.PlainWants > 0 {
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" {
			log.Printf("follow-batch: opened=%d plainWants=%d peers=%d", batch.Opened, batch.PlainWants, len(batch.Peers))
		}
	}
}

// fillSavedArticleGaps asks for a saved wiki article's missing revision
// the same way any other gap is filled (relays-as-trackers ticket 19): a
// saved-but-unheld article leaves no note in the store for DetectGaps to
// scan refs from, so it needs its own source. A no-op when no
// SavedArticleSource is wired (the pre-ticket-19 default) or when it
// errors — best-effort, like every other gap-detection leg here. Gated on
// HasRevision rather than re-asking every saved article every sweep,
// mirroring widenThinArticle's own "zero local revisions" trigger; an
// article already tracked as an outstanding closed want is not re-asked
// either, so a slow-to-answer want does not get re-published every tick.
func (b *Backfill) fillSavedArticleGaps() {
	if b.savedArticles == nil {
		return
	}
	saved, err := b.savedArticles.ListSavedArticles(context.Background())
	if err != nil {
		return
	}
	b.mu.Lock()
	outstanding := make(map[[2]string]struct{}, len(b.closedWants))
	for _, cw := range b.closedWants {
		if cw.dTag != "" {
			outstanding[[2]string{cw.author, cw.dTag}] = struct{}{}
		}
	}
	b.mu.Unlock()
	for _, a := range saved {
		if a.HasRevision || a.DTag == "" {
			continue
		}
		if _, already := outstanding[[2]string{a.AuthorPubkey, a.DTag}]; already {
			continue
		}
		want := WantList{Handle: b.newHandle(), DTag: a.DTag}
		if a.AuthorPubkey != "" {
			want.Authors = []string{a.AuthorPubkey}
		}
		b.emitWant(want)
	}
}

// rotateAuthorFreshness is the posts plane's proactive net (ADR 0054's
// posts row): the watermark sees only the current week, so the
// week-boundary drift - a post published just before the reader's
// offline stretch - and a dead watermark leg went quietly stale
// forever. Each sweep re-asks a bounded batch of follows: an
// author-range want bounded by the reader's own newest held timestamp
// for that author (so the reply carries exactly what the reader
// missed), or the ask window for day-zero authors. The cursor advances
// per sweep, so the whole follow set is re-checked across
// AuthorFreshnessBatch-sized batches without a burst.
// rotateAuthorFreshness gives every followed author a bounded pool-representation
// turn. Authors visited, not successful network responses, bound the loop: an
// all-day-zero roster and a roster smaller than the batch both terminate without
// repeats. The batch spreads the whole roster over one hour instead of pinning
// starvation behind a fixed emission count.
func (b *Backfill) rotateAuthorFreshness() {
	if b.followSource == nil || b.store == nil || b.conn == nil {
		return
	}
	follows := b.followSource()
	if len(follows) == 0 {
		return
	}
	newest := make(map[string]time.Time, len(follows))
	for _, n := range b.store.Snapshot() {
		pk := n.Author.Node.Pubkey
		if pk == "" || n.Kind != KindTextNote {
			continue
		}
		if t, ok := newest[pk]; !ok || n.Timestamp.After(t) {
			newest[pk] = t
		}
	}

	interval := b.SweepInterval
	if interval <= 0 {
		interval = defaultBackfillSweepInterval
	}
	passes := int((time.Hour + interval - 1) / interval)
	batch := AuthorFreshnessBatch
	remainingSweeps := passes
	if totalSweeps := (len(follows) + batch - 1) / batch; totalSweeps > 0 {
		remainingSweeps = max(1, passes-totalSweeps+1)
	}
	// Avoid a short final cycle caused by rounding: e.g. 1000 authors must
	// be 34+29*33+9, not 30 identical batches of 34 with the first 20
	// repeated before some tail authors are ever reached.
	batch = (len(follows) + remainingSweeps - 1) / remainingSweeps
	batch = max(AuthorFreshnessBatch, batch)
	batch = min(batch, len(follows)) // each roster position is visited at most once
	// The resource posture scales the per-sweep ask count LAST, as the
	// final clamp: a Quiet battery halves the asks this sweep carries,
	// and the one-hour ceiling holds because the rotation is
	// cursor-based — halving the batch spreads the same coverage over
	// twice the sweeps instead of dropping authors. Applied after the
	// roster recompute (which raises the batch for big rosters) so the
	// posture is the outermost bound, never re-raised by the roster
	// math it scales. Floor of one: a posture must not zero the turn.
	batch = max(1, int(float64(batch)*b.rotationScale()))
	for visited := 0; visited < batch; visited++ {
		pk := follows[(b.freshnessCursor+visited)%len(follows)]
		latest, held := newest[pk]
		since := time.Time{} // day zero: one bounded candidate, not an archive
		if held {
			if b.now().Sub(latest) <= time.Hour {
				continue // a fresh representative is enough; no archive catch-up
			}
			since = latest
			if since.Before(b.now().Add(-AuthorFreshnessAskWindow)) {
				since = b.now().Add(-AuthorFreshnessAskWindow)
			}
		}
		notes, err := b.conn.QueryRole(RoleMaintenance, Filter{
			Authors: []string{pk}, Kinds: []int{KindTextNote}, Since: since,
			Mode: QueryRecent, Limit: 1, FallbackToBootstrap: true,
		})
		if err != nil {
			continue // failed, not fresh: this author must appear in a later turn
		}
		for _, n := range notes {
			if n.Kind != KindTextNote || n.Timestamp.Before(since) || b.held(n.ID) {
				continue
			}
			b.sink.Put(n)
			b.recordRelayServing(n)
		}
	}
	b.freshnessCursor = (b.freshnessCursor + batch) % len(follows)
}

// TagFreshnessBatch bounds how many pinned tags one sweep's tag turn asks
// about — the tags plane's fair-turn shape, mirroring AuthorFreshnessBatch.
// The budget spreads a large pin set over the hour instead of bursting one
// sweep's worth of direct reads at the selected relays.
var TagFreshnessBatch = 8

// rotateTagFreshness gives every pinned tag a bounded maintenance turn: one
// direct relay query per visited tag since its newest held note (or a
// bounded day-zero ask), the same replay-first shape the author rotation
// uses. The tags REQ is a standing replay at stand time — material that
// reaches a selected relay after the subscription stood never reaches the
// live leg — so this turn is what keeps each pinned tag fresh within the
// spec's one-hour ceiling. Tags visited, not successful responses, bound
// the loop: an empty pin set and a set smaller than the batch both
// terminate without repeats.
func (b *Backfill) rotateTagFreshness() {
	if b.tagSource == nil || b.conn == nil {
		return
	}
	tags := b.tagSource()
	if len(tags) == 0 {
		return
	}
	if b.tagCursor >= len(tags) {
		b.tagCursor = 0 // the roster shrank; restart from the top
	}
	// The resource posture scales the per-sweep tag count the same way
	// the author rotation scales its own (Quiet halves; the ceiling
	// spreads, never drops). Here the batch has no roster recompute
	// after it, so the scale as the direct multiplier is already the
	// final clamp.
	batch := min(max(1, int(float64(TagFreshnessBatch)*b.rotationScale())), len(tags))
	for visited := 0; visited < batch; visited++ {
		tag := tags[(b.tagCursor+visited)%len(tags)]
		// The turn's since bound is the newest held note carrying the
		// tag: the ask carries exactly what the reader missed. A tag
		// with nothing held gets the bounded day-zero ask — one recent
		// candidate, not an archive replay.
		since := time.Time{}
		for _, n := range b.store.Snapshot() {
			if n.Kind != KindTextNote || !slices.Contains(n.Tags, tag) {
				continue
			}
			if since.IsZero() || n.Timestamp.After(since) {
				since = n.Timestamp
			}
		}
		if !since.IsZero() && b.now().Sub(since) <= time.Hour {
			continue // fresh material already held; no ask this turn
		}
		notes, err := b.conn.QueryRole(RoleMaintenance, Filter{
			Kinds: []int{KindTextNote}, Tags: []string{tag}, Since: since,
			Mode: QueryRecent, Limit: 1, FallbackToBootstrap: true,
		})
		if err != nil {
			continue // failed, not fresh: this tag must appear in a later turn
		}
		for _, n := range notes {
			if n.Kind != KindTextNote || n.Timestamp.Before(since) || b.held(n.ID) {
				continue
			}
			b.sink.Put(n)
			b.recordRelayServing(n)
		}
	}
	b.tagCursor = (b.tagCursor + batch) % len(tags)
}

// SetTagSource wires the pinned-tag read for the tag plane's maintenance
// turn — subscription-liveness ticket 06's "direct bounded replay on each
// selected relay" leg. Nil keeps the tag rotation off; the live tags REQ
// remains the only tag check. The composition root supplies the retention
// module's subscribed-tag read, fresh at each sweep like the follow
// source.
func (b *Backfill) SetTagSource(src func() []string) {
	b.mu.Lock()
	b.tagSource = src
	b.mu.Unlock()
}

// SetSavedArticles wires the wiki library's saved-articles read (relays-
// as-trackers ticket 19) so the sweep can also chase a missing revision
// for something explicitly saved, not just a dangling thread reference.
// Nil (the default) skips this gap-detection leg entirely.
func (b *Backfill) SetSavedArticles(src SavedArticleSource) {
	b.mu.Lock()
	b.savedArticles = src
	b.mu.Unlock()
}

// SetRequestHistory wires the persistent completion ledger. Nil keeps the
// pre-ticket-23 behavior: pending requests work normally but no history exists.
func (b *Backfill) SetRequestHistory(store RequestHistoryStore) {
	b.mu.Lock()
	b.requestHistory = store
	b.mu.Unlock()
}

// recordSatisfaction appends a completion without holding b.mu over SQL I/O.
// History is diagnostic and best-effort: a failed write must never undo the
// already-satisfied content or change which pending entries are cleared.
func (b *Backfill) recordSatisfaction(entry CompletedRequest) {
	if b == nil {
		return
	}
	b.mu.Lock()
	store := b.requestHistory
	b.mu.Unlock()
	if store == nil {
		return
	}
	if err := store.RecordRequestSatisfaction(context.Background(), entry, RequestHistoryRetention); err != nil {
		log.Printf("network: standing-request history: %v", err)
	}
}

// retractSatisfiedWants supersedes every tracked closed want whose ids are
// now all held with a Retracted marker at the same Handle/d-tag (relays-as-
// trackers ticket 12), so a fulfiller that sees it later — including one
// reading the relay's stored copy after the fact, the catch-up read the
// parameterized-replaceable move exists for — knows not to spend effort
// answering it. Checked at the start of each sweep rather than the instant
// an id lands, since Layer 2 fetch delivery (issueFetch) resolves
// asynchronously on a separate ingest path, not inside the call that issued
// it.
func (b *Backfill) retractSatisfiedWants() {
	b.mu.Lock()
	snapshot := maps.Clone(b.closedWants)
	b.mu.Unlock()

	// closedWantSatisfied may call into SavedArticleSource.HasRevision — a
	// real I/O call for a d-tag want (ticket 19) — so the check runs with
	// b.mu released, not held across it the way the pre-ticket-19,
	// in-memory-only unheld() check safely was.
	var satisfied []string
	for handle, cw := range snapshot {
		if b.closedWantSatisfied(cw) {
			satisfied = append(satisfied, handle)
		}
	}

	b.mu.Lock()
	for _, handle := range satisfied {
		delete(b.closedWants, handle)
	}
	b.mu.Unlock()

	for _, handle := range satisfied {
		cw := snapshot[handle]
		satisfiedAt := b.now()
		if cw.dTag != "" {
			b.recordSatisfaction(CompletedRequest{
				ID: cw.dTag, Kind: RequestKindSavedArticle,
				RequestedAt: cw.requestedAt, SatisfiedAt: satisfiedAt,
			})
		} else {
			for _, id := range cw.ids {
				b.recordSatisfaction(CompletedRequest{
					ID: id, Kind: RequestKindWantedID,
					RequestedAt: cw.requestedAt, SatisfiedAt: satisfiedAt,
				})
			}
		}
	}
	for _, handle := range satisfied {
		retraction := WantList{Handle: handle, Retracted: true}
		if signed, ok := b.signEmit(retraction.ToNote(b.self)); ok {
			b.coord.RecordEmitted("discovery-retraction")
			b.queue.Enqueue(signed)
		}
		// The response lease's release half: the want no longer stands,
		// so its durable journal rows and listener interest go with it
		// (subscription-liveness ticket 08) — regardless of whether this
		// edition signed.
		if b.onWantRetracted != nil {
			b.onWantRetracted(handle)
		}
	}
}

// prunePending drops pendingIDs/pendingProfiles entries older than
// PendingTTL, bounding memory for requests that never resolve. IsPending/
// IsProfilePending also expire a stale entry lazily on query, so this is
// the backstop for a caller that requests something and never checks
// again.
func (b *Backfill) prunePending() {
	if b.PendingTTL <= 0 {
		return
	}
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	// Ticket 11's measurement: a published want that aged past the
	// horizon without a single Have is the silence the ticket prices —
	// its wait is charged and its target frees for a later re-issue.
	for handle, wt := range b.wantTrackPublished {
		if now.Sub(wt.publishedAt) < b.PendingTTL {
			continue
		}
		if _, answered := b.wantAnswered[handle]; !answered {
			b.wantDeadEnd++
			b.wantDeadEndWait += now.Sub(wt.publishedAt)
		}
		delete(b.wantTrackPublished, handle)
		delete(b.wantAnswered, handle)
		// The target frees with its want: without this, a want that aged
		// out left its target marked pending forever — every later want
		// for the same target miscounted as a reissue, and the map grew
		// without bound (prunePending covered the other two maps only).
		if wt.target != "" {
			delete(b.wantTargetPending, wt.target)
		}
	}
	for id, requestedAt := range b.pendingIDs {
		if now.Sub(requestedAt) >= b.PendingTTL {
			delete(b.pendingIDs, id)
		}
	}
	// The standing-query ledger ages the same way: a want past the
	// horizon is no longer live. It leaves with no history row and no
	// state beyond the counters — the same honest disposal
	// prunePending already applies to every other aged-out want (the
	// dead-end counters are ticket 11's tally; the history table
	// records satisfactions only, and a timeout is not one).
	for handle, sw := range b.searchWants {
		if now.Sub(sw.publishedAt) >= b.PendingTTL {
			delete(b.searchWants, handle)
		}
	}
	for pubkey, requestedAt := range b.pendingProfiles {
		if now.Sub(requestedAt) >= b.PendingTTL {
			delete(b.pendingProfiles, pubkey)
		}
	}
	// Silent: a reply ask that never resolved is dropped with no
	// notifier call — checkRepliesReady is the only path that fires one,
	// and only on an actual rise.
	for parentID, w := range b.pendingReplies {
		if now.Sub(w.requestedAt) >= b.PendingTTL {
			delete(b.pendingReplies, parentID)
		}
	}
}

// fill runs the two fulfillment layers for one gap.
func (b *Backfill) fill(gap Gap) {
	// Layer 1: relay-first. An author gap pages older history; an id gap is a
	// single targeted fetch.
	if len(gap.Authors) > 0 {
		b.paginate(gap)
	} else {
		b.fetch(gap.toFilter())
	}

	// Layer 2: for referenced ids still missing after Layer 1, fetch them from
	// peers directly — we can name them, so no discovery round is needed.
	if stillMissing := b.unheld(gap.IDs); len(stillMissing) > 0 {
		b.issueFetch(stillMissing, b.Transports, nil)
	}
}

// fetchWanted drains the ids peers announced (via Have) that we still lack into
// fetches, clearing them from the wanted set — batched at
// BudgetFetchBatchIDs per fetch (relays-as-trackers ticket 07): draining the
// whole wanted set into one event let one sweep's worth of Haves mint an
// arbitrarily large ask, an oversized emission the rest of this ticket
// rejects. The remainder stays wanted; the next sweep fetches it.
func (b *Backfill) fetchWanted() {
	b.mu.Lock()
	requested := maps.Clone(b.wanted)
	ids := make([]string, 0, len(b.wanted))
	for id := range b.wanted {
		ids = append(ids, id)
	}
	b.wanted = make(map[string]time.Time)
	b.mu.Unlock()

	slices.Sort(ids) // deterministic request order
	for _, id := range ids {
		if b.held(id) {
			b.recordSatisfaction(CompletedRequest{
				ID: id, Kind: RequestKindWantedID,
				RequestedAt: requested[id], SatisfiedAt: b.now(),
			})
		}
	}
	if ids = b.unheld(ids); len(ids) > 0 {
		for batch := 0; batch < len(ids); batch += BudgetFetchBatchIDs {
			end := batch + BudgetFetchBatchIDs
			if end > len(ids) {
				end = len(ids)
			}
			b.issueFetch(ids[batch:end], b.Transports, nil)
		}
	}
}

// closedWantSatisfied reports whether a tracked closed want has nothing
// left to usefully answer: every named id is held (the pre-ticket-19
// shape), or a revision at the named d-tag is already held (ticket 19's
// addition — the want named an address, not a specific id, because the
// requester does not know the id in advance). The d-tag check is an I/O
// call into the wiki module's own store (SavedArticleSource.HasRevision),
// not b.store — callers must not hold b.mu across it.
func (b *Backfill) closedWantSatisfied(cw closedWant) bool {
	if cw.dTag != "" {
		if b.savedArticles == nil {
			return false
		}
		has, err := b.savedArticles.HasRevision(context.Background(), cw.author, cw.dTag)
		return err == nil && has
	}
	return len(b.unheld(cw.ids)) == 0
}

// unheld filters ids down to those not present in the store.
// held reports whether the node durably holds the id: the heldSource when
// one is wired, the serving store otherwise. The distinction is the delivery
// cache's: a wire-delivered note the storage filter declined lives in a
// cache, not in the store, and answering held for it silences the recovery
// for exactly the ids the node chose not to keep.
func (b *Backfill) held(id string) bool {
	if b.heldSource != nil {
		return b.heldSource.Has(id)
	}
	return b.store.Has(id)
}

func (b *Backfill) unheld(ids []string) []string {
	var out []string
	for _, id := range ids {
		if !b.held(id) {
			out = append(out, id)
		}
	}
	return out
}

// issueFetch publishes a FetchRequest for ids over the given transport preference,
// recording it under a fresh handle so a FetchReject can re-issue over an untried
// compatible transport. sent carries transports already tried for these ids (nil
// for a first attempt).
func (b *Backfill) issueFetch(ids []string, transports []Transport, sent map[Transport]struct{}) {
	if b.queue == nil || len(ids) == 0 {
		return
	}
	handle := b.newHandle()
	tried := make(map[Transport]struct{}, len(sent))
	for t := range sent {
		tried[t] = struct{}{}
	}
	for _, t := range transports {
		tried[t] = struct{}{}
	}
	b.mu.Lock()
	b.fetches[handle] = &fetchState{ids: ids, sent: tried}
	b.mu.Unlock()

	fr := FetchRequest{Handle: handle, IDs: ids, Transports: transports}
	if signed, ok := b.signEmit(fr.ToNote(b.self)); ok {
		b.coord.RecordEmitted("fetch")
		b.queue.Enqueue(signed)
	}
}

// RecordHave folds a peer's discovery response into the wanted set: ids we do not
// already hold are queued for the next sweep's fetch. Implements Requester.
func (b *Backfill) RecordHave(note Note) {
	h, ok := ParseHave(note)
	if !ok {
		return
	}
	// The consumer-level dedup: the same Have can arrive through several
	// legs, and each leg's own dedup is scoped to that leg. Without this,
	// a duplicate re-spends the sender's intake budget and the receipt
	// counter counts one event twice - the flood cap's accounting reads
	// duplicates as volume.
	if !b.haveDedup.firstTime(note.ID) {
		return
	}
	if !b.intake.allowIntake(note.Author.Node.Pubkey) {
		b.coord.RecordDeclined("have-intake-budget")
		return
	}
	// Network-pooling ticket 09: a Have correlated with one of our
	// reconciliation handles is the responder's capped-set fallback —
	// the session it answers is settled, never timed out.
	b.dropReconciliation(h.Request)
	b.coord.RecordReceived("have")
	added := 0
	b.mu.Lock()
	relayHelpFrom := ""
	// Ticket 11's measurement: a want heard from a peer is the opposite
	// of a dead end, even when the peer held nothing new for us — but the
	// suppression a Have earns (the target freed for no re-issue) is
	// reserved for peers that have completed a delivery for us before
	// (relays-as-trackers ticket 07): an unknown peer's Have still adds
	// its ids to the wanted set, and the want still re-issues on schedule,
	// so a forged Have cannot silence the want while its forged ids never
	// arrive.
	_, proven := b.deliveredPeers[note.Author.Node.Pubkey]
	// The first-seen crossing's capture (the search-answer notification):
	// set inside the ledger branch below, fired after b.mu releases —
	// the callback never runs under the lock.
	var answeredHandle, answeredQuery, answeredPeer string
	if wt, tracked := b.wantTrackPublished[h.Request]; tracked {
		// The report-only counter counts every Have the want heard,
		// proven or not: it answers "is anyone answering this want at
		// all", and a forged Have falsifies a panel line, not the wire.
		// The suppression below is what a forged Have must not reach.
		if _, seen := b.wantAnswered[h.Request]; !seen {
			b.wantAnswered[h.Request] = struct{}{}
			b.wantTotalAnswered++
		}
		if proven && wt.target != "" {
			// The proven peer's Have frees the target — the no-re-issue
			// rule an unknown peer's Have must not reach
			// (relays-as-trackers ticket 07): the want still re-issues on
			// schedule, so a forged Have cannot silence it while its
			// forged ids never arrive.
			delete(b.wantTargetPending, wt.target)
		}
		// Name-search completion (user-search fix 2026-11-22): the Have
		// is self-describing — Query names the ask, Authors the kind-0
		// authors. The fetch handshake's verbatim publish dies on our
		// own pump watermark for any profile older than this session —
		// the hook runs the recent-mode metadata query instead, the
		// path profile.fetch established.
		if b.onNameSearchProfiles != nil && h.Query != "" && len(h.Authors) > 0 {
			go b.onNameSearchProfiles(h.Query, append([]string(nil), h.Authors...))
		}
		// The standing-query ledger (the search-visibility ticket): the
		// same Have that flips wantAnswered records WHICH peer answered
		// a tracked search want — the row's "who responded" evidence —
		// and counts the Have itself. First observation wins per
		// pubkey; the count includes repeats.
		if sw, tracked := b.searchWants[h.Request]; tracked {
			if note.Author.Node.Pubkey != "" && sw.responders[note.Author.Node.Pubkey].IsZero() {
				sw.responders[note.Author.Node.Pubkey] = b.now()
				// The first-seen crossing (the search-answer
				// notification): this peer's FIRST Have for the handle
				// is the bell moment.
				answeredHandle, answeredQuery, answeredPeer = h.Request, sw.query, note.Author.Node.Pubkey
			}
			sw.haveCount++
			b.searchWants[h.Request] = sw
		}
		// People-discovery ticket 01: answering our tag-shaped want is the
		// serve half of "active in tag" — the scarcer cooperation signal
		// the people read outranks posting on.
		if b.recordPeerServe != nil && note.Author.Node.Pubkey != "" {
			for _, tag := range wt.tags {
				b.recordPeerServe(tag, note.Author.Node.Pubkey)
			}
		}
		// The relay-plane participation row (relays-as-trackers ticket
		// 05): a Have answering one of OUR tracked wants is the verified
		// in-direction coordination help. Fired per answering peer, our
		// own echo excluded — the same rule recordPeerServe applies.
		if note.Author.Node.Pubkey != "" && note.Author.Node.Pubkey != b.self.Node.Pubkey {
			relayHelpFrom = note.Author.Node.Pubkey
		}
	}
	for _, id := range h.IDs {
		if id != "" && !b.held(id) {
			b.wanted[id] = b.now()
			added++
		}
	}
	// Kick an early sweep when this Have actually contributed ids
	// (user-search ticket 01): the 2-minute tick exists for gap
	// detection's own cadence, but a name-search's Have answers are
	// user-visible work — the originator re-queries its store until
	// the kind-0s land, and waiting a full tick before even issuing
	// the fetch would read as "search found nothing" to anyone who
	// waited less than two minutes. Only one sweep is in flight at a
	// time (sweepNow's mutex + inFlight flag), so a burst of Haves
	// collapses into one fetch rather than a goroutine per answer.
	b.mu.Unlock()
	if added > 0 {
		b.sweepNow()
	}
	// The first-seen crossing's bell (the search-answer notification):
	// off the lock, same discipline as the participation sink above —
	// the composition root's callback writes the store.
	if answeredPeer != "" && b.onSearchWantAnswered != nil {
		b.onSearchWantAnswered(answeredHandle, answeredQuery, answeredPeer)
	}
	if relayHelpFrom != "" {
		// Off the lock, the same discipline the sweep handoff uses: the
		// sink may do real work (a store write) and must not hold b.mu.
		// The help event is the row's item — the relay plane's volume is
		// its help count.
		b.recordParticipation(ParticipationRecord{
			Peer:      relayHelpFrom,
			Direction: ParticipationIn,
			Plane:     ParticipationPlaneRelay,
			Items:     1,
			Answered:  1,
		})
	}
}

// sweepNow runs one sweep on a fresh goroutine, skipping another if an
// early sweep is still running. Not the Loop's tick path: Loop owns the
// periodic cadence, this owns the Have-triggered fast path, and the
// inFlight flag is what keeps a flood of Have answers from stacking
// sweeps (each sweep's own fetchWanted drains the wanted set, so a
// skipped call's ids are picked up by whichever sweep is already
// running — the next tick reclaims anything raced between them).
func (b *Backfill) sweepNow() {
	b.mu.Lock()
	if b.inFlight {
		b.mu.Unlock()
		return
	}
	b.inFlight = true
	b.mu.Unlock()
	go func() {
		defer func() {
			b.mu.Lock()
			b.inFlight = false
			b.mu.Unlock()
		}()
		b.sweep()
	}()
}

// Kick requests one immediate sweep from outside, coalescing with any
// sweep already running the way sweepNow does (relays-as-trackers ticket
// 03): the composition root fires it from Convergence's OnConverged, so a
// failover fallback that just made the node reachable also goes looking for
// the content the outage hid — the "re-stand and backfill" rule, with the
// sweep's own fetchWanted draining whatever accumulated.
func (b *Backfill) Kick() {
	b.sweepNow()
}

// RecordReject re-issues a rejected fetch over the next transport the responder
// said it supports and we have not already tried, so a peer that cannot carry our
// preferred transport still routes the content. Implements Requester.
func (b *Backfill) RecordReject(note Note) {
	r, ok := ParseFetchReject(note)
	if !ok {
		return
	}
	b.coord.RecordReceived("reject")
	b.mu.Lock()
	st, tracked := b.fetches[r.Request]
	if tracked {
		delete(b.fetches, r.Request)
	}
	b.mu.Unlock()
	if !tracked {
		return
	}

	ids := b.unheld(st.ids)
	if len(ids) == 0 {
		return // already satisfied
	}
	next := firstUntried(r.Supported, st.sent)
	if next == nil {
		return // no compatible transport left to try
	}
	b.issueFetch(ids, next, st.sent)
}

// firstUntried returns the first supported transport not already tried, as a
// single-element preference, or nil when every supported transport is exhausted.
func firstUntried(supported []Transport, tried map[Transport]struct{}) []Transport {
	for _, t := range supported {
		if _, done := tried[t]; !done {
			return []Transport{t}
		}
	}
	return nil
}

// fetch runs one historical Query and merges results into the store. Returns how
// many notes it stored.
//
// Already-held results are not re-put: the cursor that drove the query is
// inclusive on the wire (nostr timestamps are whole seconds), so every page
// contains at least the note the cursor sits on, and re-putting it every
// sweep turned "page older history" into a permanent re-delivery loop —
// the unfollow gate caught it as an ex-followed author's content crossing
// a closed edge. The cost is that a re-fetch no longer refreshes a held
// note's SeenOn union; live subscriptions remain the provenance refresh
// path, and the backfill's job is learning things it did not know.
func (b *Backfill) fetch(filter Filter) int {
	stored := 0
	for _, want := range b.expandAcceptedTagWants(WantList{Tags: filter.Tags}) {
		expanded := filter
		expanded.Tags = want.Tags
		stored += b.fetchLiteral(expanded)
	}
	return stored
}

func (b *Backfill) fetchLiteral(filter Filter) int {
	notes, err := b.conn.Query(filter)
	if err != nil {
		return 0
	}
	stored := 0
	for _, n := range notes {
		if b.store.Has(n.ID) {
			continue
		}
		b.sink.Put(n)
		b.recordRelayServing(n)
		stored++
	}
	return stored
}

// paginate walks an author's older history, shrinking Until past the oldest note
// each page, until a page adds nothing or the page budget is hit.
func (b *Backfill) paginate(gap Gap) {
	for _, want := range b.expandAcceptedTagWants(WantList{Tags: gap.Tags}) {
		expanded := gap
		expanded.Tags = want.Tags
		b.paginateLiteral(expanded)
	}
}

func (b *Backfill) paginateLiteral(gap Gap) {
	until := gap.Until
	for range b.MaxPages {
		select {
		case <-b.done:
			return // Stop was called; don't start another page's network call
		default:
		}
		filter := Filter{
			Authors: gap.Authors, Kinds: gap.Kinds, Tags: gap.Tags,
			Until: until, Mode: QueryHistorical,
		}
		notes, err := b.conn.Query(filter)
		if err != nil || len(notes) == 0 {
			// The relay answered nothing older than the cursor (or the
			// read failed — conservative: leave any prior floor, the
			// next sweep re-asks). An empty page at `until` is the
			// walk's floor: remember it so fillGaps stops re-emitting
			// this author's gap until new material lands below it.
			b.recordAuthorGapFloor(gap.Authors, until, false)
			return
		}
		advanced := false
		for _, n := range notes {
			// Same rule as fetch: a page always re-contains the cursor,
			// and what this node already knows is not a thing to learn —
			// plus the same-second boundary (relay-robustness ticket 02):
			// the wire query is inclusive at whole-second precision, so a
			// note the author published in the cursor note's OWN second
			// rides the page back even though it is not older than what we
			// hold. The unfollow gate caught exactly this crossing a closed
			// edge, so an author-gap page delivers only notes strictly
			// older than the cursor that drove it. The cursor note is
			// already held, so this drops no history — only the
			// indistinguishable same-second tail. (Zero cursor = an
			// unbounded profile pull with no boundary, unchanged.)
			if !b.store.Has(n.ID) && (gap.IncludeCursorSecond || gap.Until.IsZero() || n.Timestamp.Before(gap.Until)) {
				b.sink.Put(n)
				b.recordRelayServing(n)
			}
			if until.IsZero() || n.Timestamp.Before(until) {
				until = n.Timestamp
				advanced = true
			}
		}
		if !advanced {
			// no older notes than the cursor: history exhausted
			b.recordAuthorGapFloor(gap.Authors, until, false)
			return
		}
		// The walk moved the boundary down: whatever floor an earlier
		// exhausted walk left is stale — this page found material the
		// floor said was absent. Clear it so the next sweep re-asks
		// rather than trusting a boundary this page just disproved.
		b.recordAuthorGapFloor(gap.Authors, time.Time{}, true)
	}
}

// recordAuthorGapFloor maintains fillGaps' per-author floor: on exhausted
// (found=false) it records the Until cursor the walk stopped at; on a
// walk that advanced it clears the author's floor. Authors-shaped gaps
// only — every other gap shape (ids, tags, explicit Shelf asks) has no
// walk-to-floor semantics. No-op when the map is nil (legacy shape).
func (b *Backfill) recordAuthorGapFloor(authors []string, until time.Time, advanced bool) {
	if b.authorGapFloors == nil || len(authors) != 1 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if advanced {
		delete(b.authorGapFloors, authors[0])
		return
	}
	if until.IsZero() {
		return
	}
	b.authorGapFloors[authors[0]] = until
}

// recordRelayServing credits every relay that handed over a note this node did
// not hold — the measurement behind relay ranking (relays-as-trackers ticket
// 03), and the reason both call sites sit one line after a sink.Put rather than
// after a Query:
//
//   - Only notes we went and dug for count. A note that arrived on a live
//     subscription was not a want this node had to satisfy, and crediting
//     traffic as service would rank the loudest relay highest.
//   - Only notes we did not already hold count. A relay re-showing us a thing
//     we know proved reachability, which liveness already measures;
//     usefulness is "I asked, and it was there".
//   - SeenOn is this node's own record of which of its endpoints answered:
//     ConnectionManager.Query stamps it with the endpoint that returned the
//     note, so the keys are relays we dialed, never relays a peer named for us.
//     That is what makes it safe to let a note's own field drive accounting.
//
// The ranker is nil-safe, so an uninstrumented node measures nothing. The read
// takes b.mu because SetRelayRanker writes under it; no caller of fetch/paginate
// holds that lock (fill releases it, and the profile path unlocks before its
// page walk), so this cannot re-enter.
func (b *Backfill) recordRelayServing(n Note) {
	b.mu.Lock()
	rank := b.relayRank
	b.mu.Unlock()
	for _, relayID := range n.SeenOn {
		rank.RecordServed(relayID)
	}
}

// RequestContentSearch explicitly publishes a post/wiki free-text want.
// Kinds selects which local FTS index each responder runs; Have responses and
// verbatim fetches then reuse the ordinary two-phase path unchanged.
//
// Privacy is deliberately accepted rather than hidden: the plaintext query
// reveals the requester's topic to every relay and peer carrying the public
// want-list. Answers are necessarily partial, because each peer searches only
// its own interest-based cache (ADR 0048); this is not a DHT lookup and must
// never be broadened into automatic fan-out. Callers invoke this only for an
// explicit user network-search action, after the shared client consent gate.
// RequestNameSearch publishes the user-initiated people want (user-search
// ticket 01): a kind-0-pinned Query want whose answers are the ids of
// matching authors' kind-0 events, fetched verbatim through the ordinary
// handshake. Riding emitWant (not a hand-rolled enqueue) is what makes
// the ask VISIBLE to its owner: the emitWant tracking rule ledger-tracks
// every Query-carrying want, so the search UI's standing row gains its
// responder count, its have count, and the retraction-on-gather — the
// same lifecycle every other user-initiated want carries. Returns the
// fresh handle so the caller can key its own status on it; "" when the
// emission could not happen (no queue, empty query).
func (b *Backfill) RequestNameSearch(query string, limit int) string {
	query = strings.TrimSpace(query)
	if b.queue == nil || query == "" {
		return ""
	}
	if limit < 0 {
		limit = 0
	}
	handle := b.newHandle()
	b.emitWant(WantList{Handle: handle, Kinds: []int{0}, Query: query, Limit: limit})
	return handle
}

func (b *Backfill) RequestContentSearch(query string, kind int, limit int) {
	query = strings.TrimSpace(query)
	if b.queue == nil || query == "" ||
		(kind != KindTextNote && kind != KindWikiRevision) {
		return
	}
	if limit < 0 {
		limit = 0
	}
	b.emitWant(WantList{
		Handle: b.newHandle(),
		Kinds:  []int{kind},
		Query:  query,
		Limit:  limit,
	})
}

// RequestTagSearch publishes an explicit tag-scoped content discovery want.
// The ordinary emission path expands accepted members and splits large groups.
func (b *Backfill) RequestTagSearch(tags []string, kind int, limit int) {
	if b.queue == nil || len(tags) == 0 {
		return
	}
	if limit < 0 {
		limit = 0
	}
	b.emitWant(WantList{Handle: b.newHandle(), Kinds: []int{kind}, Tags: append([]string(nil), tags...), Limit: limit})
}

// RequestReplies publishes a discovery want-list (kind 30008) asking peers which
// replies to parent they hold — the "does anyone have replies to this?" request.
// Peers answer with Have (kind 21003), whose ids RecordHave accumulates; the next
// sweep fetches the ones we lack. Carries an explicit Handle so responses correlate
// before a signing layer assigns note ids.
// RequestReplies' on-demand pending state (ticket 21) is seeded with a
// baseline reply count before the want is even emitted, so
// checkRepliesReady has something to compare a later count against —
// see replyWait.
func (b *Backfill) RequestReplies(parent Note) ShelfHistoryStatus {
	if b.queue == nil || parent.ID == "" {
		return ShelfHistoryStatus{}
	}
	baseline := b.replyCount(parent.ID)
	b.mu.Lock()
	if wait, ok := b.pendingReplies[parent.ID]; ok {
		ttl := b.PendingTTL
		if ttl <= 0 {
			ttl = ShelfContentWait
		}
		if b.now().Sub(wait.requestedAt) < ttl {
			b.mu.Unlock()
			return ShelfHistoryStatus{QueryID: wait.queryID, Pending: true}
		}
		delete(b.pendingReplies, parent.ID)
	}
	queryID := b.newHandle()
	b.pendingReplies[parent.ID] = replyWait{queryID: queryID, requestedAt: b.now(), baseline: baseline}
	b.mu.Unlock()
	// The root's kind is not the reply's kind: unified comments are
	// kind 1111 whether their root is a post or a wiki revision. Keep
	// legacy replies to the root in scope too, and do not repeat 1111
	// when the parent itself is a comment. Kind and references AND.
	kinds := []int{parent.Kind}
	if parent.Kind != KindComment {
		kinds = append(kinds, KindComment)
	}
	b.emitWant(WantList{Handle: queryID, Kinds: kinds, RefEvents: []string{parent.ID}})
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		ttl := b.PendingTTL
		if ttl <= 0 {
			ttl = ShelfContentWait
		}
		timer := time.NewTimer(ttl)
		defer timer.Stop()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-timer.C:
				// The visible wait is bounded, but the open root want and
				// subsequent local ingestion deliberately survive.
				return
			case <-ticker.C:
				b.checkRepliesReady()
				if !b.IsRepliesPending(parent.ID) {
					return
				}
			case <-b.done:
				return
			}
		}
	}()
	return ShelfHistoryStatus{QueryID: queryID, Issued: true, Pending: true}
}

// replyCount counts notes in the store that reply to parentID, directly
// or via thread root — the measure RequestReplies/checkRepliesReady
// compare against to decide whether an ask actually turned up anything.
func (b *Backfill) replyCount(parentID string) int {
	// The counted read (perf-hardening ticket 04): the predicate runs
	// under the store's lock, no Snapshot copy per call.
	return CountNotesWhere(b.store, func(n Note) bool {
		return n.ReplyTo != nil && (n.ReplyTo.ID == parentID || n.ReplyTo.Root == parentID)
	})
}

// countByAuthor counts notes in the store authored by pubkey — the
// baseline RequestProfile measures "did anything new arrive" against,
// replyCount's sibling for the profile case.
func (b *Backfill) countByAuthor(pubkey string) int {
	return CountNotesWhere(b.store, func(n Note) bool {
		return n.Author.Node.Pubkey == pubkey
	})
}

// RepliesStatus lets a full held-thread read rejoin its outstanding query.
func (b *Backfill) RepliesStatus(parentID string) ShelfHistoryStatus {
	if !b.IsRepliesPending(parentID) {
		return ShelfHistoryStatus{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return ShelfHistoryStatus{QueryID: b.pendingReplies[parentID].queryID, Pending: true}
}

// IsRepliesPending reports whether a RequestReplies ask for parentID is
// still outstanding and not past PendingTTL — IsProfilePending's
// thread-view sibling.
func (b *Backfill) IsRepliesPending(parentID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	w, ok := b.pendingReplies[parentID]
	if !ok {
		return false
	}
	ttl := b.PendingTTL
	if ttl <= 0 {
		ttl = ShelfContentWait
	}
	if b.now().Sub(w.requestedAt) >= ttl {
		delete(b.pendingReplies, parentID)
		return false
	}
	return true
}

// checkRepliesReady fires the completion notifier for any outstanding
// RequestReplies ask whose reply count has risen past its baseline —
// once per sweep and during each explicit ask's bounded content wait.
// A timeout is handled by prunePending, silently; the open root want stays.
func (b *Backfill) checkRepliesReady() {
	b.mu.Lock()
	snapshot := maps.Clone(b.pendingReplies)
	notify := b.onRepliesReady
	b.mu.Unlock()
	if len(snapshot) == 0 {
		return
	}
	var ready []string
	for parentID, w := range snapshot {
		if b.replyCount(parentID) > w.baseline {
			ready = append(ready, parentID)
		}
	}
	if len(ready) == 0 {
		return
	}
	slices.Sort(ready)
	// Compare-and-delete, completePendingID's shape: only remove the ask
	// still identical to the snapshot this decision was made from. A
	// re-registered ask for the same parent (new baseline, new stamp)
	// wins the race and keeps its place — the old code deleted it
	// unconditionally off the stale snapshot and fired the notifier for
	// a completion that belonged to the earlier ask.
	completed := make([]string, 0, len(ready))
	b.mu.Lock()
	for _, parentID := range ready {
		if b.pendingReplies[parentID] == snapshot[parentID] {
			completed = append(completed, parentID)
			delete(b.pendingReplies, parentID)
		}
	}
	b.mu.Unlock()
	for _, parentID := range completed {
		b.recordSatisfaction(CompletedRequest{
			ID: parentID, Kind: RequestKindReplies,
			RequestedAt: snapshot[parentID].requestedAt, SatisfiedAt: b.now(),
		})
	}
	if notify == nil {
		return
	}
	for _, parentID := range completed {
		wait := snapshot[parentID]
		notify(wait.queryID, parentID, wait.requestedAt)
	}
}

// SetProfileReadyNotifier installs the completion callback RequestProfile
// fires once new content for pubkey actually lands (relays-as-trackers
// ticket 21). Nil (the default) means no notification.
func (b *Backfill) SetProfileReadyNotifier(fn func(pubkey string, requestedAt time.Time)) {
	b.mu.Lock()
	b.onProfileReady = fn
	b.mu.Unlock()
}

// SetRepliesReadyNotifier installs the completion callback
// checkRepliesReady fires once a RequestReplies ask's reply count
// actually rises (ticket 21). Nil (the default) means no notification.
func (b *Backfill) SetRepliesReadyNotifier(fn func(parentID string, requestedAt time.Time)) {
	if fn == nil {
		b.SetRepliesReadyNotifierWithQuery(nil)
		return
	}
	b.SetRepliesReadyNotifierWithQuery(func(_, parentID string, requestedAt time.Time) {
		fn(parentID, requestedAt)
	})
}

// SetRepliesReadyNotifierWithQuery includes the exact want-list handle, so a
// readiness notification and the initiating comment.list ask share identity.
func (b *Backfill) SetRepliesReadyNotifierWithQuery(fn func(queryID, parentID string, requestedAt time.Time)) {
	b.mu.Lock()
	b.onRepliesReady = fn
	b.mu.Unlock()
}

// emitWant signs and publishes a discovery want-list, tracking it under its
// own Handle when CLOSED (IDs populated) so retractSatisfiedWants can later
// retire it (relays-as-trackers ticket 12). An OPEN want (RequestReplies'
// RefEvents shape, or any Query/RefPubkeys/broad-filter want) is sent the
// same way but never tracked — there is no satisfied state for it to reach,
// and tracking it would only grow closedWants forever for no gain. The
// emission-side flood control for want-lists lives on the RECEIVING end
// (Fulfiller.OnDiscovery's emission gate), not here: this node rate-
// limiting its own sweep-triggered traffic would not protect anyone this
// node is not itself — the gap ticket 12 closes is bystander cost on every
// OTHER subscriber of the coordination plane.
func (b *Backfill) emitWant(w WantList) {
	for _, expanded := range b.expandAcceptedTagWants(w) {
		b.emitWantLiteral(expanded)
	}
}

func (b *Backfill) emitWantLiteral(w WantList) {
	if b.queue == nil {
		return
	}
	if w.Handle == "" {
		w.Handle = b.newHandle()
	}
	target := ""
	if len(w.IDs) > 0 {
		target = w.IDs[0]
	} else if w.DTag != "" {
		target = "d:" + w.DTag
	} else if len(w.RefEvents) > 0 {
		target = "e:" + w.RefEvents[0]
	} else if len(w.RefPubkeys) > 0 {
		target = "p:" + w.RefPubkeys[0]
	}
	if w.closed() {
		cw := closedWant{ids: append([]string(nil), w.IDs...), requestedAt: b.now()}
		if len(w.IDs) == 0 && w.DTag != "" {
			cw.dTag = w.DTag
			if len(w.Authors) > 0 {
				cw.author = w.Authors[0]
			}
		}
		b.mu.Lock()
		b.closedWants[w.Handle] = cw
		b.mu.Unlock()
	}
	// The thread-home routing (subscription-liveness ticket 03): a
	// RefEvents-shaped want asks for replies to a root, so the published
	// Note carries the root's own origins as relay hints — the hub the
	// replies actually live on joins the plain audience plan.
	b.mu.Lock()
	origins := b.wantOrigins
	b.mu.Unlock()
	if signed, ok := b.signEmit(b.stampWantNote(w.ToNote(b.self), w.RefEvents, origins)); ok {
		b.coord.RecordEmitted("discovery")
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" && len(w.Kinds) == 1 && w.Kinds[0] == KindPostNotice {
			log.Printf("notice-trace: wantemit self=%.8s subject=%.8s handle=%s", b.self.Node.Pubkey[:8], noticeWantTargetLabel(w), w.Handle)
		}
		// The response lease's listener half (subscription-liveness
		// ticket 08): the broker must know the handle before the edition
		// can meet its first Have — prepare ran against the plan's
		// endpoints at publish time; this hook covers the emission-path
		// wants the plain queue carries.
		b.mu.Lock()
		publish := b.onWantPublished
		b.mu.Unlock()
		if publish != nil {
			publish(w.Handle)
		}
		b.queue.Enqueue(signed)
		// Ticket 11's measurement: one published want, plus a reissue
		// when the same target's previous want is still unanswered.
		b.mu.Lock()
		b.wantTrackPublished[w.Handle] = wantTrack{target: target, tags: append([]string(nil), w.Tags...), publishedAt: b.now()}
		b.wantTotalPublished++
		if target != "" {
			if _, pending := b.wantTargetPending[target]; pending {
				b.wantReissued++
			}
			b.wantTargetPending[target] = struct{}{}
		}
		// The standing-query ledger (the search-visibility ticket): the
		// two explicit-search shapes the USER initiates — a Query want,
		// or a tag want over a search kind (RequestTagSearch). Only
		// these enter searchWants: a want not in this map is not
		// cancelable, because nothing the user asked for stands behind
		// it (the sweep's automatic tag wants carry no kind). First
		// write wins; a re-issued handle only ever re-enters via
		// expandAcceptedTagWants' sibling handles, which are fresh.
		if w.Query != "" || (len(w.Tags) > 0 && searchWantKinds(w.Kinds)) {
			if _, exists := b.searchWants[w.Handle]; !exists {
				b.searchWants[w.Handle] = searchWant{
					query:       w.Query,
					kinds:       append([]int(nil), w.Kinds...),
					tags:        append([]string(nil), w.Tags...),
					publishedAt: b.now(),
					responders:  make(map[string]time.Time),
				}
			}
		}
		b.mu.Unlock()
	}
}

// searchWantKinds reports whether any of kinds is a content-search kind
// (the local FTS indexes a query want selects) — the discriminant that
// separates RequestTagSearch's explicit search wants (tracked, cancelable)
// from the sweep's automatic tag wants (untracked, kindless).
func searchWantKinds(kinds []int) bool {
	for _, k := range kinds {
		if k == KindTextNote || k == KindWikiRevision {
			return true
		}
	}
	return false
}

// SearchWantResponderCap is the number of responder pubkeys one
// SearchWantReadout carries. The list is evidence of "someone is
// answering", not a roster: every peer that ever answered bumps the
// responder count, and eight names answer that question for any human
// reading the row while keeping the snapshot bounded.
const SearchWantResponderCap = 8

// RetractSearchWant withdraws a user-initiated search want (the
// standing-requests screen's cancel for a query): it publishes a
// Retracted edition at the same Handle so fulfillers that query a relay
// after the fact stop spending effort on a withdrawn ask, and drops the
// local ledger row so the readout stops listing it. The Retracted flag
// is what makes the edition valid despite otherwise looking like a
// non-closed want (see WantList.Retracted and ParseWantList): a
// retraction is a supersede marker, not a serveable filter.
//
// Cancel is a no-op, not an error, for an unknown or already-cancelled
// handle — the same posture CancelOnDemand* keeps. Only a handle still
// carrying the named query cancels, so a stale screen cannot retract a
// different want that re-used the row.
func (b *Backfill) RetractSearchWant(handle, query string) {
	if b == nil || b.queue == nil || handle == "" {
		return
	}
	b.mu.Lock()
	sw, ok := b.searchWants[handle]
	if !ok || sw.query != query {
		b.mu.Unlock()
		return
	}
	delete(b.searchWants, handle)
	b.mu.Unlock()
	// The wire half mirrors retractSatisfiedWants' emission: a Retracted
	// edition at the same handle, plus the response lease's release half
	// (subscription-liveness ticket 08) — the want no longer stands, so
	// its journal rows and listener interest go with it regardless of
	// whether this edition signed.
	retraction := WantList{Handle: handle, Retracted: true}
	if signed, ok := b.signEmit(retraction.ToNote(b.self)); ok {
		b.coord.RecordEmitted("discovery-retraction")
		b.queue.Enqueue(signed)
	}
	if b.onWantRetracted != nil {
		b.onWantRetracted(handle)
	}
}

// SearchWants answers the live user-initiated search wants (the
// search-visibility ticket), oldest first. Read-only: like Pending, a
// screen being polled must not change what the next sweep decides.
func (b *Backfill) SearchWants() []SearchWantReadout {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]SearchWantReadout, 0, len(b.searchWants))
	for handle, sw := range b.searchWants {
		row := SearchWantReadout{
			Handle:         handle,
			Kinds:          append([]int(nil), sw.kinds...),
			Tags:           append([]string(nil), sw.tags...),
			PublishedAt:    sw.publishedAt,
			ResponderCount: len(sw.responders),
			HaveCount:      sw.haveCount,
		}
		if len(sw.responders) > 0 {
			row.Responders = make([]string, 0, len(sw.responders))
			for pk := range sw.responders {
				row.Responders = append(row.Responders, pk)
			}
			slices.Sort(row.Responders)
			if len(row.Responders) > SearchWantResponderCap {
				row.Responders = row.Responders[:SearchWantResponderCap]
			}
		}
		// A kindless Query want keeps the legacy profile-name meaning
		// (WantList.contentSearchKind's rule); it still carries its
		// query, so the row renders.
		if sw.query != "" {
			row.Query = sw.query
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, c SearchWantReadout) int {
		if !a.PublishedAt.Equal(c.PublishedAt) {
			return a.PublishedAt.Compare(c.PublishedAt)
		}
		return strings.Compare(a.Handle, c.Handle)
	})
	return out
}

// signEmit routes one outgoing request through SignNote; see
// Fulfiller.signEmit for the ok semantics (nil Signer = unsigned pass-
// through, failed signature = drop with a log).
func (b *Backfill) signEmit(note Note) (Note, bool) {
	if b.Signer == nil {
		return note, true
	}
	signed, err := SignNote(b.Signer, note)
	if err != nil {
		log.Printf("network: backfill: %v", err)
		return Note{}, false
	}
	return signed, true
}

// SetHeldSource wires what "do we hold this id" consults for the recovery
// paths: the durable store, not any delivery cache. Nil keeps the serving
// store as the answer, which is the right default for a node whose cache
// and store never disagree.
func (b *Backfill) SetHeldSource(cs ContentSource) {
	b.heldSource = cs
}

// SetWantResponseLease wires the response lease's want halves (subscription-
// liveness ticket 08): publish marks the handle the broker must listen for;
// retract releases the durable journal rows and the listener interest the
// same way a completed fetch does. Nil (tests, network-less builds) keeps
// the plain emission path — the broker's prepare/markAccepted wiring in
// publishTo already covers the wire-side bookkeeping without the hooks.
func (b *Backfill) SetWantResponseLease(publish, retract func(handle string)) {
	b.mu.Lock()
	b.onWantPublished = publish
	b.onWantRetracted = retract
	b.mu.Unlock()
}

// SetSearchWantAnsweredNotifier wires the first-responder callback the
// searchWants ledger fires once a peer's first Have answers one of the
// user's standing search wants (the search-answer notification,
// 2026-12-09). Nil (the default) means no notification.
func (b *Backfill) SetSearchWantAnsweredNotifier(fn func(handle, query, pubkey string)) {
	b.mu.Lock()
	b.onSearchWantAnswered = fn
	b.mu.Unlock()
}

// SetWantOrigins wires the referenced-note provenance read the
// RefEvents-shaped wants stamp into their publish hints (the durable
// thread watch's routing, subscription-liveness ticket 03). Nil keeps
// the plain audience plan — the pre-watch behavior for every other want.
func (b *Backfill) SetWantOrigins(origins func(ctx context.Context, noteID string) ([]string, error)) {
	b.mu.Lock()
	b.wantOrigins = origins
	b.mu.Unlock()
}

// SetCofollowers wires the follow-roster batch's peer source
// (subscription-liveness ticket 09): the mutual follow edges from the
// composition root's live graph. Nil keeps the batch off — the sweep's
// per-author flow is the only reconciliation, the pre-batch behavior.
func (b *Backfill) SetCofollowers(peers func() []string) {
	b.mu.Lock()
	b.coFollowers = peers
	b.mu.Unlock()
}

// stampWantNote resolves the RefEvents roots' origins and stamps them
// into the unsigned publish Note's ReplyTo.RelayHints, which
// GetPublishRelays' hint leg turns into publish targets — the want
// payload itself is unchanged on the wire. A nil origins source (or a
// resolution error) returns the note untouched: routing hints lost, not
// a failure, and the plain audience plan stands either way.
func (b *Backfill) stampWantNote(note Note, refEvents []string, origins func(ctx context.Context, noteID string) ([]string, error)) Note {
	if origins == nil || len(refEvents) == 0 {
		return note
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, ref := range refEvents {
		hints, err := origins(ctx, ref)
		if err != nil {
			continue
		}
		if note.ReplyTo == nil {
			note.ReplyTo = &NoteRef{ID: ref}
		}
		for _, hint := range hints {
			if !containsStr(note.ReplyTo.RelayHints, hint) {
				note.ReplyTo.RelayHints = append(note.ReplyTo.RelayHints, hint)
			}
		}
	}
	return note
}

// SetServedRecorder wires the contribution ledger's requester-side
// attribution hook (ticket 05's fn:contribution axis): record fires with
// the peer that served one of our fetches and the ids that fetch asked
// for. Mirrors Fulfiller.SetServeRecorder for the other side of the same
// exchange. Nil (the default) means no attribution, matching every
// pre-ticket-05 behavior exactly.
// SetPeerServeRecorder wires the people-discovery serve evidence
// (people-discovery ticket 01): fired when one of this node's
// tag-shaped wants hears a Have, with each tag the want carried and
// the answering peer. The composition root points it at the view's
// RecordPeerServe; nil (tests, hosts without the atlas) records
// nothing, same posture as every other optional recorder.
func (b *Backfill) SetPeerServeRecorder(record func(tag, peer string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.recordPeerServe = record
}

// SetNameSearchProfileFetcher wires the name-search completion hook:
// fired with the query and the answering peer's kind-0 authors when a
// Have answers one of OUR name-search wants. The composition root
// points it at the profile module's recent-mode metadata query
// (profile.fetch's shape), whose results ingest into the nodes table
// the searcher's own re-query reads. nil (tests) skips it.
func (b *Backfill) SetNameSearchProfileFetcher(fetch func(query string, authors []string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.onNameSearchProfiles = fetch
}

func (b *Backfill) SetServedRecorder(record func(peer string, ids []string)) {
	b.mu.Lock()
	b.recordServedBy = record
	b.mu.Unlock()
}

// SetParticipationSink wires the participation ledger's writer
// (relays-as-trackers ticket 05): fired for the verified events this
// component observes from the requester's side — the markers attributing a
// served fetch (event plane, in) and the Haves that answered one of this
// node's own tracked wants (relay plane, in). nil means participation is
// not recorded.
func (b *Backfill) SetParticipationSink(sink func(record ParticipationRecord)) {
	b.mu.Lock()
	b.participationSink = sink
	b.mu.Unlock()
}

// recordParticipation hands one verified event to the sink, stamped with
// the observation time. nil-safe; the sink is captured under b.mu the way
// recordServedBy's fire site captures its recorder, so a setter racing a
// serve never reads a torn field.
func (b *Backfill) recordParticipation(rec ParticipationRecord) {
	b.mu.Lock()
	sink := b.participationSink
	b.mu.Unlock()
	if sink == nil {
		return
	}
	if rec.At.IsZero() {
		rec.At = time.Now()
	}
	sink(rec)
}

// SetRelayRanker installs the sink that turns this node's filled wants into
// relay-usefulness credit (see recordRelayServing). It is the write half of the
// ranking seam the composition root installs once; the read half is
// NetworkView.SetRelayPreference, fed by the same *RelayRanker. Nil restores the
// unmeasured posture: no credit recorded, so every relay stays equal.
func (b *Backfill) SetRelayRanker(rank *RelayRanker) {
	b.mu.Lock()
	b.relayRank = rank
	b.mu.Unlock()
}

// RecordMarker folds a peer's fulfillment marker into requester-side
// attribution (relays-as-trackers ticket 07's hardened shape): the marker
// is a CLAIM ("I am delivering what this fetch asked for"), and a claim
// from a peer that has never completed a delivery for us stays pending
// until the delivery actually contributes — the claimed ids arrive in our
// store within the AnswerTTL window. Only then is the fetch untracked,
// the ids attributed and the sender admitted to the delivered set; a
// forged marker's ids never arrive, its pending entry expires, and the
// fetch stays tracked and re-fetchable. A peer already in the delivered
// set (it completed a delivery before) is honored immediately, which is
// what keeps repeat exchanges cheap. Implements Requester.
func (b *Backfill) RecordMarker(note Note) {
	m, ok := ParseMarker(note)
	if !ok {
		return
	}
	if !b.intake.allowIntake(m.From) {
		b.coord.RecordDeclined("marker-intake-budget")
		return
	}
	b.coord.RecordReceived("marker")
	b.mu.Lock()
	st, tracked := b.fetches[m.Request]
	if !tracked || m.From == "" {
		b.mu.Unlock()
		return
	}
	// The proven-peer fast path: an honored marker untracks the fetch and
	// attributes the ids we still lacked (the anti-gaming clip).
	if _, proven := b.deliveredPeers[m.From]; proven {
		delete(b.fetches, m.Request)
		record := b.recordServedBy
		b.mu.Unlock()
		ids := b.unheld(st.ids)
		if len(ids) == 0 {
			return
		}
		if record != nil {
			record(m.From, ids)
		}
		// The participation row (relays-as-trackers ticket 05): the served
		// fetch as an event-plane in row. Bytes stay zero here — the marker
		// carries ids, not sizes, and the classification's evidence floor
		// accepts items on their own.
		b.recordParticipation(ParticipationRecord{
			Peer:      m.From,
			Direction: ParticipationIn,
			Plane:     ParticipationPlaneEvent,
			Items:     len(ids),
		})
		return
	}
	// The unproven path: the claim pends until the delivery contributes.
	b.mu.Unlock()
	b.pendingDelivery(m.Request, m.From, st.ids)
}

// pendingDelivery records one unproven marker claim against the handle's
// ids. Called off b.mu; it takes the lock it needs.
func (b *Backfill) pendingDelivery(handle, sender string, ids []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pendingClaims == nil {
		b.pendingClaims = make(map[string]pendingClaim)
	}
	if _, known := b.pendingClaims[handle]; !known {
		b.pendingOrder = append(b.pendingOrder, handle)
	}
	// Bounded like every ledger here: the oldest claim expires first,
	// which is what a forged flood hits after maxAnswered entries. The
	// FIFO order slice makes "oldest" true — the old code deleted a
	// random map-iteration pick.
	for len(b.pendingClaims) >= maxAnswered && len(b.pendingOrder) > 0 {
		oldest := b.pendingOrder[0]
		b.pendingOrder = b.pendingOrder[1:]
		delete(b.pendingClaims, oldest)
	}
	clipped := ids
	if len(clipped) > BudgetWantIDsPerRequest {
		clipped = clipped[:BudgetWantIDsPerRequest]
	}
	b.pendingClaims[handle] = pendingClaim{sender: sender, ids: clipped, at: b.now()}

	// The claimed ids ride the fetch's own flow: the re-issued fetch asks
	// the claiming peer to deliver verbatim into the hub the fetch
	// crossed, and that hub fans the newly-stored notes to every matching
	// REQ — including the requester's. (A by-id conn.Query here opened a
	// one-off subscription that evicted the pump's content REQs from the
	// connection's pool, killing every later content delivery — the
	// measurement's zero-recovery run's root cause.)
}

// pendingClaim is one unproven marker claim: sender, the ids it claimed to
// deliver, and when the claim was made (the AnswerTTL deadline's base).
type pendingClaim struct {
	sender string
	ids    []string
	at     time.Time
}

// promotePendingClaims fires on the sweep: every pending claim whose ids
// have actually arrived in our store is promoted — the fetch untracked,
// the ids attributed, the sender admitted to the delivered set. The
// claims whose AnswerTTL passes without the ids arriving expire
// unattributed: the forged marker's whole cost is one bounded entry.
// Called from sweep with b.mu NOT held (the attribution fires the
// recorder).
func (b *Backfill) promotePendingClaims() {
	b.mu.Lock()
	if len(b.pendingClaims) == 0 {
		b.mu.Unlock()
		return
	}
	type promotion struct {
		sender string
		ids    []string
		handle string
	}
	var promote []promotion
	now := b.now()
	for handle, claim := range b.pendingClaims {
		if now.Sub(claim.at) >= b.PendingTTL {
			delete(b.pendingClaims, handle)
			continue
		}
		if len(claim.ids) == 0 {
			delete(b.pendingClaims, handle)
			continue
		}
		held := true
		for _, id := range claim.ids {
			if !b.store.Has(id) {
				held = false
				break
			}
		}
		if !held {
			continue
		}
		delete(b.pendingClaims, handle)
		delete(b.fetches, handle)
		promote = append(promote, promotion{sender: claim.sender, ids: claim.ids, handle: handle})
	}
	// Compact the FIFO order slice against the map once, after the pass:
	// expired, emptied, or promoted handles must not accumulate in it
	// (Fulfiller.prune's discipline for servedOrder).
	order := b.pendingOrder[:0]
	for _, h := range b.pendingOrder {
		if _, ok := b.pendingClaims[h]; ok {
			order = append(order, h)
		}
	}
	b.pendingOrder = order
	b.mu.Unlock()
	for _, p := range promote {
		b.mu.Lock()
		// The delivered set is bounded the same way, oldest member out
		// first — the old code evicted a random map pick here too.
		if _, known := b.deliveredPeers[p.sender]; !known {
			b.deliveredOrder = append(b.deliveredOrder, p.sender)
		}
		for len(b.deliveredPeers) >= maxAnswered && len(b.deliveredOrder) > 0 {
			oldest := b.deliveredOrder[0]
			b.deliveredOrder = b.deliveredOrder[1:]
			delete(b.deliveredPeers, oldest)
		}
		b.deliveredPeers[p.sender] = struct{}{}
		record := b.recordServedBy
		b.mu.Unlock()
		if record != nil {
			record(p.sender, p.ids)
		}
		b.recordParticipation(ParticipationRecord{
			Peer:      p.sender,
			Direction: ParticipationIn,
			Plane:     ParticipationPlaneEvent,
			Items:     len(p.ids),
		})
	}
}

// RequestByID immediately fetches a single, specifically-known id — the
// on-demand path for a client opening something cold it already has the
// id for (e.g. a specific historical wiki revision), as opposed to
// sweep's periodic, unannounced background fetching. A no-op if id is
// already held.
//
// The id is marked pending until IsPending next observes it held or PendingTTL
// elapses, for a caller to render a "still loading" state. Missing events use
// the existing relay fetch path; events do not use a WebRTC transport.
func (b *Backfill) RequestByID(id string) {
	if id == "" || b.store.Has(id) {
		return
	}
	b.mu.Lock()
	b.pendingIDs[id] = b.now()
	b.mu.Unlock()
	b.issueFetch([]string{id}, b.Transports, nil)
}

// IsPending reports whether id was asked for via RequestByID and is
// neither held yet nor past PendingTTL. Lazily clears id from the pending
// set the moment either becomes true, so a caller does not need a
// separate "fetch completed" (or "gave up") callback to stop polling.
func (b *Backfill) IsPending(id string) bool {
	if b.store.Has(id) {
		b.completePendingID(id)
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	requestedAt, ok := b.pendingIDs[id]
	if !ok {
		return false
	}
	if b.PendingTTL > 0 && b.now().Sub(requestedAt) >= b.PendingTTL {
		delete(b.pendingIDs, id)
		return false
	}
	return true
}

// checkIDsReady is the sweep-side sibling of IsPending's lazy completion path.
// Most content arrives through ingestion, not through a caller polling
// IsPending, so completion must not depend on a foreground read happening.
// Running before prunePending also prevents an already-arrived id from being
// mislabeled as a timeout when the sweep notices it after PendingTTL.
func (b *Backfill) checkIDsReady() {
	b.mu.Lock()
	ids := make([]string, 0, len(b.pendingIDs))
	for id := range b.pendingIDs {
		ids = append(ids, id)
	}
	b.mu.Unlock()
	slices.Sort(ids)
	for _, id := range ids {
		if b.store.Has(id) {
			b.completePendingID(id)
		}
	}
}

// completePendingID atomically removes only a request still outstanding. A
// cancellation or timeout winning the race means no completion is recorded.
func (b *Backfill) completePendingID(id string) {
	var request CompletedRequest
	b.mu.Lock()
	if requestedAt, ok := b.pendingIDs[id]; ok {
		request = CompletedRequest{
			ID: id, Kind: RequestKindID,
			RequestedAt: requestedAt, SatisfiedAt: b.now(),
		}
		delete(b.pendingIDs, id)
	}
	b.mu.Unlock()
	if !request.SatisfiedAt.IsZero() {
		b.recordSatisfaction(request)
	}
}

// Pending reports the backfill's outstanding work for the diagnostics
// snapshot (ticket 08). Read-only by design: unlike IsPending it clears
// nothing, because a screen being polled must not change what the next sweep
// decides to chase. Entries past PendingTTL may still appear here — prune
// runs with the sweep, and "still listed but stale" is what the age field is
// for a reader to notice.
func (b *Backfill) Pending() PendingReadout {
	return b.PendingContext(context.Background())
}

// PendingContext is Pending with the caller's deadline for the optional SQL
// history read. It holds b.mu only while copying live memory, never over I/O.
func (b *Backfill) PendingContext(ctx context.Context) PendingReadout {
	if b == nil {
		return PendingReadout{}
	}
	b.mu.Lock()
	historyStore := b.requestHistory
	out := PendingReadout{
		WantedIDs:       len(b.wanted),
		InFlightFetches: len(b.fetches),
		WantOutcomes: WantOutcomesReadout{
			// Ticket 11's silence-cost measurement, report-only:
			// cumulative emissions, the still-tracked answered set,
			// and the dead-end verdicts prune already converted.
			Published:          b.wantTotalPublished,
			Answered:           b.wantTotalAnswered,
			DeadEnd:            b.wantDeadEnd,
			DeadEndWaitSeconds: int(b.wantDeadEndWait.Seconds()),
			Reissued:           b.wantReissued,
		},
	}
	for id, at := range b.pendingIDs {
		out.OnDemandIDs = append(out.OnDemandIDs, RequestReadout{ID: id, RequestedAt: at})
	}
	for pubkey, at := range b.pendingProfiles {
		out.OnDemandProfiles = append(out.OnDemandProfiles, RequestReadout{ID: pubkey, RequestedAt: at})
	}
	for parentID, w := range b.pendingReplies {
		out.OnDemandReplies = append(out.OnDemandReplies, RequestReadout{ID: parentID, RequestedAt: w.requestedAt})
	}
	// WantedIDList and ClosedDiscoveryWants itemize the automatic/background
	// side the way the on-demand maps above already do (relays-as-trackers
	// ticket 14) — "what, not just how many". Both are read-only to a caller:
	// cancelling one of these would not stop the gap it chases from existing,
	// since the next sweep just re-detects it from local storage either way.
	for id, at := range b.wanted {
		out.WantedIDList = append(out.WantedIDList, RequestReadout{ID: id, RequestedAt: at})
	}
	for _, cw := range b.closedWants {
		id := cw.dTag
		if id == "" && len(cw.ids) > 0 {
			id = cw.ids[0]
		}
		out.ClosedDiscoveryWants = append(out.ClosedDiscoveryWants, RequestReadout{ID: id, RequestedAt: cw.requestedAt})
	}
	// Deterministic order, oldest first: the export is diffed and asserted
	// on, and a map iteration order would make every such assertion flaky.
	byAge := func(a, c RequestReadout) int {
		if !a.RequestedAt.Equal(c.RequestedAt) {
			return a.RequestedAt.Compare(c.RequestedAt)
		}
		return strings.Compare(a.ID, c.ID)
	}
	slices.SortFunc(out.OnDemandIDs, byAge)
	slices.SortFunc(out.OnDemandProfiles, byAge)
	slices.SortFunc(out.OnDemandReplies, byAge)
	slices.SortFunc(out.WantedIDList, byAge)
	slices.SortFunc(out.ClosedDiscoveryWants, byAge)
	// The standing-query rows assemble here under the already-held lock
	// (the search-visibility ticket) — SearchWants() takes b.mu itself,
	// so calling it inside PendingContext would self-deadlock. Same
	// oldest-first discipline as the rows above.
	for handle, sw := range b.searchWants {
		row := SearchWantReadout{
			Handle:         handle,
			Query:          sw.query,
			Kinds:          append([]int(nil), sw.kinds...),
			Tags:           append([]string(nil), sw.tags...),
			PublishedAt:    sw.publishedAt,
			ResponderCount: len(sw.responders),
			HaveCount:      sw.haveCount,
		}
		if len(sw.responders) > 0 {
			names := make([]string, 0, len(sw.responders))
			for pk := range sw.responders {
				names = append(names, pk)
			}
			slices.Sort(names)
			if len(names) > SearchWantResponderCap {
				names = names[:SearchWantResponderCap]
			}
			row.Responders = names
		}
		out.SearchWants = append(out.SearchWants, row)
	}
	slices.SortFunc(out.SearchWants, func(a, c SearchWantReadout) int {
		if !a.PublishedAt.Equal(c.PublishedAt) {
			return a.PublishedAt.Compare(c.PublishedAt)
		}
		return strings.Compare(a.Handle, c.Handle)
	})
	b.mu.Unlock()

	// A missing or failing history store costs only history. The outstanding
	// rows above are the same live in-memory answers the pre-ticket API returned.
	if historyStore != nil {
		if history, err := historyStore.ListRequestHistory(ctx, RequestHistoryRetention); err == nil {
			out.History = history
		}
	}
	// The subscription planes' want ledger rides the same read (the
	// per-plane health row set, subscription-liveness ticket 06): a
	// missing or failing ledger costs only these rows. One reconcile at a
	// time already guards the ledger's own writes; this is a plain read.
	if ledger := b.subscriptionWants(); ledger != nil {
		if rows, err := ledger.DesiredSubscriptionWants(ctx); err == nil {
			out.SubscriptionWants = rows
		}
	}
	return out
}

// CancelOnDemandID, CancelOnDemandProfile, and CancelOnDemandReplies abandon
// an outstanding on-demand request the caller no longer wants answered — the
// standing-requests screen's "stop waiting on this" action (relays-as-
// trackers ticket 14). Each is a no-op, not an error, when nothing is
// currently pending for that id: cancelling twice, or cancelling something
// that already resolved on its own, both just mean "there is nothing left to
// wait on", which is true either way. Automatic/background work (WantedIDList,
// ClosedDiscoveryWants) has no equivalent cancel — see Pending's own comment
// on why that would not do anything.
func (b *Backfill) CancelOnDemandID(id string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.pendingIDs, id)
	b.mu.Unlock()
}

func (b *Backfill) CancelOnDemandProfile(pubkey string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.pendingProfiles, pubkey)
	b.mu.Unlock()
}

func (b *Backfill) CancelOnDemandReplies(parentID string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.pendingReplies, parentID)
	b.mu.Unlock()
}

// RequestProfile immediately backfills pubkey's history older than until —
// the on-demand path for opening a profile the client has stale or no
// data for, as opposed to sweep's own periodic per-author paging (which
// only ever runs for an author this node already holds at least one note
// from — DetectGaps has nothing to cursor from otherwise). Runs in its
// own goroutine, tracked by wg and cooperatively cancelled via paginate's
// own b.done check, so Stop can actually wait for it rather than leaving
// it running past shutdown against resources Stop's caller may then tear
// down. pubkey is marked pending for the goroutine's duration (or until
// PendingTTL, if it never finishes).
func (b *Backfill) RequestProfile(pubkey string, until time.Time) {
	if pubkey == "" {
		return
	}
	requestedAt := b.now()
	baseline := b.countByAuthor(pubkey)
	b.mu.Lock()
	b.pendingProfiles[pubkey] = requestedAt
	b.mu.Unlock()
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			b.mu.Lock()
			_, stillPending := b.pendingProfiles[pubkey]
			delete(b.pendingProfiles, pubkey)
			notify := b.onProfileReady
			b.mu.Unlock()
			satisfied := b.countByAuthor(pubkey) > baseline
			if stillPending && satisfied {
				b.recordSatisfaction(CompletedRequest{
					ID: pubkey, Kind: RequestKindProfile,
					RequestedAt: requestedAt, SatisfiedAt: b.now(),
				})
			}
			// ticket 21: fire the completion notifier only on an actual
			// rise — a goroutine that merely finished (nothing found, or
			// Stop cancelled it mid-walk) is not a promise this
			// notification makes.
			if notify != nil && satisfied {
				notify(pubkey, requestedAt)
			}
		}()
		// The explicit ask needs both legs: relay history cannot discover
		// content held only by peers. Publish from this tracked goroutine
		// because the queue's first delivery attempt may block on I/O.
		b.emitWant(WantList{Authors: []string{pubkey}, Until: until})
		b.paginate(Gap{Authors: []string{pubkey}, Until: until})
	}()
}

// IsProfilePending reports whether a RequestProfile call for pubkey is
// still in flight and not yet past PendingTTL.
func (b *Backfill) IsProfilePending(pubkey string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	requestedAt, ok := b.pendingProfiles[pubkey]
	if !ok {
		return false
	}
	if b.PendingTTL > 0 && b.now().Sub(requestedAt) >= b.PendingTTL {
		delete(b.pendingProfiles, pubkey)
		return false
	}
	return true
}

// Stop signals Loop to exit and waits for every in-flight RequestProfile
// goroutine to observe the signal and return, so a caller can rely on
// Stop having returned to mean "no more Backfill network activity" —
// including anything RequestProfile started.
func (b *Backfill) Stop() error {
	if b.conn != nil {
		b.conn.SetResponseHandler(nil)
	}
	close(b.done)
	b.wg.Wait()
	// The sweep ticker is a runtime timer: without Stop it keeps firing
	// into a channel nobody reads until GC — the leak the stopped
	// siblings (healer, failover, convergence) all avoid.
	if b.tick != nil {
		b.tick.Stop()
	}
	return nil
}

// noticeWantTargetLabel names the notice-subscription subject a want
// targets — the diagnostic trace's one-line subject identity.
func noticeWantTargetLabel(w WantList) string {
	switch {
	case len(w.Authors) > 0:
		return w.Authors[0]
	case len(w.Tags) > 0:
		return "t:" + w.Tags[0]
	case len(w.RefEvents) > 0:
		return "e:" + w.RefEvents[0]
	default:
		return "?"
	}
}
