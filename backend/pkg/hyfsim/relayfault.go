package hyfsim

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// RelayCommand changes the simulated connectivity of one relay-fabric link.
// Hub and PeerHub are zero-based fabric indexes. PeerHub=-1 means every peer;
// YAML and JSON decoding default an omitted peerHub to -1. Direct Go callers
// should set it explicitly when constructing a command without a peer limit.
//
// The fault is applied at the real WSS dial/connection boundary. The loopback
// relay and its store stay alive, so a stopped hub retains history and a restart
// exercises reconnection and catch-up rather than creating a fresh empty relay.
type RelayCommand struct {
	Operation string        `yaml:"operation" json:"operation"`
	Hub       int           `yaml:"hub" json:"hub"`
	PeerHub   int           `yaml:"peerHub,omitempty" json:"peerHub,omitempty"`
	Delay     time.Duration `yaml:"delay,omitempty" json:"delay,omitempty"`
	DropEvery int           `yaml:"dropEvery,omitempty" json:"dropEvery,omitempty"`
}

// UnmarshalYAML supplies the wildcard peer value which an int's zero value
// cannot otherwise distinguish from a deliberate reference to hub zero.
func (c *RelayCommand) UnmarshalYAML(unmarshal func(any) error) error {
	type plain RelayCommand
	v := plain{PeerHub: -1}
	if err := unmarshal(&v); err != nil {
		return err
	}
	*c = RelayCommand(v)
	return nil
}

// UnmarshalJSON gives JSON scenarios the same omitted-peer rule as YAML.
func (c *RelayCommand) UnmarshalJSON(data []byte) error {
	type plain RelayCommand
	v := plain{PeerHub: -1}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*c = RelayCommand(v)
	return nil
}

type relayHubPair struct{ a, b int }

func makeRelayHubPair(a, b int) relayHubPair {
	if a > b {
		a, b = b, a
	}
	return relayHubPair{a: a, b: b}
}

type relayLink struct{ from, to int }

type relayDropKey struct {
	link      relayLink
	direction string
}

// relayFaults is shared by every persona's dialer. All state and every
// deterministic drop counter lives behind mu; commands may therefore arrive
// from the beat goroutine while pumps publish and receive concurrently.
type relayFaults struct {
	relays []network.Relay

	mu         sync.Mutex
	closed     bool
	down       map[int]bool
	isolated   map[int]bool
	partitions map[relayHubPair]bool
	delays     map[relayLink]time.Duration
	drops      map[relayLink]int
	dropCounts map[relayDropKey]int64

	done      chan struct{}
	closeOnce sync.Once
}

func newRelayFaults(relays []network.Relay) *relayFaults {
	f := &relayFaults{relays: relays, done: make(chan struct{})}
	f.resetLocked()
	return f
}

// resetLocked clears every fault and counter. The caller holds mu (or is the
// constructor, before publication).
func (f *relayFaults) resetLocked() {
	f.down = make(map[int]bool)
	f.isolated = make(map[int]bool)
	f.partitions = make(map[relayHubPair]bool)
	f.delays = make(map[relayLink]time.Duration)
	f.drops = make(map[relayLink]int)
	f.dropCounts = make(map[relayDropKey]int64)
}

func (f *relayFaults) close() {
	f.closeOnce.Do(func() {
		f.mu.Lock()
		f.closed = true
		f.resetLocked()
		f.mu.Unlock()
		close(f.done)
	})
}

func (f *relayFaults) hubIndex(relayID string) int {
	for i, r := range f.relays {
		if r.ID == relayID {
			return i
		}
	}
	return -1
}

func normalizeRelayOperation(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "_", "-")
}

// ApplyRelayCommand executes a scripted relay fault. Supported operations:
//
//   - stop (alias down): refuse and sever all client links to Hub;
//   - start (alias reconnect): clear stop/partition faults touching Hub and
//     kick convergence, allowing the ordinary subscription retry loop to heal;
//   - delay: delay messages to/from Hub by Delay; PeerHub optionally restricts
//     the client side of the link; Delay=0 clears that delay;
//   - drop: silently discard every DropEvery-th message in each direction on
//     the selected link (1 drops all, 0 clears);
//   - partition (alias isolate): sever Hub from PeerHub, or from every other
//     hub when PeerHub=-1;
//   - heal (alias clear): remove every delay, drop, stop and partition fault.
//
// Delay and drop rules for a directed (PeerHub -> Hub) link are independent of
// the wildcard (every peer -> Hub) rule. Clearing one leaves the other intact;
// heal clears both. Reconfiguration resets the selected link's drop counters,
// making repeated deterministic runs count from the first subsequent message.
func (w *World) ApplyRelayCommand(cmd RelayCommand) error {
	if !w.relayMode || w.fabric == nil || w.fabric.faults == nil {
		return fmt.Errorf("hyfsim: relay fault %q requires net: relay", cmd.Operation)
	}
	f := w.fabric.faults
	if cmd.Hub < 0 || cmd.Hub >= len(f.relays) {
		return fmt.Errorf("hyfsim: relay fault hub %d outside [0,%d)", cmd.Hub, len(f.relays))
	}
	if cmd.PeerHub < -1 || cmd.PeerHub >= len(f.relays) {
		return fmt.Errorf("hyfsim: relay fault peerHub %d outside [0,%d), or -1 for all", cmd.PeerHub, len(f.relays))
	}
	if cmd.Delay < 0 {
		return fmt.Errorf("hyfsim: relay fault delay must be non-negative")
	}
	if cmd.DropEvery < 0 {
		return fmt.Errorf("hyfsim: relay fault dropEvery must be non-negative")
	}

	op := normalizeRelayOperation(cmd.Operation)
	switch op {
	case "stop", "down", "start", "reconnect", "delay", "drop", "partition", "isolate", "heal", "clear":
	default:
		return fmt.Errorf("hyfsim: unknown relay fault operation %q (want stop|start|delay|drop|partition|heal)", cmd.Operation)
	}

	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return fmt.Errorf("hyfsim: relay fabric is closed")
	}
	link := relayLink{from: cmd.PeerHub, to: cmd.Hub}
	switch op {
	case "stop", "down":
		f.down[cmd.Hub] = true
	case "start", "reconnect":
		delete(f.down, cmd.Hub)
		delete(f.isolated, cmd.Hub)
		if cmd.PeerHub >= 0 {
			delete(f.partitions, makeRelayHubPair(cmd.Hub, cmd.PeerHub))
		} else {
			for pair := range f.partitions {
				if pair.a == cmd.Hub || pair.b == cmd.Hub {
					delete(f.partitions, pair)
				}
			}
		}
	case "delay":
		if cmd.Delay == 0 {
			delete(f.delays, link)
		} else {
			f.delays[link] = cmd.Delay
		}
	case "drop":
		if cmd.DropEvery == 0 {
			delete(f.drops, link)
		} else {
			f.drops[link] = cmd.DropEvery
		}
		delete(f.dropCounts, relayDropKey{link: link, direction: "publish"})
		delete(f.dropCounts, relayDropKey{link: link, direction: "receive"})
	case "partition", "isolate":
		if cmd.PeerHub < 0 {
			f.isolated[cmd.Hub] = true
		} else {
			f.partitions[makeRelayHubPair(cmd.Hub, cmd.PeerHub)] = true
		}
	case "heal", "clear":
		f.resetLocked()
	}
	f.mu.Unlock()

	personas := w.Personas()
	switch op {
	case "stop", "down", "partition", "isolate":
		// Removing the pooled Conn is essential: ConnectionManager intentionally
		// reuses pooled sockets. Closing only the wrapper would leave publishers
		// holding a dead socket and subscriptions unable to redial after healing.
		for _, p := range personas {
			if p.stack == nil {
				continue
			}
			from := f.hubIndex(p.home.ID)
			for to, relay := range f.relays {
				if f.blocked(from, to) {
					// A fault severs the socket even when a Home or query lease
					// would protect it from an ordinary topology disconnect.
					_ = p.stack.conn.DisconnectForce(relay.ID)
				}
			}
		}
	case "start", "reconnect", "heal", "clear":
		for _, p := range personas {
			if p.stack != nil {
				p.stack.convergence.Kick()
			}
		}
	}
	return nil
}

// blocked reports the current stop/partition verdict for one directed link.
func (f *relayFaults) blocked(from, to int) bool {
	if to < 0 {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.blockedLocked(from, to)
}

func (f *relayFaults) blockedLocked(from, to int) bool {
	if f.closed || f.down[to] {
		return true
	}
	if from == to {
		return false // isolation does not sever a hub's own local clients
	}
	if f.isolated[from] || f.isolated[to] {
		return true
	}
	return f.partitions[makeRelayHubPair(from, to)]
}

func (f *relayFaults) delayLocked(from, to int) time.Duration {
	if d := f.delays[relayLink{from: from, to: to}]; d != 0 {
		return d
	}
	return f.delays[relayLink{from: -1, to: to}]
}

func (f *relayFaults) dropEveryLocked(from, to int) int {
	if n := f.drops[relayLink{from: from, to: to}]; n != 0 {
		return n
	}
	return f.drops[relayLink{from: -1, to: to}]
}

// relayFaultDialer decorates the unchanged production WSS dialer. No-fault
// calls still reach the same underlying sockets and relay stores.
type relayFaultDialer struct {
	inner  network.Dialer
	faults *relayFaults
	from   int
}

func (d *relayFaultDialer) Transport() network.Transport { return d.inner.Transport() }

// Refuse reports whether the link's current fault would refuse a fresh
// dial from this persona's side to addr — the pool's reuse check asks
// before handing back a healthy connection, because a fault-refused
// relay must reach RecordDial (liveness and the failover window) even
// when the pool would have short-circuited the dial.
func (d *relayFaultDialer) Refuse(ep network.Endpoint) bool {
	to := d.faults.hubIndex(ep.Address.Addr)
	return d.faults.blocked(d.from, to)
}

func (d *relayFaultDialer) Dial(addr network.Address) (network.Conn, error) {
	to := d.faults.hubIndex(addr.Addr)
	if d.faults.blocked(d.from, to) {
		return nil, fmt.Errorf("hyfsim: relay link %d -> %d is down or partitioned", d.from, to)
	}
	conn, err := d.inner.Dial(addr)
	if err != nil {
		return nil, err
	}
	return &relayFaultConn{inner: conn, faults: d.faults, from: d.from, to: to, done: make(chan struct{})}, nil
}

type relayFaultConn struct {
	inner  network.Conn
	faults *relayFaults
	from   int
	to     int

	done      chan struct{}
	closeOnce sync.Once
}

func (c *relayFaultConn) Endpoint() network.Endpoint { return c.inner.Endpoint() }

// Healthy delegates to the wrapped conn: the fault layer simulates link
// trouble, not socket death, so the pool's reuse check sees the inner
// connection's state.
func (c *relayFaultConn) Healthy() bool { return c.inner.Healthy() }

// wait applies the link's delay and rechecks connectivity afterwards. Both the
// connection and fabric done channels interrupt a wait during teardown.
func (c *relayFaultConn) wait() error {
	c.faults.mu.Lock()
	if c.faults.blockedLocked(c.from, c.to) {
		c.faults.mu.Unlock()
		return fmt.Errorf("hyfsim: relay link %d -> %d is down or partitioned", c.from, c.to)
	}
	delay := c.faults.delayLocked(c.from, c.to)
	c.faults.mu.Unlock()
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-c.done:
			return fmt.Errorf("hyfsim: relay connection closed during delayed message")
		case <-c.faults.done:
			return fmt.Errorf("hyfsim: relay fabric closed during delayed message")
		}
	}
	if c.faults.blocked(c.from, c.to) {
		return fmt.Errorf("hyfsim: relay link %d -> %d went down during delayed message", c.from, c.to)
	}
	return nil
}

// drop consumes one deterministic message number in direction. Publish and
// receive counters are separate, so an unrelated incoming control event cannot
// change which outgoing post is dropped.
func (c *relayFaultConn) drop(direction string) bool {
	c.faults.mu.Lock()
	defer c.faults.mu.Unlock()
	if c.faults.blockedLocked(c.from, c.to) {
		return false // wait exposes the hard failure instead of pretending a drop
	}
	n := c.faults.dropEveryLocked(c.from, c.to)
	if n == 0 {
		return false
	}
	key := relayDropKey{link: relayLink{from: c.from, to: c.to}, direction: direction}
	// A wildcard rule has its own counter; an exact rule must not share it.
	if c.faults.drops[key.link] == 0 {
		key.link.from = -1
	}
	c.faults.dropCounts[key]++
	return c.faults.dropCounts[key]%int64(n) == 0
}

func (c *relayFaultConn) Publish(note network.Note) error {
	if err := c.wait(); err != nil {
		return err
	}
	if c.drop("publish") {
		return nil // a lost wire message is not a local publish error
	}
	return c.inner.Publish(note)
}

func (c *relayFaultConn) Query(filter network.Filter) ([]network.Note, error) {
	if err := c.wait(); err != nil {
		return nil, err
	}
	notes, err := c.inner.Query(filter)
	if err != nil {
		return nil, err
	}
	kept := notes[:0]
	for _, note := range notes {
		if c.drop("receive") {
			continue
		}
		kept = append(kept, note)
	}
	return kept, nil
}

func (c *relayFaultConn) Subscribe(filter network.Filter) (<-chan network.Note, func(), error) {
	if err := c.wait(); err != nil {
		return nil, nil, err
	}
	in, cancelInner, err := c.inner.Subscribe(filter)
	if err != nil {
		return nil, nil, err
	}
	out := make(chan network.Note)
	subDone := make(chan struct{})
	var cancelOnce sync.Once
	cancel := func() {
		cancelOnce.Do(func() {
			close(subDone)
			cancelInner()
		})
	}
	go func() {
		defer close(out)
		for {
			select {
			case <-subDone:
				return
			case <-c.done:
				return
			case <-c.faults.done:
				return
			case note, ok := <-in:
				if !ok {
					return
				}
				if err := c.wait(); err != nil {
					return // ConnectionManager re-stands a closed live leg
				}
				if c.drop("receive") {
					continue
				}
				select {
				case out <- note:
				case <-subDone:
					return
				case <-c.done:
					return
				case <-c.faults.done:
					return
				}
			}
		}
	}()
	return out, cancel, nil
}

func (c *relayFaultConn) Close() error {
	c.closeOnce.Do(func() { close(c.done) })
	return c.inner.Close()
}
