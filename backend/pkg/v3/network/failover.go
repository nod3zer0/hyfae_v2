package network

import (
	"errors"
	"math"
	"sort"
	"sync"
	"time"
)

// Failover is the BackgroundService behind dead-relay failover
// (relays-as-trackers ticket 03). It watches every dial result the view
// records, marks a relay degraded after FailoverFailureThreshold failures
// inside FailoverFailureWindow, probes learned-but-unconnected candidates on
// the FailoverProbeCadence, and owns the temporary-fallback ladder a
// Convergence pass walks when its whole target set is unreachable.
//
// One concern per file: the healer stays congestion/load and the canary
// stays content loss; this file is only "this relay stopped answering, and
// where do we go instead". The view stays the single live source of truth —
// degraded and temporary are written INTO the view, and every planner that
// already reads the view sees them without a second lookup path.
type Failover struct {
	conn *ConnectionManager
	view *NetworkView
	self string

	// kick requests an out-of-band convergence pass, the way the canary's
	// wiped verdict does. Injected rather than taken as a *Convergence so a
	// host can wire any pass trigger; nil disables the kick (degradation is
	// still recorded, the next periodic pass still sees it).
	kick func()

	// onDegradedTransition runs on the negative edge into degraded, after
	// the view records the verdict. Convergence growth alone cannot refresh
	// an already-connected fallback's standing subscriptions, so the
	// composition root uses this edge to re-plan its ingestion pump.
	onDegradedTransition func()

	// onPromoted runs when the stable-automatic set changed and the
	// advertised edition should follow it (the composition root wires the
	// rendezvous module's RelayListChanged, whose debounce is the
	// "publish immediately, but only for stable changes" rule). nil skips.
	onPromoted func()

	// onMigration runs when a demoted advertised relay is replaced by a
	// stable-automatic one: the 11002 kind-relay-migration emission's
	// inputs (old relay, the replacement, the role to advertise it under).
	// The composition root signs and queues the event, the healer's
	// migration branch's shape. nil skips the wire event — the local view
	// and the edition still update.
	onMigration func(oldRelayID string, replacement Relay, role RelayType)

	// participation scores a relay's 5% route-rank term (relays-as-trackers
	// ticket 03): how much this relay has actually delivered for us,
	// normalized to [0,1] by the injector. Nil means "no evidence" — the
	// term reads as its neutral half rather than as zero, so an unrated
	// relay is not ranked below a badly-rated one on this term alone.
	participation func(relayID string) float64

	// now is replaceable for tests, the ranker's and view's convention.
	now func() time.Time

	profileMu sync.RWMutex
	profile   FailoverProfile

	// failuresMu guards the failure window. failures maps relay ID to its
	// failed-dial stamps; the ring is pruned to FailoverFailureWindow on
	// every append, and a whole entry is dropped when it empties, so the
	// map's size is the set of relays that failed inside the last window —
	// never a session-long ledger.
	failuresMu sync.Mutex
	failures   map[string][]time.Time
	// degradedNotified remembers which relays already triggered their
	// kick, so a relay stuck failing does not fire a convergence pass on
	// every dial — one kick on the transition into degraded, and the pass
	// the kick bought is what reacts.
	degradedNotified map[string]bool

	// tempSuccess is a fallback relay's successful-use window
	// (relays-as-trackers ticket 04): the stamps of the dials that worked
	// while the relay was temporary. Three inside PromotionWindow promote
	// it into the advertised edition; the window prunes on every append,
	// and promotion clears the entry, so the map holds only candidates in
	// the act of proving themselves.
	tempSuccess map[string][]time.Time
	// stable is the automatic advertisement set (relays-as-trackers
	// ticket 04): fallback relays that earned promotion, capped at
	// BudgetAutomaticAdvertisedRelays, oldest promoted evicted first. The
	// set is what the published edition merges in — session state, re-earned
	// after a restart, never written to the user's relay table.
	stable []StableRoute

	done     chan struct{}
	loopDone chan struct{}
	ticker   *time.Ticker
	tick     <-chan time.Time
}

// FailoverProfile is the session's automatic-budget posture
// (relays-as-trackers ticket 03): foreground keeps the full plan,
// background keeps the pinned home plus the background budget.
type FailoverProfile int

const (
	// ProfileForeground is the default: the full automatic budget.
	ProfileForeground FailoverProfile = iota
	// ProfileBackground is the mobile-background posture: the automatic
	// plan shrinks to BudgetBackgroundRelays.
	ProfileBackground
)

// NewFailover creates the failover service over conn's dial stream and
// view's route state. self is the local pubkey, used to keep the node's own
// list out of the candidate pool. The caller must install the service as
// the view's DialWatcher (SetDialWatcher) and pass the convergence kick via
// SetKick; both are composition-time, like the healer's seams.
func NewFailover(conn *ConnectionManager, view *NetworkView, self string) *Failover {
	return &Failover{
		conn:             conn,
		view:             view,
		self:             self,
		now:              time.Now,
		profile:          ProfileForeground,
		failures:         make(map[string][]time.Time),
		degradedNotified: make(map[string]bool),
		tempSuccess:      make(map[string][]time.Time),
		done:             make(chan struct{}),
		loopDone:         make(chan struct{}),
	}
}

// SetKick installs the convergence pass trigger. Safe before Start.
func (f *Failover) SetKick(fn func()) {
	f.failuresMu.Lock()
	f.kick = fn
	f.failuresMu.Unlock()
}

// SetOnDegraded installs the standing-read-plan refresh trigger. It fires
// once on each transition into degraded, not on every subsequent failure.
// Nil disables the refresh while preserving the convergence kick.
func (f *Failover) SetOnDegraded(fn func()) {
	f.failuresMu.Lock()
	f.onDegradedTransition = fn
	f.failuresMu.Unlock()
}

// SetOnPromoted installs the stable-set-changed trigger. The composition
// root wires the rendezvous module's RelayListChanged — the edition's own
// debounce turns the promotion into one queued publication, not one per
// success.
func (f *Failover) SetOnPromoted(fn func()) {
	f.failuresMu.Lock()
	f.onPromoted = fn
	f.failuresMu.Unlock()
}

// SetOnMigration installs the relay-migration emission hook
// (relays-as-trackers ticket 04): old relay, the stable replacement, and
// the role the replacement is actually used under.
func (f *Failover) SetOnMigration(fn func(oldRelayID string, replacement Relay, role RelayType)) {
	f.failuresMu.Lock()
	f.onMigration = fn
	f.failuresMu.Unlock()
}

// SetParticipation installs the 5% route-rank term's scorer. Nil restores
// the neutral reading.
func (f *Failover) SetParticipation(fn func(relayID string) float64) {
	f.failuresMu.Lock()
	f.participation = fn
	f.failuresMu.Unlock()
}

// SetProfile switches the automatic-budget posture (relays-as-trackers
// ticket 03). The next convergence pass reads the new budget; running
// connections are not torn down by the switch itself — the background
// posture is what the next plan is allowed to rebuild to.
func (f *Failover) SetProfile(p FailoverProfile) {
	f.profileMu.Lock()
	f.profile = p
	f.profileMu.Unlock()
}

// Profile reports the current posture.
func (f *Failover) Profile() FailoverProfile {
	f.profileMu.RLock()
	defer f.profileMu.RUnlock()
	return f.profile
}

// RelayBudget is the automatic plan size the current profile allows.
func (f *Failover) RelayBudget() int {
	if f.Profile() == ProfileBackground {
		return BudgetBackgroundRelays
	}
	return BudgetForegroundRelays
}

// NoteDial folds one dial result into the failure window. Implements
// DialWatcher; the view calls it outside its lock, so this may re-enter the
// view.
//
// A success resets the streak: the trigger is a burst of failures ("this
// relay stopped answering now"), and a dial that worked is evidence the
// relay answers — keeping stale failures across a success would degrade a
// relay that flapped once and then recovered. The view clears the degraded
// mark on the same success (RecordDial), so view state and window state
// recover together.
//
// subStreamEnd is deliberately not counted. A subscription stream closing
// is liveness's own signal with its own retry ladder, and the connection
// that carried it dialed fine — the sim's localrelay hubs close REQ
// streams routinely, and counting those ends as dial failures degraded
// perfectly healthy relays out of every plan within a minute of standing
// one. A genuinely dead relay still accumulates here the honest way: the
// re-stand's fresh dial fails, and dial failures are what the window
// counts.
func (f *Failover) NoteDial(relayID string, err error) {
	f.NoteDialTopology(relayID, err, true)
}

// NoteDialTopology clears failure history on any healthy read while allowing
// only explicit stable connects to promote or advertise a temporary relay.
func (f *Failover) NoteDialTopology(relayID string, err error, allowTopology bool) {
	f.noteDial(relayID, err, allowTopology)
}

func (f *Failover) noteDial(relayID string, err error, allowTopology bool) {
	if errors.Is(err, subStreamEnd) {
		return
	}
	now := f.now()
	if err == nil {
		// The view's degraded mark cleared under its own lock a moment
		// ago (RecordDial clears before notifying), so the transition
		// record re-arms here: a relay that degraded, recovered, and
		// then bursts again degrades again, with its own kick. Without
		// this the second burst would be silently swallowed by the
		// first one's record.
		f.failuresMu.Lock()
		delete(f.failures, relayID)
		delete(f.degradedNotified, relayID)
		promote := allowTopology && f.recordTemporarySuccessLocked(relayID, now)
		f.failuresMu.Unlock()
		if promote {
			// Promotion runs off the lock: it touches the view and fires
			// the edition hook, neither of which may hold failuresMu.
			f.promote(relayID)
		}
		return
	}
	f.failuresMu.Lock()
	ring := append(f.failures[relayID][:0:0], f.failures[relayID]...)
	ring = append(ring, now)
	// Prune to the window from the old end: the ring holds only what the
	// trigger can still count.
	cutoff := now.Add(-FailoverFailureWindow)
	start := 0
	for start < len(ring) && ring[start].Before(cutoff) {
		start++
	}
	ring = ring[start:]
	f.failures[relayID] = ring

	// The window filled and no verdict stands yet: the degraded mark is
	// the verdict, so write it (and the transition bookkeeping) BEFORE
	// the view's liveness record publishes the failure — the mark being
	// observable only from a later success is the "degraded after it
	// recovered" inversion the negative-edge rules forbid.
	degraded := len(ring) >= FailoverFailureThreshold && !f.degradedNotified[relayID]
	if degraded {
		f.degradedNotified[relayID] = true
	}
	kick := f.kick
	onDegradedTransition := f.onDegradedTransition
	f.failuresMu.Unlock()

	if degraded {
		f.view.SetDegraded(relayID, true)
		if kick != nil {
			kick()
		}
		if onDegradedTransition != nil {
			onDegradedTransition()
		}
		f.onDegraded(relayID)
	}
}

// recordTemporarySuccessLocked folds a successful dial into a temporary
// relay's promotion window and reports whether the window filled.
// Caller holds failuresMu; anything that must happen beyond the bookkeeping
// happens in the caller, after the unlock.
func (f *Failover) recordTemporarySuccessLocked(relayID string, now time.Time) bool {
	if !f.view.IsTemporary(relayID) {
		return false
	}
	ring := append(f.tempSuccess[relayID][:0:0], f.tempSuccess[relayID]...)
	ring = append(ring, now)
	cutoff := now.Add(-PromotionWindow)
	start := 0
	for start < len(ring) && ring[start].Before(cutoff) {
		start++
	}
	ring = ring[start:]
	if len(ring) < PromotionUseThreshold {
		f.tempSuccess[relayID] = ring
		return false
	}
	// The window filled: the candidate is done proving itself, and the
	// promotion (the caller, off the lock) clears the entry via promote's
	// own bookkeeping path.
	delete(f.tempSuccess, relayID)
	return true
}

// onDegraded is the migration half of the degradation transition
// (relays-as-trackers ticket 04), called after the kick: a relay this
// node's own edition advertises that just degraded, and a stable-automatic
// replacement that exists, is the spec's "repeated failure plus a stable
// replacement" — the old relay is demoted for DemotionHorizon (usable,
// dialable, ranked below the healthy), the replacement is announced, and
// the edition republished. The rollback half lives in the same transition:
// a STABLE route that degrades while a demoted advertised relay still
// answers rolls back to it, dropping the failing replacement from the
// edition and re-advertising the old relay.
func (f *Failover) onDegraded(relayID string) {
	f.failuresMu.Lock()
	stable := append([]StableRoute(nil), f.stable...)
	f.failuresMu.Unlock()

	if f.stableRouteOf(relayID, stable) {
		// The failing relay is itself a promoted replacement: roll back to
		// the demoted advertised relay that still works, if one does.
		for r := range f.advertisedRelayIDs() {
			if !f.view.IsDemoted(r) {
				continue
			}
			if !f.view.Health(r).Alive {
				continue
			}
			f.view.SetDemoted(r, time.Time{})
			f.removeStable(relayID)
			// The rolled-back candidate goes back to temporary: if it
			// proves itself again, the same promotion rule re-adopts it.
			f.view.SetTemporary(relayID, true)
			f.firePromoted()
			return
		}
		return
	}

	if !f.advertisedRelayIDs().contains(relayID) {
		return // not our news to migrate: peers' routes are their own
	}
	if len(stable) == 0 {
		return // repeated failure without a replacement: degrade only
	}
	replacement := stable[len(stable)-1] // the freshest stable route
	f.view.SetDemoted(relayID, f.now().Add(DemotionHorizon))
	f.failuresMu.Lock()
	onMigration := f.onMigration
	f.failuresMu.Unlock()
	if onMigration != nil {
		onMigration(relayID, f.relayFor(replacement.RelayID), replacement.Role)
	}
	f.firePromoted()
}

// ClearDegraded forgets a relay's degraded transition record, for teardown
// and tests. The view's mark itself is cleared by the next successful dial
// (RecordDial) or SetDegraded directly.
func (f *Failover) ClearDegraded(relayID string) {
	f.failuresMu.Lock()
	delete(f.degradedNotified, relayID)
	delete(f.failures, relayID)
	f.failuresMu.Unlock()
}

// PromotionWindow is how long a fallback's successful uses stay counted
// toward promotion (relays-as-trackers ticket 04): three successful uses
// inside ten minutes. The window is what stops a rapid candidate from
// churning the advertised edition — bursts of successes are one use
// pattern, not three, and a relay has to keep working across the window's
// length to earn a slot in the edition.
const PromotionWindow = 10 * time.Minute

// PromotionUseThreshold is the successful-use count a temporary relay needs
// inside PromotionWindow before the edition follows it
// (relays-as-trackers ticket 04): three uses over ten minutes.
const PromotionUseThreshold = 3

// promote moves a temporary relay into the stable-automatic advertisement
// set (relays-as-trackers ticket 04): it leaves the fallback set, takes the
// role the node actually uses it under — a relay we published to is an
// outbox, one carrying our subscriptions is an inbox, an unproven one is
// both — and the edition is told to follow. At the cap the OLDEST
// promotion is evicted first, so a long session's set reflects its most
// recently proven routes, not its first accidents.
func (f *Failover) promote(relayID string) {
	_, role := f.roleFor(relayID)
	f.failuresMu.Lock()
	for i := range f.stable {
		if f.stable[i].RelayID == relayID {
			f.failuresMu.Unlock()
			return
		}
	}
	for len(f.stable) >= BudgetAutomaticAdvertisedRelays {
		f.stable = f.stable[1:]
	}
	f.stable = append(f.stable, StableRoute{RelayID: relayID, Role: role})
	f.failuresMu.Unlock()
	f.view.SetTemporary(relayID, false)
	f.firePromoted()
}

// StableRoute is one automatically advertised relay: the ID and the NIP-65
// role the node actually uses it under (relays-as-trackers ticket 04).
type StableRoute struct {
	RelayID string
	Role    RelayType
}

// StableAutomatic returns the stable-automatic advertisement set, oldest
// promotion first — the rendezvous merge's input and the diagnostics read.
func (f *Failover) StableAutomatic() []StableRoute {
	f.failuresMu.Lock()
	defer f.failuresMu.Unlock()
	return append([]StableRoute(nil), f.stable...)
}

// IsStableAutomatic reports whether relayID sits in the stable-automatic
// advertisement set. The fallback pass reads it before re-marking a just-
// connected candidate temporary: the dial that connected it may be the very
// dial whose third success promoted it (NoteDial fires inside Connect, the
// caller's SetTemporary lands after), and a promoted relay is an advertised
// route — re-marking it temporary would un-promote it one line later.
func (f *Failover) IsStableAutomatic(relayID string) bool {
	f.failuresMu.Lock()
	defer f.failuresMu.Unlock()
	return f.stableRouteOf(relayID, f.stable)
}

// removeStable drops a relay from the advertisement set (the rollback
// path). No-op when absent.
func (f *Failover) removeStable(relayID string) {
	f.failuresMu.Lock()
	defer f.failuresMu.Unlock()
	for i := range f.stable {
		if f.stable[i].RelayID == relayID {
			f.stable = append(f.stable[:i], f.stable[i+1:]...)
			return
		}
	}
}

// stableRouteOf reports whether relayID is in the stable set.
func (f *Failover) stableRouteOf(relayID string, stable []StableRoute) bool {
	for i := range stable {
		if stable[i].RelayID == relayID {
			return true
		}
	}
	return false
}

// roleFor derives the NIP-65 role a relay is actually used under
// (relays-as-trackers ticket 04): our own published content on it makes it
// an outbox; subscriptions we hold on it make it an inbox; evidence of
// neither leaves it unmarked — NIP-65's both. The returned Relay carries
// the registry's address when the view knows one.
func (f *Failover) roleFor(relayID string) (Relay, RelayType) {
	relay, _ := f.view.RelayByID(relayID)
	role := RelayUnknown
	if _, published, hasTarget := f.view.PublishTarget(relayID); hasTarget && !published.IsZero() {
		role = RelayOutbox
	} else if f.view.Health(relayID).SubCount > 0 {
		role = RelayInbox
	}
	relay.Type = role
	return relay, role
}

// relayFor resolves a stable route's ID into a Relay for the migration
// event's address list.
func (f *Failover) relayFor(relayID string) Relay {
	relay, _ := f.view.RelayByID(relayID)
	return relay
}

// firePromoted notifies the edition hook outside the lock, and off the
// dial path: the composition root's hook is the rendezvous module's
// RelayListChanged, whose first act is a store read — a latency the dialer
// must not pay. The hook's own debounce makes the async call cheap to
// repeat.
func (f *Failover) firePromoted() {
	f.failuresMu.Lock()
	fn := f.onPromoted
	f.failuresMu.Unlock()
	if fn != nil {
		// Synchronous, off the lock: the hook's callers run from the
		// dial path's goroutines (RecordDialTopology's watcher callback),
		// and a spawned goroutine writes its own locals unsynchronized —
		// the race detector's finding on the promotion seam. The
		// debounce the composition root arms makes the call's cost one
		// store read of the effective set, bounded the same way the
		// async shape was.
		fn()
	}
}

// advertisedRelayIDs is this node's own advertised set, read from the
// view's self list — the local belief syncOwnRelayListView maintains from
// the healed store table. This is the set the migration and rollback rules
// govern: what we tell the world about ourselves, not what peers advertise.
func (f *Failover) advertisedRelayIDs() relayIDSet {
	ids := make(map[string]struct{})
	for _, r := range f.view.OutboxRelays(f.self) {
		ids[r.ID] = struct{}{}
	}
	for _, r := range f.view.InboxRelays(f.self) {
		ids[r.ID] = struct{}{}
	}
	return ids
}

// relayIDSet is the advertised set's membership test.
type relayIDSet map[string]struct{}

func (s relayIDSet) contains(id string) bool {
	_, ok := s[id]
	return ok
}

// Degraded reports whether the window currently holds enough failures to
// have marked the relay. Test seam; the view's RelayHealth.Degraded is the
// planner-visible state.
func (f *Failover) Degraded(relayID string) bool {
	f.failuresMu.Lock()
	defer f.failuresMu.Unlock()
	return f.degradedNotified[relayID]
}

// Start launches the probe loop.
func (f *Failover) Start() error {
	if f.tick == nil {
		f.ticker = time.NewTicker(FailoverProbeCadence)
		f.tick = f.ticker.C
	}
	go f.Loop()
	return nil
}

// Loop probes learned candidates on every tick until Stop. No converge-on-
// launch pass: probing is catch-up work, and a fresh process has learned
// nothing worth probing yet.
func (f *Failover) Loop() {
	defer close(f.loopDone)
	for {
		select {
		case <-f.done:
			return
		case <-f.tick:
			f.probe()
		}
	}
}

// Stop signals Loop to exit and waits for it, the healer's contract: a
// probe in flight when Stop lands must not dial into a pool the caller is
// tearing down.
func (f *Failover) Stop() error {
	close(f.done)
	<-f.loopDone
	if f.ticker != nil {
		f.ticker.Stop()
	}
	return nil
}

// probe dials up to BudgetFailoverProbeCandidates learned relays that are
// not currently connected, ranked by route score, so a route a peer's list
// named can prove itself without waiting for an outage to force the
// question. A successful probe lands the relay in the liveness record as
// alive; a failed one feeds the same failure window as any other dial.
//
// Candidates exclude what is already carried: connected relays, pins, the
// user's disabled set, degraded relays (a degraded relay is what we are
// failing OVER FROM, not what we probe), and relays with no resolvable
// address. rankEndpoints applies the same transport, dead-verdict and
// congestion demotion the plans get, so a probe never dials past a verdict
// the coordination plane has already recorded.
func (f *Failover) probe() {
	// Bounded failure memory: a relay that failed once and never again
	// keeps only a stale ring the window can never re-fill, so entries
	// whose newest stamp is outside the window and whose transition record
	// is idle drop out here — the map stays the size of "relays that
	// failed recently or are degraded", never a session-long ledger.
	now := f.now()
	f.failuresMu.Lock()
	for id, ring := range f.failures {
		if len(ring) == 0 || now.Sub(ring[len(ring)-1]) > FailoverFailureWindow {
			if !f.degradedNotified[id] {
				delete(f.failures, id)
			}
		}
	}
	f.failuresMu.Unlock()

	connected := make(map[string]struct{})
	for _, id := range f.conn.ConnectedRelayIDs() {
		connected[id] = struct{}{}
	}
	candidates := make([]Relay, 0, 16)
	for _, relay := range f.view.PeerListRelays(f.self) {
		if _, up := connected[relay.ID]; up {
			continue
		}
		if _, pinned := f.view.PinnedRelayIDs()[relay.ID]; pinned {
			continue
		}
		if f.view.IsUserDisabled(relay.ID) {
			continue
		}
		if f.view.Health(relay.ID).Degraded {
			continue
		}
		candidates = append(candidates, relay)
	}
	if len(candidates) == 0 {
		return
	}
	ranked := f.conn.rendezvous.rankEndpoints(candidates)
	for i, ep := range ranked {
		if i >= BudgetFailoverProbeCandidates {
			break
		}
		select {
		case <-f.done:
			return
		default:
		}
		// Connect records the dial into the view either way; a success
		// also leaves the relay pooled for convergence to keep.
		_ = f.conn.Connect(ep.Relay)
	}
}

// FallbackCandidates builds the temporary fallback set's ladder
// (relays-as-trackers ticket 03) as one ordered candidate list: fresh peer
// relay lists ranked by route score first, then topic-signal relays capped
// per profile, then bootstrap — the whole list capped at the current
// profile's relay budget. exclude carries the relay IDs the caller already
// holds or has already tried (the dead plan), so the fallback is strictly
// new reachability.
//
// The caller walks the list in order and stops at the first relay that
// answers, which is what makes the rungs sequential: a peer route that
// connects means the topic and bootstrap entries behind it are never
// dialed, and bootstrap is reached only when every learned route in front
// of it failed to connect — "used only after learned sources fail" as
// control flow, not as a comment.
func (f *Failover) FallbackCandidates(exclude map[string]struct{}) []Relay {
	budget := f.RelayBudget()
	out := make([]Relay, 0, budget)
	add := func(relays []Relay) bool {
		for _, relay := range relays {
			if len(out) >= budget {
				return true
			}
			if _, skip := exclude[relay.ID]; skip {
				continue
			}
			if _, dup := seenID(out, relay.ID); dup {
				continue
			}
			if f.view.IsUserDisabled(relay.ID) {
				continue
			}
			out = append(out, relay)
		}
		return len(out) >= budget
	}

	// Step 1: fresh peer relay lists — the union of every peer's
	// kind:10002, the strongest learned evidence, ranked by route score so
	// healthy, recently-heard-of routes lead.
	if add(f.rankLearned(f.view.PeerListRelays(f.self))) {
		return out
	}
	// Step 2: topic-signal relays, capped per profile — the tag crowd's
	// hint, weaker than a signed list but still learned.
	topicCap := BudgetTopicForegroundRelays
	if f.Profile() == ProfileBackground {
		topicCap = BudgetTopicBackgroundRelays
	}
	topic := make([]Relay, 0, topicCap)
	for _, tag := range f.view.DiscoveredRelayTags() {
		topic = append(topic, f.view.DiscoveredRelaysByTag(tag, topicCap)...)
		if len(topic) >= topicCap {
			break
		}
	}
	if add(f.rankLearned(topic)) {
		return out
	}
	// Step 3: bootstrap, only when neither learned source filled the
	// budget.
	add(DefaultBootstrapRelays)
	return out
}

// rankLearned orders learned relays by route score and drops the ones with
// no resolvable address, the planner's own rule. The route score is the
// ticket-03 blend: 80% health, 15% freshness, 5% participation — health
// dominates, participation is a tie-breaker.
func (f *Failover) rankLearned(relays []Relay) []Relay {
	usable := make([]Relay, 0, len(relays))
	for _, relay := range relays {
		if _, ok := f.view.RelayByID(relay.ID); !ok {
			continue // no address, nothing to dial
		}
		usable = append(usable, relay)
	}
	sort.SliceStable(usable, func(i, j int) bool {
		return f.routeScore(usable[i].ID) > f.routeScore(usable[j].ID)
	})
	return usable
}

// Route rank weights (relays-as-trackers ticket 03). Health dominates by
// construction — it owns 80 of the 100 points and the other two terms are
// bounded to [0,1] — so no freshness or participation combination can
// outrank a dead relay over a live one. Participation's 5% is a
// tie-breaker by the same arithmetic.
const (
	routeRankHealthWeight        = 0.80
	routeRankFreshnessWeight     = 0.15
	routeRankParticipationWeight = 0.05
)

// routeScore is the learned-route ranking blend: 80% health, 15%
// freshness, 5% participation (relays-as-trackers ticket 03).
//
//   - health: alive relays score 1 minus a latency shave (the same
//     ~1 point per 100ms shape the planner's score uses, normalized);
//     never-probed relays score 0.5 — unknown is not dead;
//     probed-and-failed relays score 0.
//   - freshness: how recently the relay last answered, decayed over the
//     same day-scale the usefulness rank uses, so "heard from this
//     morning" outranks "heard from last week" without a second clock.
//   - participation: the injected ledger term, neutral (0.5) when no
//     scorer is installed.
func (f *Failover) routeScore(relayID string) float64 {
	now := f.now()
	h := f.view.Health(relayID)
	health := 0.5
	switch {
	case h.Alive:
		health = 1.0
		// ~1 point per 100ms in the planner's units, here as a shave off
		// the top: 2s of latency costs the same share there and here.
		health -= float64(h.LatencyMS) / 2000
		if health < 0 {
			health = 0
		}
	case !h.LastSeen.IsZero():
		health = 0 // probed and found dead
	}
	freshness := 0.0
	if !h.LastAlive.IsZero() {
		age := now.Sub(h.LastAlive)
		if age < 0 {
			age = 0
		}
		// One half-life per UsefulnessHalfLife, floored at zero the same
		// way the ranker's tally is — freshness past six half-lives is
		// zero, not negative.
		halfLives := age.Hours() / UsefulnessHalfLife.Hours()
		if halfLives >= 6 {
			freshness = 0
		} else {
			freshness = math.Exp2(-halfLives)
		}
	}
	participation := 0.5
	if f.participation != nil {
		participation = f.participation(relayID)
	}
	return routeRankHealthWeight*health +
		routeRankFreshnessWeight*freshness +
		routeRankParticipationWeight*participation
}

// seenID is a linear membership test over the small budget-sized ladder.
func seenID(relays []Relay, id string) (int, bool) {
	for i := range relays {
		if relays[i].ID == id {
			return i, true
		}
	}
	return -1, false
}
