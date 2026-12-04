package network

import (
	"context"
	"log"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// ReadRebalancer reacts to a congestion decision Healer has already made —
// a relay crossed the threshold AND the view found a genuinely better
// alternative for it (view.BestAlternative) — by moving affected *read*
// subscriptions off the congested relay (relays-as-trackers ticket 20,
// fixing ticket 11: a cold-start reader's subscriptions never rebalanced
// away from a pinned hub that later got congested). It is Healer's
// parallel reaction to the same decision reroute already acts on for
// publish targets — not a second congestion judgment, and not something
// Healer owns: see the Healer doc comment's "holds no user subscriptions"
// invariant, which this interface exists to preserve rather than break.
type ReadRebalancer interface {
	RebalanceReads(congested, alternative Relay)
}

// ReadRebalancerFunc adapts a plain function to a ReadRebalancer, the
// net/http.HandlerFunc shape — the composition root wires Healer to
// whatever currently holds the live Subscriber without needing that
// reference to exist yet at Healer-construction time (see
// cmd/hyfae_ffi's use: the Subscriber is stood by a different, later-
// settling goroutine).
type ReadRebalancerFunc func(congested, alternative Relay)

// RebalanceReads calls f.
func (f ReadRebalancerFunc) RebalanceReads(congested, alternative Relay) {
	f(congested, alternative)
}

// Healer is a BackgroundService that keeps the connection pool healthy and
// unclogged. On each tick it probes every pooled relay for latency, marks
// overloaded relays congested (so Rendezvous deprioritises them), and — when one
// of our own relays is the bottleneck — publishes a coordination event so peers
// route around it too:
//
//   - a crowded temp/topical relay → an ephemeral CongestionNotice ("try X");
//   - a crowded outbox/inbox relay → a replaceable RelayMigration, and we move
//     our own relay list to the alternative.
//
// It holds no user subscriptions — its only job is connection health and load.
// Read-subscription rebalancing is a separate consumer of the same congestion
// decision (see ReadRebalancer); Healer only calls it, it owns nothing. The
// per-relay canary (main-functions ticket 06) rides the same tick: see
// canary.go.
type Healer struct {
	conn  *ConnectionManager
	view  *NetworkView
	queue *DeliveryQueue // where emitted notices go; nil disables emission
	self  social.Contact // author of emitted notices; zero pubkey disables emission

	// probeGate is the resource policy's read side for this component:
	// the tick consults it and skips the health pass when the device's
	// posture says probes are off. Nil (every pre-policy caller) keeps
	// the gate always-open — same nil-means-today's-shape rule the
	// sweep's gate follows.
	probeGate func() bool

	// readRebalancer, when set, is told every time reroute finds a
	// congested relay with a genuinely better alternative — independent
	// of whether emission is configured below, since moving a read
	// subscription needs no signed announcement. Nil is a valid,
	// rebalancing-disabled posture (tests, and any host that never wires
	// one).
	readRebalancer ReadRebalancer

	// Signer signs the coordination notes this component emits. nil
	// leaves them unsigned — a test posture: eventNote-built notes carry
	// no Raw, and wssConn.Publish refuses Raw-less notes by doctrine
	// ("carry, don't transcode", ADR 0006), so an unsigned emission dies
	// at the dialer exactly as it did before this seam existed (the
	// dead-wire bug pkg/hyfsim/signedcoord_test.go guards). The
	// production composition root sets it; see SignNote.
	Signer SignerOfEvents

	// LatencyThresholdMS and SubCountThreshold define "congested": a relay slower
	// than the latency bound, or carrying more than this many of our subscriptions,
	// is treated as overloaded.
	LatencyThresholdMS int
	SubCountThreshold  int
	// NoticeTTL is how long an emitted CongestionNotice stays valid.
	NoticeTTL time.Duration

	// canaryMu guards the canary's own counters (misses, verdict
	// memory, the verdict hook) — separate from the view's lock so a
	// canary pass never holds one while taking the other.
	canaryMu sync.Mutex
	canary   canary

	// atlas is the durable tag-activity mirror (network-resilience
	// ticket 02): nil keeps the healer off it entirely, otherwise every
	// tick drains the view's observation deltas into the store — the
	// one-minute cadence is the flush cadence, which is what bounds how
	// much evidence a crash inside the tick window can lose.
	atlas    TagActivityAtlas
	tick     <-chan time.Time
	ticker   *time.Ticker // the handle behind tick, so Stop can release it
	done     chan struct{}
	loopDone chan struct{} // closed by Loop on exit; Stop waits on it
}

// HealerTick is the healer's probe cadence: latency probes, the
// canary's re-requests, and the tick's other legs all ride it.
// Production runs the historical one minute — three CanaryMissThreshold
// misses read as ~3 minutes of a relay not carrying the probed content.
// A var (the WatermarkCadence rule) so a sim whose whole run lives
// under a minute can shrink the cadence with the rest of the family.
var HealerTick = time.Minute

// NewHealer creates a Healer that tends conn's connection pool. self is the local
// identity used to author emitted coordination events, and queue is the outbound
// path for them; pass a zero Contact / nil queue to only observe (no emission).
func NewHealer(conn *ConnectionManager, self social.Contact, queue *DeliveryQueue) *Healer {
	done := make(chan struct{})
	h := &Healer{
		conn:               conn,
		view:               conn.view,
		queue:              queue,
		self:               self,
		LatencyThresholdMS: 2000,
		SubCountThreshold:  50,
		NoticeTTL:          30 * time.Minute,
		done:               done,
		loopDone:           make(chan struct{}),
	}
	h.canary = canary{
		misses:           map[string]int{},
		identityMisses:   map[identityMissKey]int{},
		verdictPublished: map[string]time.Time{},
		abandon:          done,
	}
	return h
}

// Start launches Loop in the background.
func (h *Healer) Start() error {
	if h.tick == nil {
		h.ticker = time.NewTicker(HealerTick)
		h.tick = h.ticker.C
	}
	go h.Loop()
	return nil
}

// SetTagActivityAtlas installs the durable tag-activity mirror
// (network-resilience ticket 02). Composition-time, one author for the
// flush cadence — the same seam pattern as the healer's other setters.
func (h *Healer) SetTagActivityAtlas(atlas TagActivityAtlas) {
	h.atlas = atlas
}

// SetProbeGate wires the resource posture's read side: nil restores the
// always-open default, a non-nil gate skips the health pass per tick
// while the posture says so. The composition root stretches the tick
// interval itself (the ticker is its own field); the gate is the
// on/off half and must agree with the interval, which is why the pass
// and the atlas flush skip together under one gate.
func (h *Healer) SetProbeGate(allowed func() bool) {
	h.probeGate = allowed
}

// Loop probes relay health on every tick until Stop.
func (h *Healer) Loop() {
	defer close(h.loopDone)
	for {
		select {
		case <-h.done:
			return
		case <-h.tick:
			// The resource posture's probe gate: a closed gate skips the
			// pass and the atlas flush with it — a Quiet posture's
			// stretched probing (the composition root re-tickers) must
			// not split from the flush cadence they share. Health reads
			// degrade honestly (a relay's liveness row just stops
			// refreshing) and the dead-socket detection the pool itself
			// runs still catches a corpse without this pass. Nil gate =
			// always open.
			if h.probeGate != nil && !h.probeGate() {
				continue
			}
			h.heal()
			// Ticket 02's flush rides the same minute: the view's
			// observation deltas drain into the durable atlas here,
			// after the health pass, so a store failure inside heal
			// cannot skip it and vice versa. A flush failure logs and
			// keeps the deltas for the next tick.
			if h.atlas != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				h.view.FlushTagActivity(ctx, h.atlas, time.Now())
				cancel()
			}
		}
	}
}

// heal probes each pooled relay, records its latency, and reacts to overload.
// The probe now keys off pooledByRelay (the pool's relay-ID key) rather than
// the conn's own Endpoint: a wssConn's Endpoint carries no Relay.ID, so the
// old ep.Relay.ID was empty in production and every per-relay observation
// below landed under the "" key (a latent bug the canary's per-relay verdicts
// would have inherited — fixed here because ticket 06's detection is the
// first per-relay consumer of these writes).
//
// The pass is done-aware: it checks done before each probe (Convergence's
// converge rule) and abandons the rest on a Stop signal. Without this, Stop's
// wait on loopDone — the fix for a heal running past teardown — would let
// one shutdown stall N x 10s on a full pass of hung relays, with the FFI
// root's shutdownLocked holding its locks the whole time. Done-awareness
// bounds that to the single probe already in flight.
func (h *Healer) heal() {
	for relayID, conn := range h.conn.pooledByRelay() {
		select {
		case <-h.done:
			return
		default:
		}
		// The probe is bounded by the done signal, not by the conn's own
		// patience: a wedged relay (the wipe scenario's freshly emptied
		// hub) can hold one Query for the transport's full timeout, and
		// heal() runs serially — Stop waits for loopDone, which waits
		// for this pass. The query result after abandonment is dropped
		// (a late return records nothing; the next tick re-probes).
		start := time.Now()
		probeDone := make(chan error, 1)
		go func() { _, err := conn.Query(Filter{Limit: 1}); probeDone <- err }()
		var err error
		abandoned := false
		select {
		case err = <-probeDone:
		case <-h.done:
			abandoned = true
		}
		if abandoned {
			return
		}
		if err != nil {
			h.view.RecordDial(Endpoint{Relay: Relay{ID: relayID}}, err)
			// Network-pooling ticket 04: dead-dial accumulation — a pooled
			// relay that HAS answered before but has not answered in three
			// days is dead as far as this node can tell, and that is a
			// publishable verdict (gate-bounded to one per day by the
			// canary's record). A relay with no successful dial on record
			// stays silent: no successes is no evidence of death, only of
			// youth.
			if last := h.view.Health(relayID).LastAlive; !last.IsZero() && time.Since(last) > RelayDeadThreshold {
				h.emitRelayVerdict(relayID, VerdictDead)
			}
			continue
		}
		latencyMS := int(time.Since(start).Milliseconds())
		h.view.RecordLatency(relayID, latencyMS)

		congested := latencyMS > h.LatencyThresholdMS ||
			h.view.Health(relayID).SubCount > h.SubCountThreshold
		h.view.SetCongested(relayID, congested)
		if congested {
			// Resolve the full Relay (its Type) before rerouting: the
			// migration branch below switches on it, and a bare
			// Relay{ID: relayID} literal has zero Type — the outbox/
			// inbox migration was unreachable dead code, a congested own
			// relay only ever producing a transient notice. An id the
			// view no longer knows (concurrently dropped) keeps the
			// zero-Type fallback: a transient hint is the honest degrade.
			relay := Relay{ID: relayID}
			if r, ok := h.view.RelayByID(relayID); ok {
				relay = r
			}
			h.reroute(relay)
		}
	}
	// The canary rides the same tick (main-functions ticket 06): loss
	// detection after the liveness probe, so a wiped relay is probed
	// for latency first and content presence second.
	h.TickCanary()
}

// SetReadRebalancer attaches the consumer that moves read subscriptions off
// a relay reroute has just found a better alternative for. Pass nil (the
// zero value) to disable — rebalancing then simply never fires, the same
// degrade emission takes when queue is nil.
func (h *Healer) SetReadRebalancer(r ReadRebalancer) {
	h.readRebalancer = r
}

// reroute reacts to one congested relay: tells the read-rebalancer (if any)
// about the alternative regardless of emission config, since redirecting a
// read subscription needs no signed announcement, then — unless emission is
// disabled — publishes a coordination event steering traffic off it, and for
// our own outbox/inbox relays migrates our list to the alternative. A no-op
// throughout when no alternative exists.
func (h *Healer) reroute(relay Relay) {
	alt, ok := h.view.BestAlternative(relay.ID)
	if !ok {
		return
	}
	if h.readRebalancer != nil {
		h.readRebalancer.RebalanceReads(relay, alt)
	}
	if h.queue == nil || h.self.Node.Pubkey == "" {
		return
	}

	switch relay.Type {
	case RelayOutbox, RelayInbox:
		// A stable relay of ours moved: durable, replaceable news, and we follow
		// our own move so subsequent plans use the new relay.
		m := RelayMigration{
			OldRelay:  relay.ID,
			NewRelay:  alt.ID,
			Type:      relay.Type,
			Addresses: alt.Addresses,
		}
		note := m.ToNote(h.self)
		h.view.ApplyMigration(RelayMigration{
			From: h.self.Node.Pubkey, OldRelay: relay.ID, NewRelay: alt.ID,
			Type: relay.Type, Addresses: alt.Addresses,
		})
		if signed, ok := h.signEmit(note); ok {
			// Async: the tick goroutine must not wait on a publish
			// against a wedged relay (the queue's own caller-latency
			// rule); Stop waits for this loop.
			go h.queue.Enqueue(signed)
		}
	default:
		// A temp/topical relay is crowded: transient, ephemeral hint.
		n := CongestionNotice{
			CrowdedRelay:   relay.ID,
			SuggestedRelay: alt.ID,
			ExpiresAt:      time.Now().Add(h.NoticeTTL),
		}
		if signed, ok := h.signEmit(n.ToNote(h.self)); ok {
			// Async: the tick goroutine must not wait on a publish
			// against a wedged relay; Stop waits for this loop.
			go h.queue.Enqueue(signed)
		}
	}
}

// signEmit routes one outgoing notice through SignNote; see
// Fulfiller.signEmit for the ok semantics (nil Signer = unsigned pass-
// through, failed signature = drop with a log). Our own view-side
// bookkeeping (ApplyMigration above) never depends on it — the
// signature gates the wire, not the local verdict.
func (h *Healer) signEmit(note Note) (Note, bool) {
	if h.Signer == nil {
		return note, true
	}
	signed, err := SignNote(h.Signer, note)
	if err != nil {
		log.Printf("network: healer: %v", err)
		return Note{}, false
	}
	return signed, true
}

// Stop signals Loop to exit and waits for it to actually return: a heal
// already in flight when close(done) lands would otherwise keep running
// past this Stop — probing and enqueueing onto a pool the caller is
// tearing down (the FFI root tears connections down right after).
func (h *Healer) Stop() error {
	close(h.done)
	<-h.loopDone
	if h.ticker != nil {
		h.ticker.Stop()
	}
	return nil
}
