package network

import (
	"context"
	"log"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Convergence is a BackgroundService that keeps the connection pool aligned
// with the best-coverage relays for the people we follow, so networking
// improves as we learn more rather than staying fixed on whatever relays we
// started with.
//
// On every tick it computes the target relay set — every pinned relay plus
// up to MaxRelays covering the outboxes of the people we follow (reusing
// NetworkView.SelectByCoverageOutbox's greedy set-cover, not a new
// algorithm) — and reconciles live connections to match: it connects to
// anything new in the target set *before* disconnecting anything that fell
// out of it, so a relay migration never opens a connectivity gap while its
// replacement is still being dialed. A relay is never disconnected while it
// is pinned or carries a live subscription (Subscriber's standing streams
// take priority over convergence's own churn), so manual and automatic
// selection coexist.
//
// With no follows yet known (day-zero) or no coverage relays learned yet,
// the target set falls back to DefaultBootstrapRelays so a fresh install can
// still reach the network.
//
// MaxRelays must be set, if at all, before calling Start; like Healer's
// tuning fields it is not safe to mutate concurrently with a running Loop.
type Convergence struct {
	conn    *ConnectionManager
	view    *NetworkView
	follows *social.FollowGraph
	self    string

	// MaxRelays caps how many coverage relays convergence keeps connected,
	// on top of the pinned set.
	MaxRelays int

	// failover, when wired, is the ticket-03 failover service: it supplies
	// the profile's relay budget (foreground/background) and the
	// temporary-fallback ladder a pass walks when the whole target set is
	// unreachable. Nil keeps the constructor's MaxRelays and disables the
	// fallback — the pre-ticket-03 posture.
	failover *Failover

	// kick carries out-of-band convergence requests: events that should
	// not wait for the next 5-minute tick (a canary wiped-verdict, the
	// ticket-06 case) push one signal here and Loop runs an extra pass.
	// Buffered to one so a kicker never blocks on a busy Loop.
	kick chan struct{}

	// gainMu guards the OnConverged listeners (ADR 0036) and the previous
	// pass's target set, which is what "gained a relay" is measured
	// against. Listeners are fired outside the lock.
	gainMu      sync.Mutex
	listeners   map[int]func()
	listenerSeq int
	baseline    map[string]struct{}

	tick     <-chan time.Time
	ticker   *time.Ticker // the handle behind tick, so Stop can release it
	done     chan struct{}
	loopDone chan struct{} // closed by Loop on exit; Stop waits on it
}

// NewConvergence creates a Convergence that reconciles conn's connection pool
// against view/follows. self is the local user's pubkey, whose Following list
// supplies the audience coverage is computed over.
func NewConvergence(conn *ConnectionManager, view *NetworkView, self string, follows *social.FollowGraph) *Convergence {
	return &Convergence{
		conn:      conn,
		view:      view,
		follows:   follows,
		self:      self,
		MaxRelays: BudgetCoverageRelays, // the ratchet's symbol, never a constructor literal
		kick:      make(chan struct{}, 1),
		done:      make(chan struct{}),
		loopDone:  make(chan struct{}),
	}
}

// Tick runs one convergence pass synchronously. Tests call it instead of
// Start so a single tick's outcome is observable without driving the
// goroutine loop. ctx is reserved for future cancellation; convergence as a
// v3 BackgroundService gets one from the host, and Tick accepts it for
// signature symmetry even though it does not observe it today.
func (c *Convergence) Tick(_ context.Context) {
	c.converge()
}

// Kick requests one out-of-band convergence pass, coalescing with any
// kick already pending: the canary's wiped verdict (relay-robustness
// ticket 06) fires this instead of waiting for the next 5-minute tick,
// so a relay convicted of wiping content is routed around within the
// verdict's own minute rather than up to five later. Safe to call
// before Start or after Stop — the signal is simply never consumed.
func (c *Convergence) Kick() {
	select {
	case c.kick <- struct{}{}:
	default: // a kick is already pending; one pass covers both
	}
}

// OnConverged registers a listener fired when a pass finds the target relay
// set LARGER than the set the previous pass converged on — the moment the
// node gains a relay it did not have before, typically because a followed
// author's kind:10002 arrived and coverage now selects a different hub. It
// returns the listener's unregister func.
//
// The standing ingestion pump uses it (ADR 0036) to re-establish its
// graph-scoped control subscription onto relays convergence added after the
// subscription was stood. Without this trigger, outbox knowledge arriving
// after the last follow-set change fires no replan at all, and the pump keeps
// reading its original plan for the rest of the session — the limitation ADR
// 0024 records for subscriptions of its own.
//
// Two deliberate quiet cases. The first pass only records a baseline: a
// service that just started has not gained anything, and its host stands its
// subscriptions with whatever the view knows by then anyway. And a pass that
// could not connect its whole target set does not consume the growth, so the
// signal lands on the later tick where the relay is actually reachable — the
// only tick from which a replan can use it.
func (c *Convergence) OnConverged(fn func()) (unregister func()) {
	c.gainMu.Lock()
	defer c.gainMu.Unlock()
	if c.listeners == nil {
		c.listeners = make(map[int]func())
	}
	c.listenerSeq++
	id := c.listenerSeq
	c.listeners[id] = fn
	return func() {
		c.gainMu.Lock()
		defer c.gainMu.Unlock()
		delete(c.listeners, id)
	}
}

// fireGained notifies every OnConverged listener outside gainMu, so a
// listener that re-enters the view or the connection manager (the pump's
// replan does both) cannot deadlock against a concurrent pass.
func (c *Convergence) fireGained() {
	c.gainMu.Lock()
	listeners := make([]func(), 0, len(c.listeners))
	for _, fn := range c.listeners {
		listeners = append(listeners, fn)
	}
	c.gainMu.Unlock()
	for _, fn := range listeners {
		fn()
	}
}

// SetFailover wires the failover service (relays-as-trackers ticket 03):
// the profile budget source and the whole-plan-failure ladder. Composition
// time — the field is read without a lock on the pass path, so it must be
// set before Start, not swapped mid-loop. The wiring is mutual but not
// automatic: the composition root also calls failover.SetKick(c.Kick) so a
// degradation triggers an out-of-band pass.
func (c *Convergence) SetFailover(f *Failover) {
	c.failover = f
}

// relayBudget is the automatic plan size this pass rebuilds to: the
// failover service's profile budget when one is wired (foreground
// BudgetForegroundRelays, background BudgetBackgroundRelays —
// relays-as-trackers ticket 03), the constructor's MaxRelays otherwise.
func (c *Convergence) relayBudget() int {
	if c.failover != nil {
		return c.failover.RelayBudget()
	}
	return c.MaxRelays
}

// Start launches Loop in the background.
func (c *Convergence) Start() error {
	if c.tick == nil {
		c.ticker = time.NewTicker(5 * time.Minute)
		c.tick = c.ticker.C
	}
	go c.Loop()
	return nil
}

// Loop reconciles connections on every tick until Stop. It converges once
// immediately on launch so a fresh process reaches the bootstrap set without
// waiting a full tick.
func (c *Convergence) Loop() {
	defer close(c.loopDone)
	c.converge()
	for {
		select {
		case <-c.done:
			return
		case <-c.tick:
			c.converge()
		case <-c.kick:
			c.converge()
		}
	}
}

// Stop signals Loop to exit. Deliberately NOT waiting for the loop
// goroutine (unlike Healer's and DeliveryQueue's Stops): the first
// converge can block on pathological dials — the exact hazard the FFI
// root's TestInitDoesNotBlockOnPumpDials pins — and a Stop that waited
// would hang shutdown behind them, the same reason the pump's own
// hanging start self-cancels instead of being waited on. The
// done-awareness inside converge is the other half: a pass that was
// mid-run when Stop landed stops dialing at its next boundary rather
// than re-dialing relays the caller is tearing down.
func (c *Convergence) Stop() error {
	close(c.done)
	if c.ticker != nil {
		c.ticker.Stop()
	}
	return nil
}

// converge computes the target relay set and reconciles live connections to
// match it, best-effort: a failed connect or disconnect is skipped, like
// Healer's probing.
//
// Connections are made before stale ones are broken, and pruning is skipped
// entirely for the tick if any target relay fails to connect: a relay
// falling out of the target set (e.g. a followed author migrated relays)
// stays connected until every relay in the new target set is confirmed
// reachable, so a slow or unreachable replacement never opens a connectivity
// gap — the old relay simply survives until a later tick succeeds. A relay
// that is pinned, or currently carries a live subscription, is never
// disconnected here — Subscriber owns that relay's lifecycle for as long as
// it depends on it.
func (c *Convergence) converge() {
	pinned := c.view.PinnedRelays()
	target := c.targetRelaysFor(pinned)

	allConnected := true
	connectedCount := 0
	for _, r := range target {
		// Shutdown-awareness: Stop can land mid-pass (it does not wait,
		// by design — see its own doc), and dialing the rest of the
		// target set after done is closed would re-establish relays the
		// caller is concurrently tearing down (the FFI root's
		// DisconnectAll). The in-flight dial itself still completes —
		// a mid-dial shutdown is the pump's own documented window — but
		// no NEW dial starts once the cycle is over.
		select {
		case <-c.done:
			return
		default:
		}
		if err := c.conn.Connect(r); err != nil {
			allConnected = false
		} else {
			connectedCount++
		}
	}
	if !allConnected {
		// Whole-plan unreachability (relays-as-trackers ticket 03): when
		// not one target relay answered, the node has no working route at
		// all, and the fallback ladder runs now rather than waiting for a
		// relay-list refresh that also cannot get through. A PARTIAL
		// failure never reaches this branch — some target connected, the
		// healthy remainder carries the session, and the early return
		// below skips pruning exactly so the healthy plan is not
		// discarded while one member is down.
		if connectedCount == 0 && len(target) > 0 && c.failover != nil {
			c.failoverFallback(target)
		}
		return
	}
	// Only a pass that reached its whole target set may claim the node has
	// these relays: a growth swallowed by a failed dial stays pending and
	// fires on the tick that succeeds instead (see OnConverged).
	c.noteGained(target)

	targetIDs := make(map[string]struct{}, len(target))
	for _, r := range target {
		targetIDs[r.ID] = struct{}{}
	}
	pinnedIDs := make(map[string]struct{}, len(pinned))
	for _, r := range pinned {
		pinnedIDs[r.ID] = struct{}{}
	}

	for _, id := range c.conn.ConnectedRelayIDs() {
		if _, want := targetIDs[id]; want {
			continue
		}
		if _, isPinned := pinnedIDs[id]; isPinned {
			continue
		}
		if c.view.Health(id).SubCount > 0 || c.conn.leases.protected(id) {
			continue // a stable role, live subscription, or in-flight query relies on this relay
		}
		_ = c.conn.Disconnect(id)
	}
}

// failoverFallback connects the temporary fallback set (relays-as-trackers
// ticket 03): the whole plan failed, so the ladder runs — fresh peer relay
// lists, then topic signals, then bootstrap, capped at the profile's relay
// budget — and every relay that answers is marked temporary in the view and
// counted as growth, so OnConverged fires and the standing subscriptions
// re-stand on whatever the fallback reached (the composition root's pump
// replan listener, plus its backfill kick for the content missed while the
// plan was down).
//
// The real plan is not abandoned here: nothing is pruned, and the failed
// targets stay what the next pass tries first. A fallback relay is a crutch
// for this outage — never advertised, dropped from the temporary set as
// soon as it is no longer connected — and only the user's pin makes a relay
// permanent.
func (c *Convergence) failoverFallback(target []Relay) {
	exclude := make(map[string]struct{}, len(target)+4)
	for _, r := range target {
		exclude[r.ID] = struct{}{}
	}
	for _, id := range c.conn.ConnectedRelayIDs() {
		exclude[id] = struct{}{}
	}
	var connected []Relay
	for _, r := range c.failover.FallbackCandidates(exclude) {
		select {
		case <-c.done:
			return
		default:
		}
		if err := c.conn.Connect(r); err != nil {
			continue
		}
		// Temporary marks the relay's current fallback READ route, while
		// stable-automatic marks its advertised promotion. They are not
		// mutually exclusive: an already-promoted fallback still has to
		// carry subscriptions while the ordinary plan is down. Keeping the
		// temporary mark lets the read and convergence plans include it;
		// promotion alone would leave it connected but unread.
		c.view.SetTemporary(r.ID, true)
		connected = append(connected, r)
		// One working route restores reachability, and the ladder's rungs
		// are sequential by construction: the first success ends the
		// pass, so a connected peer route means the topic and bootstrap
		// entries behind it are never dialed. The probe loop, not this
		// pass, widens the set later.
		break
	}
	if len(connected) > 0 {
		c.noteGained(connected)
	}
}

// noteGained compares the target set this pass connected against the set the
// last pass connected, and fires the OnConverged listeners if it gained a
// relay. The first call establishes the baseline silently.
func (c *Convergence) noteGained(target []Relay) {
	now := make(map[string]struct{}, len(target))
	for _, r := range target {
		now[r.ID] = struct{}{}
	}

	c.gainMu.Lock()
	grew := false
	if c.baseline != nil { // the first pass has nothing to have grown from
		for id := range now {
			if _, had := c.baseline[id]; !had {
				grew = true
				break
			}
		}
	}
	c.baseline = now
	c.gainMu.Unlock()

	if grew {
		c.fireGained()
	}
}

// targetRelays is every pinned relay plus up to MaxRelays covering the
// outboxes of the people we follow, falling back to DefaultBootstrapRelays
// when coverage has nothing to offer yet.
func (c *Convergence) targetRelays() []Relay {
	return c.targetRelaysFor(c.view.PinnedRelays())
}

// targetRelaysFor is targetRelays with the pinned set supplied by the caller,
// so converge computes it once per tick instead of twice.
//
// The target set is the UNION of three inputs, and the ordering between
// them is the composition contract (ticket 10): coverage — the greedy
// set-cover over followed outboxes — is computed exactly as it would be
// with no topic discovery present, and discovered relays are then ADDED
// on top. Discovery can only grow the connected set for a tag; it never
// removes or reorders what coverage alone selected, so its presence or
// absence cannot change which relays keep the user's follows reachable.
func (c *Convergence) targetRelaysFor(pinned []Relay) []Relay {
	// An unreachable initial Home lease must retry here, not wait for a
	// later pin edit. Bare planners leave Home ownership disabled, so a
	// pure plan cannot dial bootstrap relays as a side effect.
	if c.conn.homeEnabled {
		if err := c.conn.EnsureHomeAnchors(c.self); err != nil {
			log.Printf("network: home anchor refresh failed: %v", err)
		}
	}
	var audience []string
	if c.follows != nil {
		audience = c.follows.Following(c.self)
	}
	// Post-notice forwarding: an author covered by >=2 fresh trusted
	// forwarder claims leaves the coverage competition — its new posts
	// arrive through the notice leg and content resolves on demand — so
	// the budget covers the authors nothing covers. The gate itself
	// (freshness, trust, presence cross-check) lives in NoticeCoverage;
	// convergence only consumes its verdict, and a claim going stale
	// returns the author to the competition on the next pass.
	if covered := c.view.NoticeCoveredAuthors(c.view.clock()); len(covered) > 0 {
		filtered := make([]string, 0, len(audience))
		for _, pk := range audience {
			if _, isCovered := covered[pk]; !isCovered {
				filtered = append(filtered, pk)
			}
		}
		audience = filtered
	}
	coverage := c.view.SelectByCoverageOutbox(audience, c.relayBudget(), nil)
	if len(coverage) == 0 {
		coverage = DefaultBootstrapRelays
	}
	// Post-notice forwarding: the qualifying claimants' outbox hubs join
	// the target unconditionally while the covered set holds — the
	// claims, presence and notices that keep the coverage alive arrive
	// through them (the notice plane's infrastructure; the trim drops
	// the covered AUTHORS' hubs, never the claimants').
	var claimantHubs []Relay
	for _, subjectRelays := range c.view.NoticeCoverage(c.view.clock()) {
		claimantHubs = append(claimantHubs, subjectRelays...)
	}

	// Topic-discovered relays (trusted peers' kind:30002 signals): every
	// tag's adopted set, deduplicated against what's already chosen.
	var discovered []Relay
	for _, tag := range c.view.DiscoveredRelayTags() {
		discovered = append(discovered, c.view.DiscoveredRelaysByTag(tag, 0)...)
	}

	anchors := c.conn.homeRelays()
	seen := make(map[string]struct{}, len(anchors)+len(pinned)+len(coverage)+len(discovered))
	out := make([]Relay, 0, len(anchors)+len(pinned)+len(coverage)+len(discovered))
	for _, r := range anchors {
		if c.view.IsUserDisabled(r.ID) {
			continue
		}
		if _, duplicate := seen[r.ID]; duplicate {
			continue
		}
		seen[r.ID] = struct{}{}
		out = append(out, r)
	}
	for _, r := range pinned {
		// The user's off-verdict outranks even a pin here (lvp-finishing
		// ticket 02): a disabled relay is connected by nobody.
		if c.view.IsUserDisabled(r.ID) {
			continue
		}
		seen[r.ID] = struct{}{}
		out = append(out, r)
	}
	for _, r := range coverage {
		if _, dup := seen[r.ID]; dup {
			continue
		}
		seen[r.ID] = struct{}{}
		out = append(out, r)
	}
	for _, r := range discovered {
		if _, dup := seen[r.ID]; dup {
			continue
		}
		seen[r.ID] = struct{}{}
		out = append(out, r)
	}
	for _, r := range claimantHubs {
		if _, dup := seen[r.ID]; dup {
			continue
		}
		seen[r.ID] = struct{}{}
		out = append(out, r)
	}
	// Keep the live fallback in the read target as well as the publish
	// plan. Without it the dead Home keeps every subscription while the
	// fallback sits connected-but-unused, and no growth ever tells the
	// pump to move its reads across.
	for _, id := range c.view.TemporaryRelays() {
		if _, dup := seen[id]; dup || c.view.Health(id).Degraded {
			continue
		}
		if relay, ok := c.view.RelayByID(id); ok {
			seen[id] = struct{}{}
			out = append(out, relay)
		}
	}
	return out
}
