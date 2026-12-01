package network

import (
	"context"
	"log"
	"math"
	"sort"
	"sync"
	"time"
)

// NetworkView is the shared, mutable picture of the network that decouples policy
// from mechanism. BackgroundServices and ConnectionManager *write* observations
// into it; Rendezvous only *reads* it when planning. Keeping the data flow
// one-directional (nothing calls back into ConnectionManager) is what lets
// Rendezvous stay a pure, testable planner.
//
//	Subscriber ─┐
//	Healer     ─┼─ write ─► NetworkView ─ read ─► Rendezvous
//	Signaler   ─┘               ▲
//	ConnectionManager ──────────┘ (dial outcomes)
//
// One writer lives outside this package: the topic module (ticket 10)
// writes the discovered-relay surface via SetDiscoveredRelays — the same
// write-only direction, just arriving through the module system rather
// than a network-layer service.
type NetworkView struct {
	mu sync.RWMutex

	// relayLists maps a pubkey to the relays it advertises (NIP-65 kind:10002).
	// Written by the relay-list subscription and by Signaler negotiation.
	relayLists map[string][]Relay

	// liveness maps a relay ID to its last observed health (NIP-66 + local dials).
	liveness map[string]RelayHealth

	// transports maps a transport to whether it is currently usable locally
	// (e.g. tor daemon up, yggdrasil peered). Absent means "assume usable".
	transports map[Transport]bool

	// registry maps a relay ID to the full Relay (with its transport addresses),
	// so relays surfaced only by tag activity or coverage are still dialable.
	// Populated whenever we learn a relay's addresses.
	registry map[string]Relay

	// tagActivity maps a topic tag to per-relay decayed observation
	// tallies (network-pooling ticket 07): counts plus each entry's
	// last-observation instant, so reads score by recency — count
	// multiplied by 2^(-age/RelayActivityHalfLife) — without any
	// background sweeping. We route a tag's traffic to the relays where
	// it is most active *now*, not where it once was loudest.
	tagActivity map[string]map[string]relayActivity
	// now is the clock seam decay math reads (the RelayRanker.now
	// pattern): tests pin "twenty days ago" to one answer instead of
	// wall time. Nil means time.Now.
	now func() time.Time

	// tagActivityDeltas accumulates observations since the last durable
	// flush (network-resilience ticket 02): the ingest path stays
	// in-memory-only (an SQL write per tag per note would put the hot
	// path on disk), and a background flusher — the healer's one-minute
	// tick — drains these into the tag_activity table. Seeding at boot
	// reads the same table back, which is what makes a restart remember
	// where a topic lives. Keyed like tagActivity.
	tagActivityDeltas map[string]map[string]int

	// tagActivityPeerDeltas and tagActivityServeDeltas are the
	// people-discovery half (people-discovery ticket 01): who was
	// observed participating in a tag — posting into it (peer) versus
	// answering a tag-shaped want with content (serve, the scarcer
	// cooperation signal that outranks posting in the read). Same
	// write-behind discipline as the relay deltas: the pump records in
	// memory, the healer's flush drains them into the atlas's
	// peer-kind rows.
	tagActivityPeerDeltas  map[string]map[string]int
	tagActivityServeDeltas map[string]map[string]int

	// discovered maps a topic tag to the relay set adopted from trusted
	// peers' kind:30002 signals (ticket 10) — distinct from tagActivity's
	// own local observation counts: a discovered relay is a WoT-weighted
	// recommendation, not something this node has watched traffic on.
	discovered map[string][]Relay

	// peerCongestion maps a relay ID to the trusted congestion notices reported
	// against it. Entries carry an expiry and are pruned lazily on read.
	peerCongestion map[string][]congestionEntry

	// trustedFriends is the legacy-named set of followed pubkeys (ticket 18's
	// bootstrap fallback): pushed in by modules/rendezvous, which owns the
	// follow read this package may not depend on directly. These authors'
	// advertised relays already live in relayLists/registry like anyone
	// else's — this set only answers "which of those pubkeys may I treat as
	// a second bootstrap source."
	trustedFriends map[string]struct{}

	// trust gates who may influence our relay choices. nil ⇒ no gating (all
	// notices accepted); otherwise a notice is applied only if the sender's trust
	// is at least minTrust.
	trust    TrustOracle
	minTrust float64

	// emission is flood-control ticket 01's ingestion-side budget:
	// clearing the minTrust gate above only proves a sender is trusted
	// ENOUGH to be heard at all, not that they may be heard unboundedly
	// — TrustOracle's bare float has no "known" bit to classify a finer
	// Verdict from, so every sender who reaches this point is metered
	// at the unknown tier regardless of how far above minTrust they
	// sit. A trusted-but-compromised peer repeating a false congestion
	// or migration claim now costs itself headroom instead of costing
	// nothing.
	emission *EmissionLimiter

	// relayPref ranks relays that cover exactly the same people against each
	// other (relays-as-trackers ticket 03): the higher-scoring one is chosen.
	// nil — the default, and what a node that never installed a RelayRanker
	// keeps — breaks the tie by relay ID exactly as it did before this seam
	// existed, so installing one is the only thing that can change a
	// selection here. Read under mu like every other field.
	relayPref func(relayID string) float64
	// relayFacts holds each relay's fetched NIP-11 facts (network-pooling
	// ticket 01): what the relay itself says it accepts and caps. Written
	// only by OnDialFetchFacts (the dial-triggered async fetch), read by
	// publish plans, the sub-budget filter, and readouts. The
	// factsNextTry / factsBackoff / factsInFlight trio is that fetch's
	// cadence machinery: one fetch per relay per NIP11FactsTTL, doubling
	// backoff on failure, never two in flight at once.
	relayFacts    map[string]RelayFacts
	factsNextTry  map[string]time.Time
	factsBackoff  map[string]time.Duration
	factsInFlight map[string]bool
	nip11         NIP11Fetcher
	// followObserved tracks per followed author the newest note timestamp
	// observed and when the entry was last written (network-pooling ticket
	// 08) — the observer-side gap signal exchanged in kind-30009 reports.
	// The tracked set is exactly the follow graph (TrackFollows re-seeds
	// it), so the map is bounded by the follow set by construction and
	// strangers never get entries however many of their notes stream past.
	followObserved map[string]FollowStamp
	// monitorFacts holds NIP-66 monitor reports per (relay URL, monitor
	// pubkey) — kept verbatim, never merged, so cross-monitor agreement
	// stays decidable at read time (MonitorConsensus, network-pooling
	// ticket 02). Third-party public events, read-only: nothing here is
	// ever re-emitted, so no budget is spent.
	monitorFacts map[string]map[string]RelayMonitorFact
	// relayVerdicts holds peer verdict reports per (relay, reporter)
	// (network-pooling ticket 04): dead / wiped-content / wiped-identity,
	// one-hop, trust-gated, TTL'd, activated only by K=2 agreement. A
	// negative claim about a relay, so one reporter is never enough —
	// see verdicts.go's verdictReporters.
	relayVerdicts map[string]map[string]verdictReport
	// peerCapabilities is the ingested kind-11004 person-document map
	// (network-pooling ticket 10): pubkey → published protocol set. Read
	// by planners as a map lookup — never a probe, never a timer; a
	// missing entry means "stock nostr client" per the grilled default.
	peerCapabilities map[string]map[string]bool
	// capableActive is the want planner's recency index (ticket 10,
	// consumer 4): capable peer → when last seen active, LRU-bounded.
	capableActive map[string]time.Time
	// pinned holds relays the user added manually. They are never dropped by
	// automatic convergence, so manual and automatic selection coexist:
	// Convergence always keeps every pinned relay connected regardless of
	// whether it also wins coverage selection.
	pinned map[string]Relay

	// userDisabled holds the user's off-verdicts (lvp-finishing ticket
	// 02), the inverse of pinned: relays the node would otherwise use
	// (a bootstrap fallback, a discovered adoptee, a pin) that the user
	// explicitly turned off. Excluded from every plan, both directions.
	userDisabled map[string]bool

	// publishTargets maps relay ID to the newest note this node
	// published and when (main-functions ticket 06): the canary's
	// probe input. Written by ConnectionManager's publish path as
	// each relay accepts a note, so the set is exactly "where our own
	// content actually is", not where the plan meant to put it.
	publishTargets map[string]publishTarget
	// identityTargets maps relay ID to the newest event of each
	// identity-critical kind (CanaryIdentityKinds) the node published
	// there (relays-as-trackers ticket 17): a dedicated per-kind probe
	// input alongside publishTargets above, so the canary can notice a
	// relay silently dropping just the profile or the relay-list even while
	// it still serves the author's newest ordinary note. Only kinds in
	// CanaryIdentityKinds are ever stored here -- a small, fixed set, not
	// a log of every kind ever published.
	identityTargets map[string]map[int]publishTarget
	// temporary holds the failover fallback's relays (relays-as-trackers
	// ticket 03): learned routes the node connected because its whole plan
	// was unreachable, used until the real plan recovers. Deliberately not
	// durable and never advertised — a fallback is this session's crutch,
	// and only the user's pin makes a relay permanent. Bounded: the oldest
	// entry is evicted at TemporaryRelayCap.
	temporary map[string]time.Time
	// demoted holds the automatic migration's deprioritization windows
	// (relays-as-trackers ticket 04): relay → demoted-until. Session
	// state; a relay inside its window stays dialable but ranks below the
	// healthy alternatives, so the old route survives without dominating.
	demoted map[string]time.Time
	// dialWatcher, when set, observes every dial result RecordDial
	// records — failover service's failure-window input
	// (relays-as-trackers ticket 03). Invoked outside view's lock;
	// watcher must not call back into view synchronously.
	dialWatcher DialWatcher

	// Post-notice forwarding state (forwarding ticket): the covered-set
	// gate's raw inputs. Claims are recorded ungated by trust — adoption
	// is computed at read time from the notice-trust reader plus the
	// presence cross-check — and everything ages out with the claimant's
	// presence freshness, so no reaper runs.
	//
	// forwarderClaims: subject key (ClaimDTag form) -> claimant ->
	// edition time. A Retracted edition deletes the claimant's entry.
	// forwarderPresence: claimant -> the relays its latest presence
	// edition lists, with that edition's timestamp.
	// forwarderAcks (ticket 12): subject key -> claimant -> the last
	// SubscriptionAck that claimant's subscriber-side receipt recorded
	// here — the ack-backed half of the covered-set gate, fed through
	// Backfill's seam (SetNoticeAckSink), aged by the same freshness
	// window, pruned with the claims.
	// noticeDeliveries (ticket 12): claimant -> the count of notices
	// this viewer actually surfaced from that forwarder — the
	// viewer-local delivery ordering's In-counter. Bounded with the
	// claim set: a pubkey that no longer holds claim, ack or presence
	// keeps no counter.
	forwarderClaims   map[string]map[string]time.Time
	forwarderPresence map[string]forwarderPresence
	forwarderAcks     map[string]map[string]time.Time
	noticeDeliveries  map[string]int
	// coveredGrace/coveredHold (ticket 12's hysteresis): subjectKey →
	// the last time the subject held ≥2 qualifying claimants, and that
	// last-good set. The hysteresis keeps the covered set closed through
	// the replan storms' timing gaps (the death spiral the static-overlay
	// study observed: without the hold, the trim starves the claim/
	// presence ingestion, the qualifying count falls under K, the plan
	// flaps). Past NoticeRenegotiationWindow the set opens honestly and
	// the renegotiation decides.
	coveredGrace map[string]time.Time
	coveredHold  map[string][]string
	// noticeTrustReader, when set, scores a claimant's notice
	// truthfulness (the fn:notifications axis). Injected so the network
	// layer never imports the WoT engine; nil means no claim is ever
	// adoptable (fail-closed).
	noticeTrustReader func(pubkey string) float64
	// onNoticeAcksChanged, when set, fires whenever a subscription ack
	// is recorded — the covered set's input changed, and the notice REQ
	// leg's Authors need a replan to pick the new set up. nil (the
	// tests' default) keeps the record silent.
	onNoticeAcksChanged func()
}

// forwarderPresence is one claimant's latest presence edition.
type forwarderPresence struct {
	relays []string
	at     time.Time
}

// publishTarget is one relay's newest own-note record: the note id the
// canary re-requests and the publish time that decides which of two
// racing records wins.
type publishTarget struct {
	noteID string
	at     time.Time
}

// congestionEntry is one trusted peer's congestion report about a relay.
type congestionEntry struct {
	suggested string
	tag       string
	expiresAt time.Time
}

// TrustOracle scores how much a pubkey's relay-coordination signals should be
// believed. It is injected so the network layer never imports the WoT engine
// directly; the app adapts wot.WoTEngine.GetScore to this interface.
type TrustOracle interface {
	Trust(pubkey string) float64
}

// RelayHealth is what we currently know about a relay's reachability and load.
type RelayHealth struct {
	Alive    bool
	LastSeen time.Time
	// LastAlive is when the relay last answered anything successfully —
	// LastSeen stamps every attempt, this stamps only the successes, which
	// is what a dead-dial verdict's threshold reads (network-pooling
	// ticket 04): "hasn't answered in three days" is a claim about
	// successes, not about our attempts.
	LastAlive time.Time
	LatencyMS int
	// SubCount is how many live subscriptions we currently hold on the relay — a
	// local proxy for how hard we are leaning on it.
	SubCount int
	// Congested is the local detector's overload verdict. Expiring trusted peer
	// reports stay in peerCongestion; CongestionPenalty combines both sources.
	Congested bool
	// WipedForMe is the canary's wiped verdict (main-functions ticket
	// 06): this node's recently-published content has vanished from the
	// relay (N consecutive canary misses). The relay may be perfectly
	// healthy for everyone else — the verdict is scoped to *our*
	// content's presence on it.
	WipedForMe bool
	// WipedAt is when the wiped verdict was set; zero when not wiped.
	WipedAt time.Time
	// LastErr is the reason behind Alive: the error the last connection or
	// round trip failed with, cleared on a success. Alive alone says a relay is
	// not reachable; this says what "not" was, which is the difference between
	// a support question ("the feed is empty") and an answer ("dns failure for
	// the relay, not the app"). User-testing ticket 02's seed report carries it
	// verbatim for exactly that reason.
	LastErr string
	// Degraded is the failover trigger's verdict (relays-as-trackers
	// ticket 03): FailoverFailureThreshold failed dials inside
	// FailoverFailureWindow. Set by the failover service, cleared by the
	// next successful dial — a working dial is the disproof — so
	// degradation needs no recovery timer of its own. DegradedAt is when
	// the verdict was set; zero when not degraded.
	Degraded   bool
	DegradedAt time.Time
}

// NewNetworkView creates an empty view.
func NewNetworkView() *NetworkView {
	return &NetworkView{
		relayLists:             make(map[string][]Relay),
		liveness:               make(map[string]RelayHealth),
		transports:             make(map[Transport]bool),
		registry:               make(map[string]Relay),
		tagActivity:            make(map[string]map[string]relayActivity),
		now:                    time.Now,
		tagActivityDeltas:      make(map[string]map[string]int),
		tagActivityPeerDeltas:  make(map[string]map[string]int),
		tagActivityServeDeltas: make(map[string]map[string]int),
		relayFacts:             make(map[string]RelayFacts),
		factsNextTry:           make(map[string]time.Time),
		factsBackoff:           make(map[string]time.Duration),
		factsInFlight:          make(map[string]bool),
		followObserved:         make(map[string]FollowStamp),
		monitorFacts:           make(map[string]map[string]RelayMonitorFact),
		relayVerdicts:          make(map[string]map[string]verdictReport),
		peerCapabilities:       make(map[string]map[string]bool),
		capableActive:          make(map[string]time.Time),
		discovered:             make(map[string][]Relay),
		peerCongestion:         make(map[string][]congestionEntry),
		pinned:                 make(map[string]Relay),
		userDisabled:           make(map[string]bool),
		temporary:              make(map[string]time.Time),
		demoted:                make(map[string]time.Time),
		publishTargets:         make(map[string]publishTarget),
		identityTargets:        make(map[string]map[int]publishTarget),
		emission:               NewEmissionLimiter(nil),
		trustedFriends:         make(map[string]struct{}),
		forwarderClaims:        make(map[string]map[string]time.Time),
		forwarderPresence:      make(map[string]forwarderPresence),
		forwarderAcks:          make(map[string]map[string]time.Time),
		noticeDeliveries:       make(map[string]int),
		coveredGrace:           make(map[string]time.Time),
		coveredHold:            make(map[string][]string),
	}
}

// ─── User-disabled relays ──────────────────────────────────────────────────────

// SetUserDisabled records the user's verdict on a relay (lvp-finishing
// ticket 02). A disabled relay is excluded from every plan the view feeds
// -- rankEndpoints skips it, the pump's fallback union drops it, and
// Convergence neither connects nor keeps it. The relay module persists the
// same verdict in the store and restores it here at Provision.
func (v *NetworkView) SetUserDisabled(id string, disabled bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if disabled {
		v.userDisabled[id] = true
	} else {
		delete(v.userDisabled, id)
	}
}

// RecordPublishTarget remembers that relayID now carries noteID of ours,
// published at at (main-functions ticket 06). The newest note wins, so
// racing fan-out records cannot regress the probe target.
func (v *NetworkView) RecordPublishTarget(relayID, noteID string, at time.Time) {
	if relayID == "" || noteID == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if cur, ok := v.publishTargets[relayID]; ok && !at.After(cur.at) {
		return
	}
	v.publishTargets[relayID] = publishTarget{noteID: noteID, at: at}
}

// PublishTarget returns the newest own-note this node published to
// relayID, and when. ok is false when nothing of ours ever landed
// there — a relay with no target is not canary-checked (there is
// nothing to re-request).
func (v *NetworkView) PublishTarget(relayID string) (noteID string, at time.Time, ok bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	t, ok := v.publishTargets[relayID]
	return t.noteID, t.at, ok
}

// PublishTargetRelays returns every relay this node has published to,
// ID-ordered for determinism — the canary's enumeration.
func (v *NetworkView) PublishTargetRelays() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.publishTargets))
	for id := range v.publishTargets {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// RecordIdentityTarget remembers that relayID now carries noteID as the
// newest event of kind this node published (ticket 17's dedicated per-kind
// target). Kinds outside CanaryIdentityKinds are silently ignored -- the
// map stays a small, fixed set, never a log of every kind ever published.
// The newest event per (relay, kind) wins, same monotonic rule as
// RecordPublishTarget.
func (v *NetworkView) RecordIdentityTarget(relayID string, kind int, noteID string, at time.Time) {
	if relayID == "" || noteID == "" || !isCanaryIdentityKind(kind) {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	byKind, ok := v.identityTargets[relayID]
	if !ok {
		byKind = make(map[int]publishTarget)
		v.identityTargets[relayID] = byKind
	}
	if cur, ok := byKind[kind]; ok && !at.After(cur.at) {
		return
	}
	byKind[kind] = publishTarget{noteID: noteID, at: at}
}

// IdentityTarget returns the newest known event of kind this node published
// to relayID, among CanaryIdentityKinds. ok is false when nothing of that
// kind ever landed there.
func (v *NetworkView) IdentityTarget(relayID string, kind int) (noteID string, at time.Time, ok bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	byKind, found := v.identityTargets[relayID]
	if !found {
		return "", time.Time{}, false
	}
	t, ok := byKind[kind]
	return t.noteID, t.at, ok
}

// IdentityTargetRelays returns every relay with a recorded target for
// kind, ID-ordered for determinism -- the canary's per-kind enumeration.
func (v *NetworkView) IdentityTargetRelays(kind int) []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.identityTargets))
	for relayID, byKind := range v.identityTargets {
		if _, ok := byKind[kind]; ok {
			out = append(out, relayID)
		}
	}
	sort.Strings(out)
	return out
}

// IsUserDisabled reports whether the user turned this relay off.
func (v *NetworkView) IsUserDisabled(id string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.userDisabled[id]
}

// ─── Pinned relays ─────────────────────────────────────────────────────────────

// PinRelay marks relay as manually added: Convergence keeps it connected
// regardless of coverage selection and never disconnects it automatically.
func (v *NetworkView) PinRelay(relay Relay) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pinned[relay.ID] = relay
	v.registry[relay.ID] = relay
}

// UnpinRelay removes relay from the pinned set. It remains connected only if
// automatic coverage selection still wants it.
func (v *NetworkView) UnpinRelay(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.pinned, id)
}

// PinnedRelays returns every manually pinned relay, ID-ordered for
// determinism.
func (v *NetworkView) PinnedRelays() []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]Relay, 0, len(v.pinned))
	for _, r := range v.pinned {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PinnedRelayIDs is the pinned set as a lookup, for plan filters that
// exempt the user's explicit choices from a budget rule.
func (v *NetworkView) PinnedRelayIDs() map[string]struct{} {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make(map[string]struct{}, len(v.pinned))
	for id := range v.pinned {
		out[id] = struct{}{}
	}
	return out
}

// WithinSubCap filters relays whose fetched NIP-11 facts declare a
// subscription ceiling the relay is already at: the live leg count
// (RelayHealth.SubCount, mirrored by the connection manager's incSub/
// decSub) has reached facts.MaxSubscriptions, so another standing
// subscription there would be silently ignored. Pinned relays are exempt
// (the user's pin is not a budget question); relays without facts or
// without a declared ceiling are always kept — unknown never means capped.
func (v *NetworkView) WithinSubCap(relays []Relay, pinned map[string]struct{}) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	kept := make([]Relay, 0, len(relays))
	for _, relay := range relays {
		if _, isPinned := pinned[relay.ID]; isPinned {
			kept = append(kept, relay)
			continue
		}
		facts, ok := v.relayFacts[relay.ID]
		if !ok || facts.MaxSubscriptions <= 0 {
			kept = append(kept, relay)
			continue
		}
		if v.liveness[relay.ID].SubCount < facts.MaxSubscriptions {
			kept = append(kept, relay)
		}
	}
	return kept
}

// ─── Relay lists (NIP-65) ─────────────────────────────────────────────────────

// SetRelayList records the relays a pubkey advertises, replacing any prior list.
// Each relay is also folded into the registry so it can be dialed even when later
// surfaced only by ID (via tag activity or coverage selection).
//
// Folded, not written over. What a kind-10002 hands us is an ID and a role; the
// registry's entry for that ID may also hold the address a pin or a dial left
// there, and overwriting it with the bare claim deleted that address — which took
// every relay we learned about from someone else's list out of every plan the
// planner produces, because bestEndpoint drops a relay with no address (issue 09,
// measured: a pinned relay's author-outbox leg came back empty once a peer's list
// named it). The stored list stays the peer's claim: addresses belong to the
// registry, and the read side resolves them there.
func (v *NetworkView) SetRelayList(pubkey string, relays []Relay) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.relayLists[pubkey] = relays
	for _, r := range relays {
		v.registry[r.ID] = v.foldedLocked(r)
	}
}

// foldedLocked returns what to remember about claim's ID, given what this node
// already knows about it. Callers hold the write lock.
//
// One rule, applied to three fields: what a wire source did not say is not
// evidence that it is not so.
//
//   - No addresses: the registry is the thing that knows addresses (a Relay is an
//     identity, not a URL), so a claim naming only an ID keeps the address a pin
//     or a dial recorded. The alternative — synthesising one from the ID — works
//     for today's WSS-only relays and silently launders any future non-WSS relay
//     into the wrong transport.
//   - Unknown type: the role is the advertiser's claim about their own use of the
//     relay, and "both" degrades to RelayUnknown on the way in; our own
//     classification stands where theirs is silent.
//   - A pinned relay: the user's verdict outranks a third party's claim, always.
//
// What a claim does override: an address it carries (fresher than a stale one),
// and the role of a relay the user has not classified.
func (v *NetworkView) foldedLocked(claim Relay) Relay {
	folded := claim
	if had, known := v.registry[claim.ID]; known {
		if len(folded.Addresses) == 0 {
			folded.Addresses = had.Addresses
		}
		if folded.Type == RelayUnknown {
			folded.Type = had.Type
		}
	}
	if pin, pinned := v.pinned[claim.ID]; pinned {
		folded.Type = pin.Type
	}
	return folded
}

// relayByID returns the registered Relay for id, or a bare Relay{ID: id} if its
// addresses are unknown. Callers hold at least the read lock.
func (v *NetworkView) relayByID(id string) Relay {
	if r, ok := v.registry[id]; ok {
		return r
	}
	return Relay{ID: id}
}

// RelayByID returns the registered Relay for id and whether its addresses are
// known. Used to resolve relay IDs (e.g. from a note's SeenOn or a want-list's
// delivery hints) into dialable endpoints.
func (v *NetworkView) RelayByID(id string) (Relay, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	r, ok := v.registry[id]
	return r, ok
}

// InboxRelays returns the relays where pubkey reads mentions/DMs — the relays a
// note addressed to pubkey must be published to.
func (v *NetworkView) InboxRelays(pubkey string) []Relay {
	return v.relaysOfType(pubkey, RelayInbox)
}

// OutboxRelays returns the relays where pubkey publishes — the relays to query to
// find pubkey's own notes.
func (v *NetworkView) OutboxRelays(pubkey string) []Relay {
	return v.relaysOfType(pubkey, RelayOutbox)
}

// SetTrustedFriends installs the current followed pubkeys (ticket 18),
// replacing whatever was there before. The method keeps its historical name
// for API stability. modules/rendezvous calls this on Provision and on its
// periodic reconcile tick, so an unfollowed author ages out within one
// reconcile cadence.
func (v *NetworkView) SetTrustedFriends(pubkeys []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.trustedFriends = make(map[string]struct{}, len(pubkeys))
	for _, pk := range pubkeys {
		v.trustedFriends[pk] = struct{}{}
	}
}

// TrustedFriendRelays unions every followed author's advertised outbox
// relays — ticket 18's second bootstrap-fallback source, retaining its
// historical method name. Relay lists are already learned and stored in
// relayLists/registry for ranking purposes elsewhere; this restricts that
// existing data to follows so a total-unreachability fallback has somewhere
// plausible to try beyond the static seed list.
func (v *NetworkView) TrustedFriendRelays() []Relay {
	v.mu.RLock()
	friends := make([]string, 0, len(v.trustedFriends))
	for pk := range v.trustedFriends {
		friends = append(friends, pk)
	}
	v.mu.RUnlock()
	sort.Strings(friends) // deterministic order for callers/tests
	var out []Relay
	seen := make(map[string]struct{})
	for _, pk := range friends {
		for _, r := range v.OutboxRelays(pk) {
			if _, dup := seen[r.ID]; dup {
				continue
			}
			seen[r.ID] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

// PeerListRelays unions every peer's advertised relays — every pubkey's
// kind:10002 the view holds, self's own excluded (its routes are the pin
// set's business, not failover candidates). The failover ladder's first
// step (relays-as-trackers ticket 03): the strongest learned evidence about
// where traffic can go. Role is kept as claimed; the caller decides which
// roles it can use.
func (v *NetworkView) PeerListRelays(self string) []Relay {
	// The whole body runs under the read lock: withKnownAddresses resolves
	// addresses from the registry lock-free (its contract requires callers to
	// hold at least the read lock), and relayLists must not be read while
	// SetRelayList installs a replacement.
	v.mu.RLock()
	defer v.mu.RUnlock()
	pubkeys := make([]string, 0, len(v.relayLists))
	for pubkey := range v.relayLists {
		if pubkey != self {
			pubkeys = append(pubkeys, pubkey)
		}
	}
	sort.Strings(pubkeys) // deterministic order for tests and logs
	out := make([]Relay, 0, len(pubkeys))
	seen := make(map[string]struct{})
	for _, pk := range pubkeys {
		for _, r := range v.relayLists[pk] {
			if _, dup := seen[r.ID]; dup {
				continue
			}
			seen[r.ID] = struct{}{}
			out = append(out, v.withKnownAddresses(r))
		}
	}
	return out
}

// relaysOfType is the shared core of InboxRelays/OutboxRelays.
//
// The stored entry decides the ROLE and nothing else. A role is per (peer,
// relay) — the same relay can be one author's outbox and another's inbox — so it
// lives in this pubkey's list and nowhere else. The ADDRESS is the other way
// round: it belongs to the registry, which is where a pin or a dial leaves one,
// so each entry is resolved through it before being handed to the planner. The
// coverage selector below has done exactly this since it was written
// (selectByCoverageLocked ends in relayByID); the two role reads were the last
// callers still returning the bare claim, and a bare claim is a relay nothing
// can dial (issue 09).
//
// Resolution happens here rather than at write time because the address can
// arrive after the list did — the peer republishes, we pin the relay in between —
// and a list folded once at ingest would still name a relay we cannot reach.
func (v *NetworkView) relaysOfType(pubkey string, t RelayType) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var out []Relay
	for _, r := range v.relayLists[pubkey] {
		if r.Type == t {
			out = append(out, v.withKnownAddresses(r))
		}
	}
	return out
}

// withKnownAddresses returns claim with the addresses the registry holds for its
// ID, when the claim carries none of its own. A relay nobody has ever dialled or
// pinned comes back unchanged and address-less: unresolvable, and honest about
// being so, rather than given an invented transport. Callers hold at least the
// read lock.
func (v *NetworkView) withKnownAddresses(claim Relay) Relay {
	if len(claim.Addresses) > 0 {
		return claim
	}
	claim.Addresses = v.relayByID(claim.ID).Addresses
	return claim
}

// ─── Liveness ─────────────────────────────────────────────────────────────────

// KnownRelayIDs returns every relay this node has a liveness record for,
// plus every pinned one, sorted. The pinned half matters: a relay the user
// pinned but we have never reached has no health entry, and it is exactly the
// row a "why is my post not going anywhere" reader is looking for. The
// registry is deliberately NOT included — it also holds every relay ID we
// merely heard about in someone else's kind-10002, which is a directory, not
// a connection story.
func (v *NetworkView) KnownRelayIDs() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	ids := make([]string, 0, len(v.liveness)+len(v.pinned))
	for id := range v.liveness {
		ids = append(ids, id)
	}
	for id := range v.pinned {
		if _, ok := v.liveness[id]; !ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// RecordDial folds a dial outcome into a relay's health. Called by
// ConnectionManager after every connection attempt so Rendezvous can prefer live
// relays on the next plan.
//
// The dialWatcher (relays-as-trackers ticket 03) is notified after the lock
// is released — it decides degradation from the failure stream, and calling
// it under v.mu would let a watcher that re-enters the view deadlock. The
// watcher sees every observation the liveness record sees: dial attempts,
// publish round failures, probe results, stream deaths.
func (v *NetworkView) RecordDial(ep Endpoint, err error) {
	relayID := ep.Relay.ID
	var notify DialWatcher
	v.mu.Lock()
	h := v.liveness[relayID]
	h.Alive = err == nil
	h.LastSeen = time.Now()
	if err == nil {
		h.LastAlive = h.LastSeen
		// A working dial is the disproof of the failover trigger's verdict
		// (relays-as-trackers ticket 03): clear it here rather than making
		// the watcher round-trip back into the view to do it.
		if h.Degraded {
			h.Degraded = false
			h.DegradedAt = time.Time{}
		}
	}
	// Cleared on success rather than kept as history: the field answers "why is
	// this relay not working", and an old reason attached to a live relay is a
	// worse report than no reason. The error text is stored as the engine
	// produced it — a report a developer reads, not a string a user is shown.
	h.LastErr = ""
	if err != nil {
		h.LastErr = err.Error()
	}
	v.liveness[relayID] = h
	notify = v.dialWatcher
	v.mu.Unlock()
	if notify != nil {
		notify.NoteDial(relayID, err)
	}
}

// SetDialWatcher installs the failover service's observation seam
// (relays-as-trackers ticket 03). Pass nil to observe nothing. Composition
// time, like the other installers: the watcher is read without a lock on
// the read path, so it must be set before the first dial, not swapped while
// one is in flight.
func (v *NetworkView) SetDialWatcher(w DialWatcher) {
	v.mu.Lock()
	v.dialWatcher = w
	v.mu.Unlock()
}

// DialWatcher observes every dial result the view records. The failover
// service implements it to keep the per-relay failure window
// (relays-as-trackers ticket 03).
type DialWatcher interface {
	NoteDial(relayID string, err error)
}

// SetDegraded records or clears the failover trigger's verdict on a relay
// (relays-as-trackers ticket 03). Written by the failover service when the
// failure window fills; cleared by RecordDial on the next success, so this
// setter's false branch exists for teardown and tests.
func (v *NetworkView) SetDegraded(relayID string, degraded bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h := v.liveness[relayID]
	h.Degraded = degraded
	if degraded {
		h.DegradedAt = time.Now()
	} else {
		h.DegradedAt = time.Time{}
	}
	v.liveness[relayID] = h
}

// TemporaryRelayCap bounds the fallback set (relays-as-trackers ticket
// 03): the ladder's foreground budget is the most a whole-plan failure
// ever connects at once, so the set cannot grow past it in steady state —
// one headroom slot so a replacement candidate can be connected before
// the stalest temporary is dropped.
const TemporaryRelayCap = BudgetForegroundRelays + 1

// SetTemporary marks or clears a relay's fallback membership
// (relays-as-trackers ticket 03). Temporary is in-memory session state:
// the fallback is a crutch for this session's outage, never advertised,
// never persisted, and only the user's pin makes a relay permanent.
// At the cap the oldest entry is evicted, so a pathological run of
// whole-plan failures cannot grow the set without bound.
func (v *NetworkView) SetTemporary(relayID string, temporary bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if temporary {
		if len(v.temporary) >= TemporaryRelayCap {
			oldestID, oldestAt := "", time.Time{}
			for id, at := range v.temporary {
				if oldestID == "" || at.Before(oldestAt) {
					oldestID, oldestAt = id, at
				}
			}
			delete(v.temporary, oldestID)
		}
		v.temporary[relayID] = time.Now()
	} else {
		delete(v.temporary, relayID)
	}
}

// IsTemporary reports whether a relay is currently a failover fallback
// (relays-as-trackers ticket 03).
func (v *NetworkView) IsTemporary(relayID string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	_, ok := v.temporary[relayID]
	return ok
}

// TemporaryRelays returns the fallback set's relay IDs, oldest first, so
// diagnostics read it as the order it was earned in.
func (v *NetworkView) TemporaryRelays() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	ids := make([]string, 0, len(v.temporary))
	for id := range v.temporary {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return v.temporary[ids[i]].Before(v.temporary[ids[j]])
	})
	return ids
}

// DemotionHorizon is how long an automatically migrated-away relay stays
// deprioritized after it stopped being advertised (relays-as-trackers
// ticket 04): a day. The old relay remains pinned and dialable the whole
// time — the demotion is a ranking penalty, not an exclusion — so if it
// comes back, plans can still find it, and a failing replacement can
// roll back to it without a new discovery pass.
const DemotionHorizon = 24 * time.Hour

// SetDemoted deprioritizes a relay until until (relays-as-trackers ticket
// 04): the migration's "keep the old relay usable but deprioritized for
// 24h". A zero until clears the demotion — the rollback path and expiry
// both land here. Demotion is session state like temporary: the user's pin
// is untouched, and the next boot starts clean.
func (v *NetworkView) SetDemoted(relayID string, until time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if until.IsZero() || !until.After(v.now()) {
		delete(v.demoted, relayID)
		return
	}
	v.demoted[relayID] = until
}

// IsDemoted reports whether a relay is inside its deprioritization window
// (relays-as-trackers ticket 04).
func (v *NetworkView) IsDemoted(relayID string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	until, ok := v.demoted[relayID]
	return ok && until.After(v.now())
}

// Health returns what we know about a relay's reachability.
func (v *NetworkView) Health(relayID string) RelayHealth {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.liveness[relayID]
}

// ─── Transport availability ───────────────────────────────────────────────────

// SetTransportUsable marks a transport up or down (e.g. tor daemon started).
func (v *NetworkView) SetTransportUsable(t Transport, usable bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.transports[t] = usable
}

// TransportUsable reports whether a transport can currently be dialed. Unknown
// transports default to usable until proven otherwise.
func (v *NetworkView) TransportUsable(t Transport) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	usable, ok := v.transports[t]
	return !ok || usable
}

// RecordLatency stores the last measured round-trip to a relay, in milliseconds.
func (v *NetworkView) RecordLatency(relayID string, ms int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h := v.liveness[relayID]
	h.LatencyMS = ms
	v.liveness[relayID] = h
}

// RecordSubCount stores how many live subscriptions we currently hold on a relay.
func (v *NetworkView) RecordSubCount(relayID string, n int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h := v.liveness[relayID]
	h.SubCount = n
	v.liveness[relayID] = h
}

// SetCongested marks a relay locally congested (or clears it). Used by Healer
// when its own load measurement crosses the threshold, independently of any
// peer-reported congestion.
func (v *NetworkView) SetCongested(relayID string, congested bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h := v.liveness[relayID]
	h.Congested = congested
	v.liveness[relayID] = h
}

// MarkWiped records a wiped verdict on relayID (main-functions ticket
// 06): the canary has missed this relay N consecutive times, so the
// relay is treated as having lost this node's content. The verdict is a
// liveness-adjacent observation written by the Healer's canary — it
// coexists with, and never overwrites, the relay's other health
// fields.
func (v *NetworkView) MarkWiped(relayID string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h := v.liveness[relayID]
	h.WipedForMe = true
	h.WipedAt = time.Now()
	v.liveness[relayID] = h
}

// ClearWiped removes a wiped verdict (a canary hit resets the miss
// counter and its consequence). A no-op when the relay was never
// marked.
func (v *NetworkView) ClearWiped(relayID string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h := v.liveness[relayID]
	h.WipedForMe = false
	h.WipedAt = time.Time{}
	v.liveness[relayID] = h
}

// WipedAt reports the relay's wiped-verdict state: when wiped, the time
// the verdict was set and true; otherwise a zero time and false.
func (v *NetworkView) WipedAt(relayID string) (time.Time, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	h := v.liveness[relayID]
	return h.WipedAt, h.WipedForMe
}

// ─── Tag activity ─────────────────────────────────────────────────────────────

// relayActivity is one relay's observation tally for a tag, with the
// instant of its last observation (network-pooling ticket 07). The
// stamp is what lets reads decay without a background sweep: score is
// count × 2^(-age/RelayActivityHalfLife), computed at read time from
// the reader's clock.
type relayActivity struct {
	count int
	last  time.Time
}

// score is the decayed ranking value of the tally as of now: the count
// halved once per RelayActivityHalfLife since it was last observed. A
// future stamp (clock skew between processes) reads as fresh.
func (a relayActivity) score(now time.Time) float64 {
	age := now.Sub(a.last)
	if age <= 0 {
		return float64(a.count)
	}
	// Whole seconds only (network-pooling ticket 07): decay is a 7-day
	// half-life, so sub-second recording skew is noise — and un-quantized
	// it breaks exact ties between observations taken microseconds apart,
	// letting float dust reorder relays the integer counts called equal.
	// Bucketing the age keeps ties exact.
	secs := int64(age.Seconds())
	if secs == 0 {
		return float64(a.count)
	}
	return float64(a.count) * math.Pow(0.5, float64(secs)/RelayActivityHalfLife.Seconds())
}

// clock is the view's now: the test seam when set, wall time otherwise.
func (v *NetworkView) clock() time.Time {
	if v.now != nil {
		return v.now()
	}
	return time.Now()
}

// RecordTagActivity increments the observation counter for a tag on a relay.
// Called by Subscriber for every tag on every note it sees, building a picture of
// where each topic actually lives.
func (v *NetworkView) RecordTagActivity(tag, relayID string) {
	if tag == "" || relayID == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	byRelay := v.tagActivity[tag]
	if byRelay == nil {
		byRelay = make(map[string]relayActivity)
		v.tagActivity[tag] = byRelay
	}
	entry := byRelay[relayID]
	entry.count++
	entry.last = v.clock()
	byRelay[relayID] = entry
	// Ticket 02's write-behind: the durable atlas's delta, drained by
	// the healer's flush.
	if byDelta := v.tagActivityDeltas[tag]; byDelta != nil {
		byDelta[relayID]++
	} else {
		v.tagActivityDeltas[tag] = map[string]int{relayID: 1}
	}
}

// RecordPeerTagActivity notes that peer published content carrying the
// tag (people-discovery ticket 01): the posting half of "active in
// tag". Called by the event pump for every delivered tagged note.
func (v *NetworkView) RecordPeerTagActivity(tag, peer string) {
	v.recordPeerDelta(tag, peer, v.tagActivityPeerDeltas)
}

// RecordPeerServe notes that peer answered a tag-shaped want with
// content (people-discovery ticket 01): the serving half — the scarcer
// cooperation signal that outranks posting in the people read. Called
// by the backfill when its own want hears a Have.
func (v *NetworkView) RecordPeerServe(tag, peer string) {
	v.recordPeerDelta(tag, peer, v.tagActivityServeDeltas)
}

// recordPeerDelta is the two peer-kind recorders' shared write: an
// in-memory delta only — the people read goes to the durable atlas,
// never to a hot map, so there is no live count to maintain.
func (v *NetworkView) recordPeerDelta(tag, peer string, deltas map[string]map[string]int) {
	if tag == "" || peer == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	// Network-pooling ticket 10: activity from a capable peer feeds the
	// want planner's recency index (the relay-list composition's "who
	// was recently active" half).
	v.touchCapableActiveLocked(peer)
	if byPeer := deltas[tag]; byPeer != nil {
		byPeer[peer]++
	} else {
		deltas[tag] = map[string]int{peer: 1}
	}
}

// SeedTagActivity loads the durable atlas into the in-memory map
// (network-resilience ticket 02): the boot half of restart persistence.
// Called once by the composition root before the first plan reads.
// Existing in-memory counts win where both exist — fresh observation
// is strictly better evidence than a row.
func (v *NetworkView) SeedTagActivity(ctx context.Context, atlas TagActivityAtlas) {
	if atlas == nil {
		return
	}
	rows, err := atlas.ListTagActivity(ctx, TagActivityKindRelay)
	if err != nil {
		log.Printf("network: tag activity seed: %v\n", err)
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, row := range rows {
		byRelay := v.tagActivity[row.Tag]
		if byRelay == nil {
			byRelay = make(map[string]relayActivity)
			v.tagActivity[row.Tag] = byRelay
		}
		if byRelay[row.Subject].count == 0 {
			// Ticket 07: the row restores at its raw count with the
			// row's last_seen as the stamp — decay is applied exactly
			// once, at read time, never once here and again on the read
			// (double-decaying a row would have a three-half-life-old
			// tally halved six times). A fresh in-memory observation
			// (count > 0) still wins outright.
			last := time.Unix(row.LastSeen, 0)
			byRelay[row.Subject] = relayActivity{
				count: row.Observations,
				last:  last,
			}
		}
	}
}

// FlushTagActivity drains the accumulated deltas into the durable
// atlas and prunes rows past the retention horizon (ticket 02). The
// healer's one-minute tick calls this; a flush failure logs and keeps
// the deltas — the next tick retries them, so observation evidence is
// lossy only when the process dies inside a minute.
func (v *NetworkView) FlushTagActivity(ctx context.Context, atlas TagActivityAtlas, now time.Time) {
	if atlas == nil {
		return
	}
	v.mu.Lock()
	deltas := v.tagActivityDeltas
	peerDeltas := v.tagActivityPeerDeltas
	serveDeltas := v.tagActivityServeDeltas
	v.tagActivityDeltas = make(map[string]map[string]int)
	v.tagActivityPeerDeltas = make(map[string]map[string]int)
	v.tagActivityServeDeltas = make(map[string]map[string]int)
	v.mu.Unlock()

	nowUnix := now.Unix()
	for tag, byRelay := range deltas {
		for relayID, count := range byRelay {
			entry := TagActivityEntry{
				Tag: tag, Subject: relayID, Kind: TagActivityKindRelay,
				Observations: count, LastSeen: nowUnix,
			}
			if err := atlas.RecordTagActivity(ctx, entry); err != nil {
				log.Printf("network: tag activity flush %s/%s: %v\n", tag, relayID, err)
				// Keep the delta for the next flush rather than
				// dropping the evidence on a transient store error.
				v.mu.Lock()
				if existing := v.tagActivityDeltas[tag]; existing != nil {
					existing[relayID] += count
				} else {
					v.tagActivityDeltas[tag] = map[string]int{relayID: count}
				}
				v.mu.Unlock()
			}
		}
	}
	// The people-discovery half (ticket 01): both peer-kind deltas
	// ride the same flush, the same retry-on-failure discipline as the
	// relay loop above (a failed row goes back into its delta map).
	for tag, byPeer := range peerDeltas {
		for peer, count := range byPeer {
			entry := TagActivityEntry{Tag: tag, Subject: peer, Kind: TagActivityKindPeer,
				Observations: count, LastSeen: nowUnix}
			if err := atlas.RecordTagActivity(ctx, entry); err != nil {
				log.Printf("network: tag activity flush %s/%s: %v\n", tag, peer, err)
				v.recordPeerDelta(tag, peer, v.tagActivityPeerDeltas)
			}
		}
	}
	for tag, byPeer := range serveDeltas {
		for peer, count := range byPeer {
			entry := TagActivityEntry{Tag: tag, Subject: peer, Kind: TagActivityKindPeerServe,
				Observations: count, LastSeen: nowUnix}
			if err := atlas.RecordTagActivity(ctx, entry); err != nil {
				log.Printf("network: tag activity flush %s/%s: %v\n", tag, peer, err)
				v.recordPeerDelta(tag, peer, v.tagActivityServeDeltas)
			}
		}
	}
	if err := atlas.PruneTagActivity(ctx, nowUnix-int64(TagActivityRetention.Seconds())); err != nil {
		log.Printf("network: tag activity prune: %v\n", err)
	}
}

// RelaysByTagActivity returns up to max relays where tag is most active, most
// active first. Relays whose addresses are unknown are returned as bare IDs.
// Congested relays are omitted while the tag has a healthy source, so they
// cannot consume the selection budget and hide a less active healthy relay.
// If every source is congested, activity order is retained as a last resort.
func (v *NetworkView) RelaysByTagActivity(tag string, max int) []Relay {
	v.mu.RLock()
	counts := v.tagActivity[tag]
	if len(counts) == 0 {
		v.mu.RUnlock()
		return nil
	}
	ids := make([]string, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	// Sort by decayed score desc — count × 2^(-age/half-life), ticket
	// 07: where the tag is most active NOW, not where it was loudest
	// cumulatively — then ID for determinism.
	now := v.clock()
	scores := make(map[string]float64, len(ids))
	for _, id := range ids {
		scores[id] = counts[id].score(now)
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] != scores[ids[j]] {
			return scores[ids[i]] > scores[ids[j]]
		}
		return ids[i] < ids[j]
	})
	relays := make([]Relay, 0, len(ids))
	for _, id := range ids {
		relays = append(relays, v.relayByID(id))
	}
	v.mu.RUnlock()

	healthy := make([]Relay, 0, len(relays))
	congested := make([]Relay, 0, len(relays))
	for _, relay := range relays {
		if v.CongestionPenalty(relay.ID) > 0 {
			congested = append(congested, relay)
		} else {
			healthy = append(healthy, relay)
		}
	}
	out := healthy
	if len(out) == 0 {
		out = congested
	}
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

// ─── Follower coverage ────────────────────────────────────────────────────────

// SetRelayPreference installs the tie-break the coverage plans below use when
// two relays reach exactly the same people: higher preference wins, and a nil
// func (the default) restores the old lexicographic-relay-ID break.
//
// It lives on the view rather than on Convergence or Rendezvous because the
// measurement is one thing — "which relays have actually delivered for this
// node" (RelayRanker) — while four call sites consume it: convergence's
// connection pool and the rendezvous' read and publish targets. Two installers
// writing this field would be two opinions about the same measurement, so the
// composition root installs it once (wire_coordination.go).
//
// The preference cannot reduce coverage. It is consulted only where the gain is
// already equal, which is the whole reason a measured-usefulness signal is safe
// to put in front of a set-cover: a relay that demonstrably delivers but reaches
// nobody we follow still loses to one that reaches everybody.
//
// The func runs under the view's read lock, so it must not re-enter the view.
// RelayRanker.Score does not; a hand-written preference that queries relay
// health would deadlock.
func (v *NetworkView) SetRelayPreference(pref func(relayID string) float64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.relayPref = pref
}

// SelectByCoverage greedily picks up to max relays that together cover the most
// of audience, where a relay covers a member if that member reads from it (its
// inbox relays). weight scores each member's importance; nil weights every
// member 1. This is the "reach the most followers with the fewest relays" plan.
func (v *NetworkView) SelectByCoverage(audience []string, max int, weight func(pubkey string) float64) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.selectByCoverageLocked(audience, max, weight, RelayInbox)
}

// SelectByCoverageOutbox greedily picks up to max relays that together cover
// the most of audience, where a relay covers a member if that member
// publishes to it (its outbox relays). This is the read-side counterpart to
// SelectByCoverage: "reach the most followed authors with the fewest relays",
// used by Convergence to pick which relays to read the people we follow from.
func (v *NetworkView) SelectByCoverageOutbox(audience []string, max int, weight func(pubkey string) float64) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.selectByCoverageLocked(audience, max, weight, RelayOutbox)
}

// selectByCoverageLocked is the shared greedy set-cover core behind
// SelectByCoverage and SelectByCoverageOutbox. Callers hold at least the read
// lock.
func (v *NetworkView) selectByCoverageLocked(audience []string, max int, weight func(pubkey string) float64, relayType RelayType) []Relay {
	if len(audience) == 0 || max == 0 {
		return nil
	}

	// coverage[relayID] = set of audience members reachable through it.
	//
	// A relay the canary convicted of losing our content is not a candidate at
	// all, however much it covers (relays-as-trackers ticket 03: "a canary-wiped
	// relay is dropped from scoring regardless of coverage"). The verdict is a
	// statement that bytes we put there disappeared, so the bigger the set-cover
	// bought from it, the bigger the bet on the same failure. Two things sit
	// outside this on purpose: a pin is the user's fiat and is added before any
	// coverage plan runs (Convergence.targetRelaysFor), and the verdict is not
	// permanent — the canary clears it on its next hit, so a relay that had one
	// bad week comes back with nobody editing a setting.
	// Congested relays likewise stay out while any healthy candidate remains.
	// They are all admitted when that is the only coverage available; returning
	// no source would otherwise discard even congested-but-present delivery.
	coverage := make(map[string]map[string]struct{})
	for _, member := range audience {
		for _, r := range v.relayLists[member] {
			if r.Type != relayType {
				continue
			}
			if v.liveness[r.ID].WipedForMe {
				continue
			}
			set := coverage[r.ID]
			if set == nil {
				set = make(map[string]struct{})
				coverage[r.ID] = set
			}
			set[member] = struct{}{}
		}
	}
	if len(coverage) == 0 {
		return nil
	}
	healthy := false
	now := time.Now()
	for id := range coverage {
		if !v.congestedLocked(id, now) {
			healthy = true
			break
		}
	}
	if healthy {
		for id := range coverage {
			if v.congestedLocked(id, now) {
				delete(coverage, id)
			}
		}
	}

	weightOf := func(pubkey string) float64 {
		if weight == nil {
			return 1
		}
		return weight(pubkey)
	}

	// isBetter is the whole selection rule, in the order the project wants
	// it: reach first, then which relay has actually delivered for us
	// (RelayRanker, ticket 03), then relay ID so that a Go map iteration
	// order can never decide which relay a user connects to. The last clause
	// is the one that has always been there, and between relays covering the
	// same people it was the only one — the idle relay won if its ID sorted
	// first.
	isBetter := func(id string, gain float64, bestID string, bestGain float64) bool {
		if gain != bestGain {
			return gain > bestGain
		}
		if gain <= 0 || bestID == "" {
			return false
		}
		if v.relayPref != nil {
			if p, best := v.relayPref(id), v.relayPref(bestID); p != best {
				return p > best
			}
		}
		return id < bestID
	}

	covered := make(map[string]struct{})
	var chosen []Relay
	for len(chosen) < max || max < 0 {
		bestID := ""
		bestGain := 0.0
		for id, members := range coverage {
			gain := 0.0
			for m := range members {
				if _, done := covered[m]; done {
					continue
				}
				gain += weightOf(m)
			}
			if isBetter(id, gain, bestID, bestGain) {
				bestGain = gain
				bestID = id
			}
		}
		if bestID == "" || bestGain == 0 {
			break // nothing left to cover
		}
		for m := range coverage[bestID] {
			covered[m] = struct{}{}
		}
		chosen = append(chosen, v.relayByID(bestID))
		delete(coverage, bestID)
	}
	return chosen
}

// ─── Trust gating & congestion ────────────────────────────────────────────────

// SetTrustOracle installs the oracle and threshold that gate peer relay signals.
// A congestion notice or migration is applied only when its sender's trust is at
// least minTrust. Passing a nil oracle disables gating (all signals accepted).
func (v *NetworkView) SetTrustOracle(o TrustOracle, minTrust float64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.trust = o
	v.minTrust = minTrust
}

// trusted reports whether a sender clears the trust gate. Callers hold the lock.
func (v *NetworkView) trusted(pubkey string) bool {
	if v.trust == nil {
		return true
	}
	return v.trust.Trust(pubkey) >= v.minTrust
}

// RecordCongestion applies a peer's congestion notice: if the sender is trusted
// and the notice has not expired, the crowded relay is excluded while a healthy
// alternative exists and its suggested alternative is remembered. The report is
// kept separate from the local detector's verdict so its expiry can re-admit the
// relay. Returns false when gated or expired.
func (v *NetworkView) RecordCongestion(n CongestionNotice) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.trusted(n.From) {
		return false
	}
	if v.emission != nil && !v.emission.Allow(n.From, KindRelayCongestion, VerdictUnknown, EmissionBudgetCoordinationSignal) {
		return false
	}
	if !n.ExpiresAt.IsZero() && !n.ExpiresAt.After(time.Now()) {
		return false
	}
	v.peerCongestion[n.CrowdedRelay] = append(v.peerCongestion[n.CrowdedRelay], congestionEntry{
		suggested: n.SuggestedRelay,
		tag:       n.Tag,
		expiresAt: n.ExpiresAt,
	})
	return true
}

// RecordMigration applies a peer's outbox/inbox migration: if trusted, the old
// relay is swapped for the new one in that pubkey's relay list, so future
// delivery follows the move. Returns false when gated.
func (v *NetworkView) RecordMigration(m RelayMigration) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.trusted(m.From) {
		return false
	}
	if v.emission != nil && !v.emission.Allow(m.From, KindRelayMigration, VerdictUnknown, EmissionBudgetCoordinationSignal) {
		return false
	}
	v.applyMigrationLocked(m)
	return true
}

// ApplyMigration rewrites m.From's relay list unconditionally (no trust gate).
// Used for our own migrations, which need no gating.
func (v *NetworkView) ApplyMigration(m RelayMigration) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.applyMigrationLocked(m)
}

func (v *NetworkView) applyMigrationLocked(m RelayMigration) {
	list := v.relayLists[m.From]
	next := make([]Relay, 0, len(list)+1)
	for _, r := range list {
		if r.ID == m.OldRelay {
			continue // drop the retired relay
		}
		next = append(next, r)
	}
	newRelay := Relay{ID: m.NewRelay, Addresses: m.Addresses, Type: m.Type}
	alreadyListed := false
	for _, r := range next {
		if r.ID == m.NewRelay {
			alreadyListed = true
			break
		}
	}
	if !alreadyListed {
		next = append(next, newRelay)
	}
	v.relayLists[m.From] = next
	// Fold instead of clobber: a migration carrying no addresses must not
	// erase a dialable address the registry already learned for this relay,
	// and a pinned relay's role outranks the migrator's claim.
	v.registry[m.NewRelay] = v.foldedLocked(newRelay)
}

// congestedLocked combines local congestion with trusted peer reports that
// have not expired at now. Callers hold at least the read lock.
func (v *NetworkView) congestedLocked(relayID string, now time.Time) bool {
	if v.liveness[relayID].Congested {
		return true
	}
	for _, entry := range v.peerCongestion[relayID] {
		if entry.expiresAt.IsZero() || entry.expiresAt.After(now) {
			return true
		}
	}
	return false
}

// CongestionPenalty returns a non-negative ranking penalty for a relay, folding
// local congestion with non-expired trusted peer reports. Expired peer entries
// are pruned as a side effect.
func (v *NetworkView) CongestionPenalty(relayID string) float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	penalty := 0.0
	if v.liveness[relayID].Congested {
		penalty += localCongestionPenalty
	}
	entries := v.peerCongestion[relayID]
	if len(entries) == 0 {
		return penalty
	}
	now := time.Now()
	kept := entries[:0]
	for _, e := range entries {
		if !e.expiresAt.IsZero() && !e.expiresAt.After(now) {
			continue // expired
		}
		kept = append(kept, e)
		penalty += peerCongestionPenalty
	}
	if len(kept) == 0 {
		delete(v.peerCongestion, relayID)
	} else {
		v.peerCongestion[relayID] = kept
	}
	return penalty
}

// Congestion penalty weights, in the same arbitrary units rankEndpoints scores in.
const (
	localCongestionPenalty = 5.0 // we measured this relay overloaded ourselves
	peerCongestionPenalty  = 2.0 // per trusted peer report
)

// BestAlternative returns a registered relay to fail over to when exclude is
// congested: a known relay that is not itself congested, preferring lower
// latency. Returns false if none qualifies. Used by Healer to pick a migration
// target.
func (v *NetworkView) BestAlternative(exclude string) (Relay, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	best := Relay{}
	bestLatency := 0
	found := false
	now := time.Now()
	for id, r := range v.registry {
		if id == exclude || v.congestedLocked(id, now) {
			continue
		}
		h := v.liveness[id]
		if !found || h.LatencyMS < bestLatency {
			best = r
			bestLatency = h.LatencyMS
			found = true
		}
	}
	return best, found
}

// ─── Discovered relays (topic signals, ticket 10) ─────────────────────────────

// SetDiscoveredRelays replaces the per-tag relay set adopted from trusted
// peers' kind:30002 signals. Written by the topic module whenever a new
// signal edition lands; read by ticket 20's tag-scoped query routing (and
// by Convergence, which keeps every discovered relay connected — the
// union-with-coverage contract). An empty relays slice clears the tag,
// which is what a retraction leaves behind.
func (v *NetworkView) SetDiscoveredRelays(tag string, relays []Relay) {
	if tag == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(relays) == 0 {
		delete(v.discovered, tag)
		return
	}
	// Folded like SetRelayList, for the same reason: a kind-30002 signal names
	// relay IDs, and writing the bare claim over the registry used to forget the
	// address a pin or a dial had recorded for one. Folding here also gives the
	// adopted entry its address on the read side, which DiscoveredRelaysByTag
	// hands straight to the planner.
	out := make([]Relay, 0, len(relays))
	for _, r := range relays {
		if r.ID == "" {
			continue
		}
		folded := v.foldedLocked(r)
		out = append(out, folded)
		v.registry[r.ID] = folded
	}
	v.discovered[tag] = out
}

// DiscoveredRelaysByTag returns the relays adopted for tag from trusted
// peers' topic signals, in the order they were set (most-trusted first —
// the topic module sorts before writing). Empty when no signal for the tag
// cleared the trust gate.
func (v *NetworkView) DiscoveredRelaysByTag(tag string, max int) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	relays := v.discovered[tag]
	if max > 0 && len(relays) > max {
		relays = relays[:max]
	}
	out := make([]Relay, 0, len(relays))
	out = append(out, relays...)
	return out
}

// DiscoveredRelayTags returns every tag that currently has discovered
// relays, sorted for determinism — the enumeration Convergence unions
// into its target set.
func (v *NetworkView) DiscoveredRelayTags() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.discovered))
	for tag := range v.discovered {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// TagActivityTags lists every tag the relay-kind atlas holds observations
// for, lexicographic for determinism — the map readout's tag axis
// (network-pooling ticket 05).
func (v *NetworkView) TagActivityTags() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.tagActivity))
	for tag := range v.tagActivity {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}
