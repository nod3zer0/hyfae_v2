package network

import (
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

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
type Healer struct {
	conn  *ConnectionManager
	view  *NetworkView
	queue *DeliveryQueue // where emitted notices go; nil disables emission
	self  social.Contact // author of emitted notices; zero pubkey disables emission

	// LatencyThresholdMS and SubCountThreshold define "congested": a relay slower
	// than the latency bound, or carrying more than this many of our subscriptions,
	// is treated as overloaded.
	LatencyThresholdMS int
	SubCountThreshold  int
	// NoticeTTL is how long an emitted CongestionNotice stays valid.
	NoticeTTL time.Duration

	tick <-chan time.Time
	done chan struct{}
}

// NewHealer creates a Healer that tends conn's connection pool. self is the local
// identity used to author emitted coordination events, and queue is the outbound
// path for them; pass a zero Contact / nil queue to only observe (no emission).
func NewHealer(conn *ConnectionManager, self social.Contact, queue *DeliveryQueue) *Healer {
	return &Healer{
		conn:               conn,
		view:               conn.view,
		queue:              queue,
		self:               self,
		LatencyThresholdMS: 2000,
		SubCountThreshold:  50,
		NoticeTTL:          30 * time.Minute,
		done:               make(chan struct{}),
	}
}

// Start launches Loop in the background.
func (h *Healer) Start() error {
	if h.tick == nil {
		h.tick = time.NewTicker(time.Minute).C
	}
	go h.Loop()
	return nil
}

// Loop probes relay health on every tick until Stop.
func (h *Healer) Loop() {
	for {
		select {
		case <-h.done:
			return
		case <-h.tick:
			h.heal()
		}
	}
}

// heal probes each pooled relay, records its latency, and reacts to overload.
func (h *Healer) heal() {
	for _, conn := range h.conn.pooledConns() {
		ep := conn.Endpoint()
		relayID := ep.Relay.ID

		start := time.Now()
		if _, err := conn.Query(Filter{Limit: 1}); err != nil {
			h.view.RecordDial(ep, err)
			continue
		}
		latencyMS := int(time.Since(start).Milliseconds())
		h.view.RecordLatency(relayID, latencyMS)

		congested := latencyMS > h.LatencyThresholdMS ||
			h.view.Health(relayID).SubCount > h.SubCountThreshold
		h.view.SetCongested(relayID, congested)
		if congested {
			h.reroute(ep.Relay)
		}
	}
}

// reroute publishes a coordin-
// ation event steering traffic off a congested relay,
// and for our own outbox/inbox relays migrates our list to the alternative. A
// no-op when emission is disabled or no alternative exists.
func (h *Healer) reroute(relay Relay) {
	if h.queue == nil || h.self.Node.Pubkey == "" {
		return
	}
	alt, ok := h.view.BestAlternative(relay.ID)
	if !ok {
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
		h.queue.Enqueue(note)
	default:
		// A temp/topical relay is crowded: transient, ephemeral hint.
		n := CongestionNotice{
			CrowdedRelay:   relay.ID,
			SuggestedRelay: alt.ID,
			ExpiresAt:      time.Now().Add(h.NoticeTTL),
		}
		h.queue.Enqueue(n.ToNote(h.self))
	}
}

// Stop signals Loop to exit.
func (h *Healer) Stop() error {
	close(h.done)
	return nil
}
