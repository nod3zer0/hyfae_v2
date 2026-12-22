package network

// netstate.go — one answer to three questions a human keeps asking this
// node: what am I reading, what am I serving (and why did I refuse), and
// what do I actually have indexed (relays-as-trackers ticket 08).
//
// The counters this reports already exist implicitly: the fulfiller decides
// to answer or stay silent, the backfill emits a want, rendezvous ingests a
// kind-10002. Today each decision evaporates at its site, so every later
// question gets re-derived from log guesses. The doctrine note that matters
// is the single-source rule: these numbers are produced HERE and read by
// the tests, the simulation's per-turn export and the diagnostics screen
// alike, so a figure on the screen cannot disagree with an assertion in a
// test — the failure mode that makes an instrument worse than no instrument.
//
// Two rules keep this shareable, which is the point of a snapshot at all:
//
//   - No payload. Every field is a counter, a duration, a pubkey, a relay
//     URL or a reason string. There is no field a note body, a search query
//     or a media path could live in, and TestSnapshotHasNoPayloadShapedField
//     walks the struct to keep that a fact rather than an intention.
//   - Not the verbose path. Verbatim attributes belong to the hyfdebug sink
//     (cmd/hyfae_ffi/log_sink_debug.go), which is a different type in a
//     different build. The snapshot is safe to paste into a bug report; if
//     it ever needs a payload to answer a question, the question belongs to
//     the verbose path instead.
//
// It also does not import pkg/v3/repository: pkg/v3/network is the layer
// below the store in every production build, so the durability half of the
// Indexing panel arrives through IndexReader, implemented by whoever
// composes the node (the FFI root, hyfsim).

import (
	"context"
	"sync"
	"time"
)

// CoordSnapshot is one point-in-time reading of the three panels.
type CoordSnapshot struct {
	TakenAt   time.Time      `json:"takenAt"`
	Reading   ReadingPanel   `json:"reading"`
	Providing ProvidingPanel `json:"providing"`
	Indexing  IndexingPanel  `json:"indexing"`
	Counters  CountersPanel  `json:"counters"`
}

// ReadingPanel is "am I getting anything, and from where".
type ReadingPanel struct {
	// Capacity reports actual role admission and any degraded resource ceiling.
	Capacity RelayCapacityHealth `json:"capacity"`
	// Relays is one row per relay this node holds a liveness record for —
	// connected or not. A relay that is failing is the interesting case, so
	// the panel lists it with the error behind the failure rather than
	// omitting it (the difference between "the feed is empty" and "dns
	// failed for the relay, not the app").
	Relays []RelayReadout `json:"relays"`
	// Pending is the fetch side's outstanding work: what we are still
	// chasing and how long each request has been waiting.
	Pending PendingReadout `json:"pending"`
}

// RelayReadout is one relay's liveness as the view holds it.
type RelayReadout struct {
	ID            string    `json:"relay"`
	RelayType     string    `json:"relayType"`
	Connected     bool      `json:"connected"`
	Alive         bool      `json:"alive"`
	Pinned        bool      `json:"pinned"`
	UserDisabled  bool      `json:"userDisabled"`
	Subscriptions int       `json:"subscriptions"`
	LatencyMS     int       `json:"latencyMs"`
	Congested     bool      `json:"congested"`
	WipedForMe    bool      `json:"wipedForMe"`
	WipedAt       time.Time `json:"wipedAt,omitempty"`
	LastAttempt   time.Time `json:"lastAttempt,omitempty"`
	LastSuccess   time.Time `json:"lastSuccess,omitempty"`
	LastPublish   time.Time `json:"lastPublish,omitempty"`
	LastError     string    `json:"lastError,omitempty"`
	// Degraded is the failover trigger's verdict (relays-as-trackers
	// ticket 08): the relay's dial failures filled the window. The
	// diagnostics panel reads it as "unhealthy" beside the relay row.
	Degraded bool `json:"degraded,omitempty"`
	// Demoted marks an advertised relay replaced by automatic migration.
	// It remains pinned as a recovery target but leaves the advertised set.
	Demoted bool `json:"demoted,omitempty"`
	// Temporary marks a failover fallback (relays-as-trackers ticket
	// 08): the relay the node connected because its whole plan was
	// unreachable. Rendered temporary — never as a pin.
	Temporary bool `json:"temporary,omitempty"`
	// Usefulness is what this node's own filled wants say about the relay, on
	// the UsefulnessCredit scale (RelayRanker, relays-as-trackers ticket 03) —
	// the number that broke the tie when two relays covered the same people.
	// Zero means no evidence rather than a bad report: the ranker credits notes
	// this node went and dug for and did not already hold, so a relay we never
	// asked anything and one that never answered both read zero here, and the
	// liveness fields above are what tells those two apart.
	Usefulness float64 `json:"usefulness"`
}

// PendingReadout is Backfill's outstanding-work view.
type PendingReadout struct {
	// WantedIDs counts ids peers announced (via Have) that we do not hold;
	// the next sweep turns these into fetches.
	WantedIDs int `json:"wantedIds"`
	// InFlightFetches counts fetch handles awaiting an answer.
	InFlightFetches int `json:"inFlightFetches"`
	// OnDemandIDs and OnDemandProfiles are the "still loading" state the
	// app shows when a client opens something cold. RequestedAt plus the
	// snapshot's TakenAt is the age.
	OnDemandIDs      []RequestReadout `json:"onDemandIds,omitempty"`
	OnDemandProfiles []RequestReadout `json:"onDemandProfiles,omitempty"`
	// OnDemandReplies is RequestReplies' on-demand bookkeeping (ticket
	// 21) — a thread the user explicitly asked the network for replies
	// to, and how long ago.
	OnDemandReplies []RequestReadout `json:"onDemandReplies,omitempty"`
	// WantedIDList and ClosedDiscoveryWants are the automatic/background
	// side's itemized form of WantedIDs above (relays-as-trackers ticket
	// 14) — ids the sweep learned about via Have and still lacks, and
	// outstanding closed discovery wants (today: wiki saved-article gaps,
	// ticket 19) by d-tag. Read-only in the UI: there is no cancel for
	// these, since the gap each one chases is a real local absence the
	// next sweep just re-detects regardless.
	WantedIDList         []RequestReadout `json:"wantedIdList,omitempty"`
	ClosedDiscoveryWants []RequestReadout `json:"closedDiscoveryWants,omitempty"`
	// History is the persistent completed-request ledger (ticket 23), newest
	// satisfaction first. It shares this read so the requests screen needs no
	// second API or polling path. A store read failure degrades only this field;
	// the live pending rows above remain available.
	History []CompletedRequest `json:"history,omitempty"`
	// SubscriptionWants is the notice-subscription want ledger's own read
	// (subscription-liveness ticket 06's per-plane health): one row per
	// subscribed notice scope — the scope, the handle its kind-30008 want
	// was last published under, and when. A row with an empty handle is a
	// scope the projection has not yet published (the visible pending
	// state); the UpdatedAt age against RenegotiationWindow is the "next
	// due" the panel renders. A store read failure degrades only this
	// field.
	SubscriptionWants []SubscriptionWant `json:"subscriptionWants,omitempty"`
	// SearchWants is the standing-query ledger's own read (the
	// search-visibility ticket): one row per user-initiated explicit
	// search want still live — what was asked, when, and who has
	// answered so far. User-initiated by construction (only
	// RequestContentSearch/RequestTagSearch emissions enter the
	// ledger), so every row is cancelable; the requests screen's
	// Search-queries section renders these. Excluded rows age out with
	// every other want (prunePending); a cancelled row leaves at the
	// cancel itself.
	SearchWants []SearchWantReadout `json:"searchWants,omitempty"`
	// WantOutcomes is the silence-cost measurement (media-webrtc
	// ticket 11, report-only): what fraction of this node's published
	// wants ever heard a peer, how many aged out silent, how long
	// those dead ends burned, and how many emissions replaced an
	// unanswered want for the same target. It prices the DontHave
	// question — what requesters conflating "nobody has it" with
	// "nobody is listening" actually costs — before any wire change
	// is considered.
	WantOutcomes WantOutcomesReadout `json:"wantOutcomes"`
}

// WantOutcomesReadout is PendingReadout's want-silence tally
// (media-webrtc ticket 11, report-only). All counters are cumulative
// since process start; the dead-end horizon is the Backfill's own
// PendingTTL.
type WantOutcomesReadout struct {
	Published          int `json:"published"`
	Answered           int `json:"answered"`
	DeadEnd            int `json:"deadEnd"`
	DeadEndWaitSeconds int `json:"deadEndWaitSeconds"`
	Reissued           int `json:"reissued"`
}

// RequestKind identifies one standing-request readout and, through the
// user-created versus automatic split, its section on the requests screen.
// Persisted in request_history, so these wire values are compatibility surface.
const (
	RequestKindID       = "id"
	RequestKindProfile  = "profile"
	RequestKindReplies  = "replies"
	RequestKindWantedID = "wantedId"
)

// CompletedRequest is one successfully satisfied standing request with its full
// lifetime. Cancellation, timeout, and a profile walk that found nothing never
// produce this row: completion promises new local content, not merely teardown.
type CompletedRequest struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	RequestedAt time.Time `json:"requestedAt"`
	SatisfiedAt time.Time `json:"satisfiedAt"`
}

// RequestReadout is one on-demand request: what is being chased and since when.
type RequestReadout struct {
	ID          string    `json:"id"`
	RequestedAt time.Time `json:"requestedAt"`
}

// SearchWantReadout is one live user-initiated search want (the
// search-visibility ticket). The query and tags ARE the payload here —
// the user's own words, mirrored back for the row that asked for them —
// which is the one deliberate departure from the snapshot's no-payload
// rule and is covered below (TestSnapshot_SearchWantsCarryOnlyTheRow).
type SearchWantReadout struct {
	// Handle is the want-list correlation handle; the cancel op keys off it.
	Handle string `json:"handle"`
	// Query is the free-text ask (a content-search want); empty for a
	// tags-only row.
	Query string `json:"query,omitempty"`
	// Kinds are the local FTS indexes the want selects (1 posts,
	// wiki revisions).
	Kinds []int `json:"kinds,omitempty"`
	// Tags are the topic tags of a tag-search row; empty for a
	// query-only row.
	Tags []string `json:"tags,omitempty"`
	// PublishedAt is when the want went out; the age is the row's clock.
	PublishedAt time.Time `json:"publishedAt"`
	// ResponderCount is how many distinct peers have answered so far.
	ResponderCount int `json:"responderCount"`
	// Responders names up to [SearchWantResponderCap] of them (sorted
	// pubkeys), the "is anyone listening" evidence.
	Responders []string `json:"responders,omitempty"`
	// HaveCount is every Have the want has heard, repeats included.
	HaveCount int `json:"haveCount"`
}

// ProvidingPanel is "what did we answer, what did we refuse, and why".
type ProvidingPanel struct {
	// WantsReceived counts coordination requests seen, by kind, including
	// the ones we declined — the ratio of the two is the answer to "is
	// anyone asking me for anything".
	WantsReceived RequestCounts `json:"wantsReceived"`
	// Answered counts the replies we sent, by kind.
	Answered RequestCounts `json:"answered"`
	// Declined counts the requests we did NOT answer, keyed by the reason
	// string the decision returned (ticket 05's ServePolicy reason, or the
	// fulfiller's own reason today). This is the field that turns "it just
	// didn't load" into a sentence.
	Declined map[string]int `json:"declined"`
	// ServedItems/ServedPeers are the responder-side volume; ServedTo breaks
	// it per requester so "this peer never gets my posts" is readable.
	ServedItems int            `json:"servedItems"`
	ServedPeers int            `json:"servedPeers"`
	ServedTo    map[string]int `json:"servedTo,omitempty"`
	// Welcome is the welcome windows this node currently has open for
	// requesters it has no evidence about (relays-as-trackers ticket 05): what
	// each has already been given, and when their window rolls over. It is the
	// row that separates a gate that is working from a gate that is stuck —
	// "this peer gets 32 items an hour and has used 32" is a different finding
	// from "this peer gets nothing", and only the first is rate limiting.
	//
	// No omitempty, because the empty case is one of the answers: a meter
	// installed and unused marshals as [] and says "the gate is on and no
	// stranger has asked yet", while a node running with no policy at all — the
	// pre-ticket node, or one whose host turned the gate off — reports no field
	// to read. Omitting the empty slice would collapse those two into the same
	// absent key, which is the one distinction this row exists to keep.
	Welcome []WelcomeReadout `json:"welcome"`
	// Searches counts name/d-tag want resolutions and how many found
	// anything: a search want that always misses means the index behind it
	// is empty or stale, which no other panel would show.
	NameSearches   int `json:"nameSearches"`
	NameSearchHits int `json:"nameSearchHits"`
	DTagSearches   int `json:"dtagSearches"`
	DTagSearchHits int `json:"dtagSearchHits"`
}

// RequestCounts is one tally per coordination kind. The keys are fixed and
// enumerated by the call sites that fill them, so a missing key means "that
// path never ran" rather than a silent zero in a map.
type RequestCounts struct {
	Discovery  int `json:"discovery"`
	Fetch      int `json:"fetch"`
	Have       int `json:"have"`
	Marker     int `json:"marker"`
	Reject     int `json:"reject"`
	RelayLists int `json:"relayLists"`
	// Reconciliation counts kind-21009 frames — the Negentropy session's
	// negotiation cost, the number the Have-enumeration comparison cites.
	Reconciliation int `json:"reconciliation"`
}

// IndexingPanel is "what do we actually have, and how stale is it". The
// durability half arrives from the composition root through IndexReader; the
// fields here are what a node can answer about its own indexes without
// importing the store.
type IndexingPanel struct {
	// NodeRelayRows is the size of the NIP-65 directory (rows, not
	// pubkeys) and NodeRelayHolders the distinct pubkeys in it — the
	// difference between "we indexed one list" and "we know where anybody
	// lives".
	NodeRelayRows    int `json:"nodeRelayRows"`
	NodeRelayHolders int `json:"nodeRelayHolders"`
	// NewestListAgeSeconds is how long ago the most recent advertised-list
	// edition was stamped, so a directory that stopped updating reads as
	// stale instead of as a working directory. Negative means unknown.
	NewestListAgeSeconds float64 `json:"newestListAgeSeconds"`
	// OwnList is this node's own advertised list as we published it.
	OwnList OwnListReadout `json:"ownList"`
	// HeldAuthors counts authors we hold at least one item for (SeenOn
	// coverage) — the denominator every "did the fetch work?" question needs.
	HeldAuthors int `json:"heldAuthors"`
}

// OwnListReadout is our own kind-10002's state: whether it is out there,
// what it says, and how old the edition we queued was.
type OwnListReadout struct {
	Published   bool      `json:"published"`
	Relays      []string  `json:"relays,omitempty"`
	PublishedAt time.Time `json:"publishedAt,omitempty"`
}

// CountersPanel is the emission side: what this node put on the wire, which
// is what an amplification budget is spent on (ticket 07's assertions read
// these fields rather than counting log lines).
type CountersPanel struct {
	// Emitted counts coordination events this node sent, by kind.
	Emitted RequestCounts `json:"emitted"`
}

// IndexReader supplies the durability half of the Indexing panel. Declared
// here and implemented upstack so this package keeps its place below the
// store; a node without one reports zeros rather than guesses.
type IndexReader interface {
	ReadIndexing(ctx context.Context, now time.Time) (IndexingPanel, error)
}

// CoordRecorder is the seam the coordination components increment: the
// fulfiller at its serve/decline points, the backfill at its emissions, the
// rendezvous module at a relay-list publish or ingest. It is an interface for
// the reason the ticket gives — a test can hand a counting fake and assert the
// snapshot's figures equal the fake's tally, which is the guard that the
// instrument and the assertions cannot drift apart.
//
// Components default the field to (*NetState)(nil) rather than nil: the
// methods above are nil-receiver safe, so an unwired component counts
// nothing with a plain call instead of a nil-interface panic and without a
// guard at every one of the dozen sites. A caller that wants the figures
// installs a real *NetState with the setter each component already has for
// its other recorder (SetServeRecorder and friends).
type CoordRecorder interface {
	// RecordEmitted counts a coordination event this node sent: "discovery",
	// "fetch", "have", "marker", "reject", and "relayList". A kind
	// the recorder does not know is dropped, so a new kind reaches the
	// screen by adding a row to RequestCounts — never by silently
	// disappearing into a default case.
	RecordEmitted(kind string)
	// RecordReceived counts a coordination event of that kind this node saw,
	// including ones it will not answer.
	RecordReceived(kind string)
	// RecordAnswered counts a reply sent for a request this node saw.
	RecordAnswered(kind string)
	// RecordDeclined counts a request we did not answer, under the reason the
	// decision returned — the same string the caller returns upward, so the
	// screen and the code cannot say two different things.
	RecordDeclined(reason string)
	// RecordServed counts content items delivered to one requester.
	RecordServed(requester string, items int)
	// RecordSearch counts one index-backed want resolution (kind "name" or
	// "dtag") and how many ids the index had for it.
	RecordSearch(kind string, hits int)
	// SetOwnRelayList records the list this node published as its own
	// (ticket 01), so the screen can say what we advertise and how old it is.
	SetOwnRelayList(relays []string, publishedAt time.Time)
}

var _ CoordRecorder = (*NetState)(nil)

// NetState is the recorder and the assembler: the object the fulfiller,
// the backfill and the rendezvous module increment, and the object a caller
// calls Snapshot on. One instance per node, built by the composition root.
type NetState struct {
	view     *NetworkView
	conn     *ConnectionManager
	backfill *Backfill
	index    IndexReader
	// rank is the relay-usefulness measurement (relays-as-trackers ticket 03),
	// installed by the composition root beside the preference it also feeds.
	// Read, never written, here: the panel reports the same numbers the
	// selection used, which is the only way a screenshot can explain a choice.
	rank *RelayRanker
	// welcome is the same meter the installed ServePolicy spends from
	// (relays-as-trackers ticket 05), read rather than written for the same
	// reason rank is. Two copies of "who has been given what" — one the gate
	// spends and one the screen shows — is how a panel starts lying.
	welcome *WelcomeAllowance

	mu sync.Mutex
	// Emission counters, the received/answered/declined tallies and the
	// serving volume: everything Snapshot reports that a view or a
	// connection manager does not already own.
	emitted                      RequestCounts
	received                     RequestCounts
	answered                     RequestCounts
	declined                     map[string]int
	servedItems                  int
	servedTo                     map[string]int
	nameSearches, nameSearchHits int
	dtagSearches, dtagSearchHits int
	// ownList is set by the relay-list publisher (ticket 01) so the screen
	// can say "we advertise these three relays, since 14:02".
	ownList OwnListReadout
}

// NewNetState builds the recorder. view and conn may be nil (a unit test of
// one component), in which case the corresponding rows read empty rather
// than panicking — a diagnostics path that can crash the thing it is
// observing is worse than no diagnostics.
func NewNetState(view *NetworkView, conn *ConnectionManager) *NetState {
	return &NetState{
		view:     view,
		conn:     conn,
		declined: map[string]int{},
		servedTo: map[string]int{},
	}
}

// SetBackfill points the snapshot at a backfill's outstanding work.
func (s *NetState) SetBackfill(b *Backfill) { s.backfill = b }

// SetIndexReader installs the durability half. Called by the composition
// root after the store exists; nil leaves those fields zero.
func (s *NetState) SetIndexReader(r IndexReader) { s.index = r }

// SetRelayRanker points the relay rows at this node's measured usefulness
// (relays-as-trackers ticket 03). The composition root installs it in the same
// call that installs the ranker's other consumer, NetworkView's tie-break, so a
// screenshot can explain the choice the selection actually made rather than a
// second measurement of the same question.
func (s *NetState) SetRelayRanker(rank *RelayRanker) { s.rank = rank }

// SetWelcomeMeter points the providing panel at the welcome allowance the
// serving policy spends from (relays-as-trackers ticket 05). The composition
// root passes the meter the same gate hands the fulfiller, so the window a
// screen reports as spent is the one that produced the decline next to it.
// nil — a node running with the gate off — reports no rows rather than rows of
// zeros, because a stranger's window that was never installed is not a finding.
func (s *NetState) SetWelcomeMeter(w *WelcomeAllowance) { s.welcome = w }

// The recorder side. Methods are nil-receiver safe so an unwired component
// (a unit test standing one Fulfiller) increments nothing and crashes
// nothing, without every call site needing a guard.

// RecordEmitted counts a coordination event this node sent.
func (s *NetState) RecordEmitted(kind string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	addRequestCount(&s.emitted, kind)
}

// RecordReceived counts a coordination request this node saw, whether or not
// it answered.
func (s *NetState) RecordReceived(kind string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	addRequestCount(&s.received, kind)
}

// RecordAnswered counts a coordination reply this node sent for a request.
func (s *NetState) RecordAnswered(kind string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	addRequestCount(&s.answered, kind)
}

// RecordDeclined counts a request we did not answer, under the reason the
// decision returned. The reason string is the deliverable: it is what the
// diagnostics screen shows and what a test asserts on, so callers pass the
// same string they return to their caller rather than a second label.
func (s *NetState) RecordDeclined(reason string) {
	if s == nil {
		return
	}
	if reason == "" {
		// An unlabelled refusal would be a counter nobody can act on. It
		// still gets counted — losing the event is worse than a vague key.
		reason = "unspecified"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.declined[reason]++
}

// RecordServed counts items this node delivered to one requester.
func (s *NetState) RecordServed(requester string, items int) {
	if s == nil || items <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.servedItems += items
	s.servedTo[requester] += items
}

// RecordSearch counts one name-or-d-tag want resolution and whether the
// index had anything for it. kind is "name" or "dtag".
func (s *NetState) RecordSearch(kind string, hits int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch kind {
	case "name":
		s.nameSearches++
		if hits > 0 {
			s.nameSearchHits++
		}
	case "dtag":
		s.dtagSearches++
		if hits > 0 {
			s.dtagSearchHits++
		}
	}
}

// SetOwnRelayList records what we published as our own advertised list.
func (s *NetState) SetOwnRelayList(relays []string, publishedAt time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ownList = OwnListReadout{Published: true, Relays: relays, PublishedAt: publishedAt}
}

func addRequestCount(c *RequestCounts, kind string) {
	switch kind {
	case "discovery":
		c.Discovery++
	case "fetch":
		c.Fetch++
	case "have":
		c.Have++
	case "marker":
		c.Marker++
	case "reject":
		c.Reject++
	case "relayList":
		c.RelayLists++
	case "reconciliation":
		c.Reconciliation++
	}
}

// Snapshot assembles the three panels. It never blocks on the store longer
// than the caller's context allows, and a failing IndexReader degrades to
// zeros with the live panels intact: half a snapshot still answers
// "are we connected to anything".
func (s *NetState) Snapshot(ctx context.Context) CoordSnapshot {
	now := time.Now()
	snap := CoordSnapshot{TakenAt: now}
	if s == nil {
		return snap
	}

	s.mu.Lock()
	snap.Providing = ProvidingPanel{
		WantsReceived:  s.received,
		Answered:       s.answered,
		Declined:       cloneCounts(s.declined),
		ServedItems:    s.servedItems,
		ServedPeers:    len(s.servedTo),
		ServedTo:       cloneCounts(s.servedTo),
		NameSearches:   s.nameSearches,
		NameSearchHits: s.nameSearchHits,
		DTagSearches:   s.dtagSearches,
		DTagSearchHits: s.dtagSearchHits,
	}
	snap.Counters.Emitted = s.emitted
	own := s.ownList
	s.mu.Unlock()

	snap.Reading.Relays = s.relayReadouts()
	if s.conn != nil {
		snap.Reading.Capacity = s.conn.RelayCapacityHealth()
	}
	snap.Reading.Pending = s.backfill.PendingContext(ctx)
	// The welcome rows come off the meter's own lock rather than s.mu, after the
	// unlock above: it is another object's state, and reading it must not prune,
	// expire or otherwise spend a window (WelcomeAllowance.Readout's rule).
	snap.Providing.Welcome = s.welcome.Readout()

	snap.Indexing = IndexingPanel{OwnList: own, NewestListAgeSeconds: -1}
	if s.index != nil {
		if got, err := s.index.ReadIndexing(ctx, now); err == nil {
			got.OwnList = own
			snap.Indexing = got
		}
	}
	// Read off the view rather than the store, and after whichever panel won
	// above: the address book is in-memory by design (a stranger's announcement
	// is knowledge, not content — nothing in the store holds it), and a number
	// that came from the store reader would be zero on every host that has no
	return snap
}

// relayReadouts lists every relay the view knows about, whether or not a
// connection currently stands — the failing relay is the one a reader needs.
func (s *NetState) relayReadouts() []RelayReadout {
	if s.view == nil {
		return nil
	}
	connected := map[string]struct{}{}
	if s.conn != nil {
		for _, id := range s.conn.ConnectedRelayIDs() {
			connected[id] = struct{}{}
		}
	}
	pinned := map[string]struct{}{}
	for _, r := range s.view.PinnedRelays() {
		pinned[r.ID] = struct{}{}
	}
	// Credit is keyed by relay ID here rather than listed alongside: a relay the
	// ranker has an opinion about but the view has never heard of is not a relay
	// the user has, and a relay the view knows and the ranker does not is the
	// ordinary case of a fresh connection.
	credit := map[string]float64{}
	for _, row := range s.rank.Readout() {
		credit[row.RelayID] = row.Credit
	}
	out := make([]RelayReadout, 0, len(s.view.KnownRelayIDs()))
	for _, id := range s.view.KnownRelayIDs() {
		h := s.view.Health(id)
		relay, _ := s.view.RelayByID(id)
		out = append(out, RelayReadout{
			ID:            id,
			RelayType:     RelayTypeName(relay.Type),
			Connected:     contains(connected, id),
			Alive:         h.Alive,
			Pinned:        contains(pinned, id),
			UserDisabled:  s.view.IsUserDisabled(id),
			Subscriptions: h.SubCount,
			LatencyMS:     h.LatencyMS,
			Congested:     s.view.CongestionPenalty(id) > 0,
			WipedForMe:    h.WipedForMe,
			WipedAt:       h.WipedAt,
			LastAttempt:   h.LastSeen,
			LastSuccess:   h.LastAlive,
			LastPublish:   h.LastPublish,
			LastError:     h.LastErr,
			Degraded:      h.Degraded,
			Demoted:       s.view.IsDemoted(id),
			Temporary:     s.view.IsTemporary(id),
			Usefulness:    credit[id],
		})
	}
	return out
}

func cloneCounts(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func contains(set map[string]struct{}, key string) bool {
	_, ok := set[key]
	return ok
}
