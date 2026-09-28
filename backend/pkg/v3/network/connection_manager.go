package network

import (
	"fmt"
	"sync"
)

// ConnectionManager is the single stateful I/O chokepoint of the network layer.
// It owns the relay connection pool and one Dialer per transport, and it asks
// Rendezvous which endpoints to use, so every read from and write to the network
// flows through here. Higher layers hold one ConnectionManager and never open
// relay connections themselves.
//
// Responsibilities split cleanly:
//   - Rendezvous decides *which* endpoints (policy);
//   - ConnectionManager decides *how* to dial and reuse them (mechanism);
//   - it reports dial outcomes into NetworkView so future plans improve.
//
// Its methods also split by lifetime: Publish and Query are one-shot
// request/response; Subscribe opens a long-lived stream that BackgroundServices
// (Subscriber, Healer, Signaler) build on to maintain state across relay churn.
type ConnectionManager struct {
	rendezvous *Rendezvous
	view       *NetworkView

	// dialers holds one transport adapter per supported transport.
	dialers map[Transport]Dialer

	mu sync.Mutex
	// conns is the live relay connection pool, keyed by relay ID. It is the only
	// place raw relay connections live.
	conns map[string]Conn
	// subCounts tracks how many live subscriptions we hold per relay ID, mirrored
	// into NetworkView so ranking can factor in how hard we lean on each relay.
	subCounts map[string]int
}

// NewConnectionManager creates a manager backed by the given planner and view.
// Register a Dialer for each supported transport before use.
func NewConnectionManager(rendezvous *Rendezvous, view *NetworkView) *ConnectionManager {
	return &ConnectionManager{
		rendezvous: rendezvous,
		view:       view,
		dialers:    make(map[Transport]Dialer),
		conns:      make(map[string]Conn),
		subCounts:  make(map[string]int),
	}
}

// RegisterDialer adds a transport adapter. Call once per supported transport at
// startup (yggdrasil, wss, p2p, i2p, tor).
func (c *ConnectionManager) RegisterDialer(d Dialer) {
	c.dialers[d.Transport()] = d
}

// Publish sends a note to every endpoint Rendezvous selects for it: the author's
// outbox for discovery plus the inbox relays of everyone the note addresses. The
// post-vs-reply distinction lives entirely in the note's recipient set, so this
// method has no special cases.
//
// Fan-out is best-effort: a failed relay is skipped and the next is tried.
// Returns an error only when every endpoint failed.
func (c *ConnectionManager) Publish(note Note) error {
	endpoints := c.rendezvous.GetPublishRelays(note)
	if len(endpoints) == 0 {
		// The same treatment Subscribe already got (ticket 35): a
		// day-zero node with no pins, no outbox, and no followers
		// would otherwise store a friend request or DM locally and
		// silently never send it -- Published: false, nothing
		// surfaced. A message that goes somewhere public is the
		// nostr model's own assumption, so the empty plan falls back
		// to the bootstrap seeds (lvp-finishing ticket 02).
		endpoints = c.rendezvous.rankEndpoints(DefaultBootstrapRelays)
	}
	return c.publishTo(note, endpoints, "publish")
}

// Mirror re-publishes note verbatim to relays that do not already have it (those
// not in note.SeenOn), spreading trusted, high-quality content so more of the
// network sees it. It is the amplification counterpart to Publish: the note is
// copied unchanged — same author, same ID — not wrapped in a repost.
//
// Like Publish it is best-effort and returns an error only when every target
// failed, so DeliveryQueue can retry.
func (c *ConnectionManager) Mirror(note Note) error {
	return c.publishTo(note, c.rendezvous.GetMirrorRelays(note), "mirror")
}

// publishTo sends note to every endpoint, best-effort: a failed relay is skipped
// and recorded unhealthy. Returns an error only when every endpoint failed.
func (c *ConnectionManager) publishTo(note Note, endpoints []Endpoint, op string) error {
	var lastErr error
	sent := 0

	for _, ep := range endpoints {
		conn, err := c.dial(ep)
		if err != nil {
			lastErr = err
			continue
		}
		if err := conn.Publish(note); err != nil {
			c.view.RecordDial(ep, err) // mark unhealthy so Rendezvous deprioritises it
			lastErr = err
			continue
		}
		sent++
	}

	if sent == 0 && lastErr != nil {
		return fmt.Errorf("%s: all %d relay(s) failed, last: %w", op, len(endpoints), lastErr)
	}
	return nil
}

// Query performs a one-shot request/response: it fetches the stored notes that
// match filter from every endpoint Rendezvous selects, stamps each note with the
// relay it came from (SeenOn), and merges duplicates so a note seen on several
// relays is returned once with all its origins recorded.
//
// Fan-in is best-effort: a failed relay is skipped. An error is returned only
// when every endpoint failed to produce results.
func (c *ConnectionManager) Query(filter Filter) ([]Note, error) {
	var endpoints []Endpoint
	if filter.Mode == QueryHistorical {
		endpoints = c.rendezvous.GetHistoricalRelays(filter)
	} else {
		endpoints = c.rendezvous.GetOptimalRelays(filter)
	}
	if len(endpoints) == 0 && filter.FallbackToBootstrap {
		// Publish's own day-zero rule (lvp-finishing ticket 02), applied
		// to reads whose caller opted in: an empty plan that queries
		// nothing silently returns an empty answer that looks identical
		// to "the network has nothing", which for a fallback-enabled
		// read is never the message.
		endpoints = c.rendezvous.rankEndpoints(DefaultBootstrapRelays)
	}
	var out []Note
	idx := make(map[string]int) // note ID -> position in out, for merging origins
	var lastErr error
	ok := false

	for _, ep := range endpoints {
		conn, err := c.dial(ep)
		if err != nil {
			lastErr = err
			continue
		}
		notes, err := conn.Query(filter)
		if err != nil {
			c.view.RecordDial(ep, err)
			lastErr = err
			continue
		}
		ok = true
		for _, n := range notes {
			if n.ID != "" {
				if i, dup := idx[n.ID]; dup {
					out[i].SeenOn = appendUnique(out[i].SeenOn, ep.Relay.ID)
					continue
				}
				idx[n.ID] = len(out)
			}
			n.SeenOn = appendUnique(n.SeenOn, ep.Relay.ID)
			out = append(out, n)
		}
	}

	if !ok && lastErr != nil {
		return nil, fmt.Errorf("query: all %d relay(s) failed, last: %w", len(endpoints), lastErr)
	}
	return out, nil
}

// Subscribe opens a long-lived subscription across the endpoints Rendezvous
// selects: matching notes from every relay are multiplexed onto one channel,
// each stamped with its origin relay (SeenOn), until the subscription is
// cancelled. Callers that want the stream kept alive across relay churn should
// use Subscriber instead of calling this raw.
//
// A plan that selects nothing falls back to DefaultBootstrapRelays (mirroring
// Convergence's own targetRelaysFor fallback): unlike a one-shot Query — where
// "no relays to ask" is an honest, observable empty result — a standing
// subscription to nothing is a stream that never delivers and never errors,
// which for ticket 32's kinds-only ingestion pump would mean silently
// receiving no events at all. The fallback only ever applies to a plan that
// would be empty, so every already-selectable filter keeps exactly its
// previous result.
func (c *ConnectionManager) Subscribe(filter Filter) (*Subscription, error) {
	endpoints := c.rendezvous.GetOptimalRelays(filter)
	if len(endpoints) == 0 {
		// A pinned relay is the user saying "I want this one in my
		// plan" — the kinds-only pump's plan is otherwise empty, and
		// without the union here a manually pinned relay would never
		// carry a standing subscription no matter how many restarts
		// (see ticket 35: a relay added by the user that the pump
		// never subscribes to).
		pinned := c.view.PinnedRelays()
		fallback := make([]Relay, 0, len(pinned)+len(DefaultBootstrapRelays))
		fallback = append(fallback, pinned...)
		fallback = append(fallback, DefaultBootstrapRelays...)
		endpoints = c.rendezvous.rankEndpoints(fallback)
	}

	out := make(chan Note)
	done := make(chan struct{})
	var wg sync.WaitGroup
	var cancels []func()
	var subbed []string
	var lastErr error

	for _, ep := range endpoints {
		conn, err := c.dial(ep)
		if err != nil {
			lastErr = err
			continue
		}
		ch, cancel, err := conn.Subscribe(filter)
		if err != nil {
			c.view.RecordDial(ep, err)
			lastErr = err
			continue
		}
		relayID := ep.Relay.ID
		c.incSub(relayID)
		cancels = append(cancels, cancel)
		subbed = append(subbed, relayID)

		wg.Add(1)
		go func(ch <-chan Note, relayID string) {
			defer wg.Done()
			for {
				select {
				case n, alive := <-ch:
					if !alive {
						return
					}
					n.SeenOn = appendUnique(n.SeenOn, relayID)
					select {
					case out <- n:
					case <-done:
						return
					}
				case <-done:
					return
				}
			}
		}(ch, relayID)
	}

	if len(subbed) == 0 {
		close(out)
		if lastErr != nil {
			return nil, fmt.Errorf("subscribe: all %d relay(s) failed, last: %w", len(endpoints), lastErr)
		}
		return &Subscription{Filter: filter, Notes: out, cancel: func() {}}, nil
	}

	var once sync.Once
	cancelAll := func() {
		once.Do(func() {
			close(done)
			for _, cn := range cancels {
				cn()
			}
			for _, id := range subbed {
				c.decSub(id)
			}
			go func() {
				wg.Wait()
				close(out)
			}()
		})
	}

	return &Subscription{Filter: filter, Notes: out, cancel: cancelAll}, nil
}

// Fulfill publishes each note verbatim to a specific set of relays (by ID),
// rather than to a Rendezvous-selected set. It is the targeted send behind
// content fulfillment: the responder delivers the requested originals — and its
// own coordination events — straight to the relays the requester or request named.
// Unknown relay IDs are dialed as bare WSS addresses. Best-effort, like Publish:
// an error is returned only when every (relay, note) send failed. Use it for
// coordination events (markers, HAVE, rejects) that carry no transport constraint.
func (c *ConnectionManager) Fulfill(notes []Note, relayIDs []string) error {
	return c.FulfillOn(notes, relayIDs, nil)
}

// FulfillOn is Fulfill restricted to endpoints reachable over one of prefer, in
// preference order. A relay with no usable address on a preferred transport is
// skipped — the signal a responder uses to reject a fetch it cannot route. An
// empty prefer means any transport (identical to Fulfill).
func (c *ConnectionManager) FulfillOn(notes []Note, relayIDs []string, prefer []Transport) error {
	endpoints := c.resolveEndpointsOn(relayIDs, prefer)
	if len(notes) == 0 || len(endpoints) == 0 {
		return nil
	}
	var lastErr error
	sent := 0
	for _, ep := range endpoints {
		conn, err := c.dial(ep)
		if err != nil {
			lastErr = err
			continue
		}
		for _, n := range notes {
			if err := conn.Publish(n); err != nil {
				c.view.RecordDial(ep, err)
				lastErr = err
				continue
			}
			sent++
		}
	}
	if sent == 0 && lastErr != nil {
		return fmt.Errorf("fulfill: all sends failed, last: %w", lastErr)
	}
	return nil
}

// resolveEndpoints turns relay IDs into dialable endpoints, resolving addresses
// from the view's registry and falling back to a bare WSS address when unknown.
// Duplicate and unaddressable IDs are dropped.
func (c *ConnectionManager) resolveEndpoints(relayIDs []string) []Endpoint {
	return c.resolveEndpointsOn(relayIDs, nil)
}

// resolveEndpointsOn is resolveEndpoints constrained to a transport preference:
// each relay's address on the most-preferred usable transport in prefer wins, and
// a relay advertising none of them (usably) is dropped. With an empty prefer it
// falls back to the relay's best usable transport (bestEndpoint), like the plain
// resolveEndpoints.
func (c *ConnectionManager) resolveEndpointsOn(relayIDs []string, prefer []Transport) []Endpoint {
	seen := make(map[string]struct{}, len(relayIDs))
	out := make([]Endpoint, 0, len(relayIDs))
	for _, id := range relayIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		relay, ok := c.view.RelayByID(id)
		if !ok {
			relay = Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: id}}}
		}
		if ep, ok := c.endpointOn(relay, prefer); ok {
			out = append(out, ep)
		}
	}
	return out
}

// endpointOn picks relay's address on the most-preferred usable transport in
// prefer. With an empty prefer it defers to bestEndpoint (relay address order). It
// reports false when the relay advertises none of the preferred usable transports.
func (c *ConnectionManager) endpointOn(relay Relay, prefer []Transport) (Endpoint, bool) {
	if len(prefer) == 0 {
		return c.rendezvous.bestEndpoint(relay)
	}
	for _, t := range prefer {
		if !c.view.TransportUsable(t) {
			continue
		}
		for _, addr := range relay.Addresses {
			if addr.Transport == t {
				return Endpoint{Relay: relay, Address: addr}, true
			}
		}
	}
	return Endpoint{}, false
}

// Connect ensures a live pooled connection to relay exists over its best
// usable transport, dialing it if needed. It is the exported counterpart to
// dial for callers that manage connection lifetime themselves, such as
// Convergence.
func (c *ConnectionManager) Connect(relay Relay) error {
	ep, ok := c.rendezvous.bestEndpoint(relay)
	if !ok {
		return fmt.Errorf("network: relay %s has no usable transport", relay.ID)
	}
	_, err := c.dial(ep)
	return err
}

// Disconnect closes and removes any pooled connection to relayID. A no-op if
// no connection is pooled.
func (c *ConnectionManager) Disconnect(relayID string) error {
	c.mu.Lock()
	conn, ok := c.conns[relayID]
	if ok {
		delete(c.conns, relayID)
	}
	c.mu.Unlock()
	if !ok {
		return nil
	}
	return conn.Close()
}

// ConnectedRelayIDs returns the relay IDs currently pooled.
func (c *ConnectionManager) ConnectedRelayIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.conns))
	for id := range c.conns {
		out = append(out, id)
	}
	return out
}

// DisconnectAll closes and removes every pooled connection — the teardown
// counterpart to whatever Connect/dial accumulated over the manager's
// lifetime (e.g. a composition root's own shutdown path). Best-effort:
// disconnects every relay ID it currently knows about regardless of any
// single one failing to close cleanly.
func (c *ConnectionManager) DisconnectAll() {
	for _, id := range c.ConnectedRelayIDs() {
		_ = c.Disconnect(id)
	}
}

// SubscribeReady reports nil once at least one relay connection is
// pooled — the observable side of "a subscription (or a publish) has
// really taken hold". Callers that just started a pump poll it briefly
// before touching the relay: a nostr relay only delivers events to
// subscriptions it has registered, and knowing the conn is pooled is
// the closest client-visible stand-in.
func (c *ConnectionManager) SubscribeReady() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.conns) == 0 {
		return fmt.Errorf("no relay connection pooled yet")
	}
	return nil
}

// incSub / decSub adjust the live subscription count for a relay and mirror it
// into NetworkView so ranking can see how heavily we depend on each relay.
func (c *ConnectionManager) incSub(relayID string) {
	c.mu.Lock()
	c.subCounts[relayID]++
	n := c.subCounts[relayID]
	c.mu.Unlock()
	c.view.RecordSubCount(relayID, n)
}

func (c *ConnectionManager) decSub(relayID string) {
	c.mu.Lock()
	if c.subCounts[relayID] > 0 {
		c.subCounts[relayID]--
	}
	n := c.subCounts[relayID]
	c.mu.Unlock()
	c.view.RecordSubCount(relayID, n)
}

// appendUnique appends s to xs only if it is not already present.
func appendUnique(xs []string, s string) []string {
	for _, x := range xs {
		if x == s {
			return xs
		}
	}
	return append(xs, s)
}

// pooledConns returns a snapshot of the live connection pool. Used by Healer to
// probe every open relay without holding the lock while it does slow I/O.
func (c *ConnectionManager) pooledConns() []Conn {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Conn, 0, len(c.conns))
	for _, conn := range c.conns {
		out = append(out, conn)
	}
	return out
}

// dial returns a pooled connection to the endpoint, opening one via the matching
// transport dialer if none exists. Every new dial attempt is recorded in
// NetworkView so Rendezvous can factor liveness into future plans.
//
// The lock is held only for the map lookup/insert, never across the actual
// I/O: a slow or hanging dial to one relay must not stall every other
// Publish/Query/Subscribe/Connect/Disconnect call in the app. Two goroutines
// racing to dial the same not-yet-pooled relay is possible as a result; the
// loser's connection is closed and discarded in favor of whichever pooled
// first.
func (c *ConnectionManager) dial(ep Endpoint) (Conn, error) {
	c.mu.Lock()
	if conn, ok := c.conns[ep.Relay.ID]; ok {
		c.mu.Unlock()
		return conn, nil
	}
	d, ok := c.dialers[ep.Address.Transport]
	c.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("network: no dialer registered for transport %s", ep.Address.Transport)
	}

	conn, err := d.Dial(ep.Address)
	c.view.RecordDial(ep, err)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.conns[ep.Relay.ID]; ok {
		conn.Close()
		return existing, nil
	}
	c.conns[ep.Relay.ID] = conn
	return conn, nil
}
