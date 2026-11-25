package network

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── in-memory shared relay network ───────────────────────────────────────────
//
// The unit-test fakes (fakeConn, recordingDialer) are single-client: each conn is
// a private sink one node inspects. A true end-to-end test instead needs relays
// that several independent nodes publish to and subscribe from, so a note one node
// publishes is fanned out to every other node subscribed to the same relay. memNet
// is that shared hub: it owns the memRelays keyed by address, and every node's
// ConnectionManager dials into the same relays through its own memDialer.

// memRelay is one shared relay: it stores published notes and fans each new note
// out to every live subscriber, exactly like a real relay echoing EVENTs to open
// REQs. It does not filter on subscribe (the Subscriber/ingest layer dedups and
// routes), matching the existing fakeConn contract.
type memRelay struct {
	id   string
	mu   sync.Mutex
	log  []Note
	subs []*memSub
}

// memSub is one open subscription on a relay: a buffered channel notes are pushed
// onto until it is cancelled (deregistered).
type memSub struct {
	ch chan Note
}

func (r *memRelay) publish(n Note) {
	r.mu.Lock()
	r.log = append(r.log, n)
	subs := append([]*memSub(nil), r.subs...)
	r.mu.Unlock()
	for _, s := range subs {
		select {
		case s.ch <- n:
		default: // test buffers are generous; drop rather than block on a slow reader
		}
	}
}

func (r *memRelay) query(f Filter) []Note {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Note
	for _, n := range r.log {
		if matchFilter(f, n) {
			out = append(out, n)
		}
	}
	return out
}

func (r *memRelay) subscribe() (*memSub, func()) {
	s := &memSub{ch: make(chan Note, 64)}
	r.mu.Lock()
	r.subs = append(r.subs, s)
	r.mu.Unlock()
	cancel := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		for i, existing := range r.subs {
			if existing == s {
				r.subs = append(r.subs[:i], r.subs[i+1:]...)
				break
			}
		}
	}
	return s, cancel
}

// matchFilter is a minimal REQ matcher for the read path: it honours the id,
// author and kind dimensions the tests exercise; an empty dimension matches all.
func matchFilter(f Filter, n Note) bool {
	if len(f.IDs) > 0 && !containsStr(f.IDs, n.ID) {
		return false
	}
	if len(f.Authors) > 0 && !containsStr(f.Authors, n.Author.Node.Pubkey) {
		return false
	}
	if len(f.Kinds) > 0 && !slices.Contains(f.Kinds, n.Kind) {
		return false
	}
	return true
}

// memNet is the shared hub owning every relay, created on demand by address so any
// node dialing "wss://r-x" reaches the same memRelay as any other.
type memNet struct {
	mu     sync.Mutex
	relays map[string]*memRelay
}

func newMemNet() *memNet {
	return &memNet{relays: make(map[string]*memRelay)}
}

func (h *memNet) relay(addr string) *memRelay {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.relays[addr]
	if r == nil {
		r = &memRelay{id: addr}
		h.relays[addr] = r
	}
	return r
}

// dialer returns a WSS dialer that resolves addresses against this hub, so every
// node's ConnectionManager shares the same underlying relays.
func (h *memNet) dialer() *memDialer { return &memDialer{net: h} }

// memConn is a live connection to one shared relay.
type memConn struct {
	relay *memRelay
	ep    Endpoint
	// queryErr, when set, makes Query fail — the canary's
	// "indeterminate, not a miss" path's test seam.
	queryErr error
}

func (c *memConn) Endpoint() Endpoint { return c.ep }

func (c *memConn) Healthy() bool { return true }
func (c *memConn) Publish(n Note) error {
	c.relay.publish(n)
	return nil
}
func (c *memConn) Query(f Filter) ([]Note, error) {
	if c.queryErr != nil {
		return nil, c.queryErr
	}
	return c.relay.query(f), nil
}
func (c *memConn) Close() error { return nil }
func (c *memConn) Subscribe(_ Filter) (<-chan Note, func(), error) {
	s, cancel := c.relay.subscribe()
	return s.ch, cancel, nil
}

// memDialer opens memConns against the shared hub.
type memDialer struct {
	net *memNet
}

func (d *memDialer) Transport() Transport { return TransportWSS }
func (d *memDialer) Dial(addr Address) (Conn, error) {
	relay := d.net.relay(addr.Addr)
	return &memConn{relay: relay, ep: Endpoint{Address: addr}}, nil
}

// ─── nodes ────────────────────────────────────────────────────────────────────

// e2eNode is one user's full network stack over the shared hub: its own view,
// connection manager, note store, responder (Fulfiller) and requester (Backfill),
// wired through a live Subscriber exactly as the app would wire them.
type e2eNode struct {
	pubkey string
	view   *NetworkView
	conn   *ConnectionManager
	store  *NoteStore
	ful    *Fulfiller
	back   *Backfill
	sub    *Subscriber
}

// newNode builds a node for pubkey that knows every participant's outbox relay
// ("r-<pubkey>"), subscribes to all of them, and answers/asks over the shared hub.
// Every node runs the full two-phase stack, so the same code serves and requests.
func newNode(t *testing.T, hub *memNet, pubkey string, participants []string) *e2eNode {
	t.Helper()

	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// Global directory: every node knows every participant's outbox relay, so the
	// outbox model can route requests and answers between them.
	for _, p := range participants {
		id := "r-" + p
		view.SetRelayList(p, []Relay{{
			ID:        id,
			Addresses: []Address{{Transport: TransportWSS, Addr: "wss://" + id}},
			Type:      RelayOutbox,
		}})
	}

	conn := NewConnectionManager(NewRendezvous(view, pubkey, nil), view)
	conn.RegisterDialer(hub.dialer())

	store := NewNoteStore(64)

	ful := NewFulfiller(conn, store, contact(pubkey), nil, 0)
	ful.JitterMax = 0 // deterministic: no decorrelation wait in tests

	// Answers come back to where the responder saw the request (SeenOn): the
	// requester publishes to its own outbox "r-<pubkey>", peers read it there and
	// reply there, and the requester reads its own outbox — no destination hint.
	back := NewBackfill(conn, store, store, contact(pubkey), NewDeliveryQueue(conn))

	sub := NewSubscriber(conn)
	sub.SetStore(store)
	sub.SetFulfiller(ful)
	sub.SetRequester(back)
	require.NoError(t, sub.Start())

	// Subscribe to every participant's outbox: this is what connects the node to all
	// the shared relays and delivers the requests/answers/content flowing over them.
	_, err := sub.Subscribe(Filter{Authors: participants})
	require.NoError(t, err)

	return &e2eNode{pubkey: pubkey, view: view, conn: conn, store: store, ful: ful, back: back, sub: sub}
}

// reply builds a unified NIP-22 comment to parent id, held verbatim (Raw set) by a peer.
func reply(id, parentID, content string) Note {
	return Note{
		ID:        id,
		Kind:      1111,
		Author:    contact("author"),
		Content:   content,
		Raw:       []byte("signed-" + id),
		ReplyTo:   &NoteRef{ID: parentID},
		Timestamp: time.Now(),
	}
}

// ─── scenarios ────────────────────────────────────────────────────────────────

// TestE2E_TwoPhaseDiscoveryAcrossNodes spins up three relays and three users over
// a shared in-memory network and drives the whole two-phase protocol end-to-end:
// a requester asks "who has replies to E?" (discovery), two peers each announce and
// then deliver the distinct reply they hold (fetch), and both originals land in the
// requester's store verbatim — proving discovery→HAVE→fetch→delivery across nodes.
func TestE2E_TwoPhaseDiscoveryAcrossNodes(t *testing.T) {
	hub := newMemNet()
	participants := []string{"alice", "bob", "carol"}

	alice := newNode(t, hub, "alice", participants)
	bob := newNode(t, hub, "bob", participants)
	carol := newNode(t, hub, "carol", participants)
	defer alice.sub.Stop()
	defer bob.sub.Stop()
	defer carol.sub.Stop()

	// bob and carol each already fetched a distinct reply to note E; alice has neither.
	bob.store.Put(reply("n1", "E", "reply from bob's copy"))
	carol.store.Put(reply("n2", "E", "reply from carol's copy"))

	// Each node connects to all three relays (one per participant outbox).
	require.Len(t, alice.conn.pooledConns(), 3, "requester subscribes across all relays")

	// Give the subscriptions a moment to register before the request fans out.
	time.Sleep(20 * time.Millisecond)

	// Alice asks who holds replies to E, then sweeps until both originals arrive.
	// Each sweep drains the ids peers announced (via HAVE) into a fetch; repeating it
	// is robust to the async HAVE/deliver ordering across the three nodes.
	parentE := Note{ID: "E", Kind: 1, Author: contact("author"), Content: "the parent"}
	alice.store.Put(parentE)
	alice.back.RequestReplies(parentE)

	assert.Eventually(t, func() bool {
		alice.back.sweep()
		return alice.store.Has("n1") && alice.store.Has("n2")
	}, 2*time.Second, 20*time.Millisecond, "both replies discovered and fetched across nodes")

	// Delivered verbatim: the originals carry their peers' original signed bytes.
	n1, ok := alice.store.Get("n1")
	require.True(t, ok)
	assert.Equal(t, []byte("signed-n1"), n1.Raw, "bob's reply delivered verbatim")
	n2, ok := alice.store.Get("n2")
	require.True(t, ok)
	assert.Equal(t, []byte("signed-n2"), n2.Raw, "carol's reply delivered verbatim")
}

// TestE2E_KnownIDFetchAcrossNodes covers the phase-B-only path: the requester can
// already name a missing id (a dangling thread reference gap detection finds), so
// it skips discovery and fetches the id directly from the peer that holds it.
func TestE2E_KnownIDFetchAcrossNodes(t *testing.T) {
	hub := newMemNet()
	participants := []string{"alice", "bob"}

	alice := newNode(t, hub, "alice", participants)
	bob := newNode(t, hub, "bob", participants)
	defer alice.sub.Stop()
	defer bob.sub.Stop()

	// bob holds a standalone note n9; alice holds a note that dangles a reference to
	// it, so DetectGaps names n9 as missing and Backfill fetches it directly.
	bob.store.Put(Note{ID: "n9", Kind: 1, Author: contact("author"), Content: "the held note", Raw: []byte("signed-n9")})
	alice.store.Put(Note{ID: "x1", Kind: 1, Author: contact("author"), Content: "dangler", ReplyTo: &NoteRef{ID: "n9"}})

	require.Len(t, alice.conn.pooledConns(), 2, "requester subscribes across both relays")
	time.Sleep(20 * time.Millisecond)

	assert.Eventually(t, func() bool {
		alice.back.sweep() // detects the dangling n9 gap and issues a fetch request by id
		return alice.store.Has("n9")
	}, 2*time.Second, 20*time.Millisecond, "named missing id fetched directly, no discovery")

	n9, ok := alice.store.Get("n9")
	require.True(t, ok)
	assert.Equal(t, []byte("signed-n9"), n9.Raw, "fetched verbatim from the peer that held it")
}
