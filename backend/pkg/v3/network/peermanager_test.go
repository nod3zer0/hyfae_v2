package network_test

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type fakePeerDialer struct {
	transport network.Transport
	conn      *scriptedPeerConn
	dialErr   error
	dialCount int
}

func (d *fakePeerDialer) Transport() network.Transport { return d.transport }
func (d *fakePeerDialer) Dial(network.PeerAddr) (network.PeerConn, error) {
	d.dialCount++
	if d.dialErr != nil {
		return nil, d.dialErr
	}
	return d.conn, nil
}

func TestPeerManager_ConnectDialsThenReusesThePooledSession(t *testing.T) {
	dialer := &fakePeerDialer{transport: network.TransportYggdrasil, conn: &scriptedPeerConn{peer: "bob"}}
	m := network.NewPeerManager()
	m.RegisterDialer(dialer)

	addr := network.PeerAddr{Peer: "bob", Transport: network.TransportYggdrasil, Addr: "ygg-addr"}
	conn1, err := m.Connect(addr)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	conn2, err := m.Connect(addr)
	if err != nil {
		t.Fatalf("Connect (second): %v", err)
	}
	if conn1 != conn2 {
		t.Fatal("Connect dialed twice instead of reusing the pooled session")
	}
	if dialer.dialCount != 1 {
		t.Fatalf("dialCount = %d, want 1", dialer.dialCount)
	}
}

// raceDialer holds every Dial call until exactly want callers have
// entered, then releases them all at once — forcing a genuine concurrent
// dial race rather than relying on scheduler luck.
type raceDialer struct {
	transport network.Transport
	want      int32
	entered   int32
	ready     chan struct{}

	mu    sync.Mutex
	conns []*closeTrackingPeerConn
}

func (d *raceDialer) Transport() network.Transport { return d.transport }
func (d *raceDialer) Dial(addr network.PeerAddr) (network.PeerConn, error) {
	if atomic.AddInt32(&d.entered, 1) == d.want {
		close(d.ready)
	}
	<-d.ready
	conn := &closeTrackingPeerConn{scriptedPeerConn: scriptedPeerConn{peer: addr.Peer}}
	d.mu.Lock()
	d.conns = append(d.conns, conn)
	d.mu.Unlock()
	return conn, nil
}

func TestPeerManager_ConcurrentConnectForTheSamePeerConvergesToOneSessionAndClosesTheLosers(t *testing.T) {
	const n = 5
	dialer := &raceDialer{transport: network.TransportYggdrasil, want: n, ready: make(chan struct{})}
	m := network.NewPeerManager()
	m.RegisterDialer(dialer)

	addr := network.PeerAddr{Peer: "bob", Transport: network.TransportYggdrasil}
	results := make([]network.PeerConn, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			conn, err := m.Connect(addr)
			if err != nil {
				t.Errorf("Connect: %v", err)
				return
			}
			results[i] = conn
		}(i)
	}
	wg.Wait()

	pooled, ok := m.Connected("bob")
	if !ok {
		t.Fatal("expected bob to be pooled after concurrent Connect calls")
	}
	for i, r := range results {
		if r != pooled {
			t.Fatalf("results[%d] = %v, want every caller to converge on the same pooled session %v", i, r, pooled)
		}
	}

	dialer.mu.Lock()
	defer dialer.mu.Unlock()
	if len(dialer.conns) != n {
		t.Fatalf("expected all %d concurrent dials to complete, got %d", n, len(dialer.conns))
	}
	closedCount := 0
	for _, c := range dialer.conns {
		if c.closed {
			closedCount++
		}
	}
	if closedCount != n-1 {
		t.Fatalf("closed %d of %d dialed connections, want exactly %d (every loser, none of them silently leaked)", closedCount, n, n-1)
	}
}

func TestPeerManager_ConnectFailsWithNoDialerForTheTransport(t *testing.T) {
	m := network.NewPeerManager()
	_, err := m.Connect(network.PeerAddr{Peer: "bob", Transport: network.TransportYggdrasil})
	if err == nil {
		t.Fatal("expected Connect to fail with no dialer registered for the transport")
	}
}

func TestPeerManager_RegisterPoolsAnAlreadyEstablishedConn(t *testing.T) {
	m := network.NewPeerManager()
	conn := &scriptedPeerConn{peer: "bob"}
	m.Register(conn)

	got, ok := m.Connected("bob")
	if !ok || got != conn {
		t.Fatalf("Connected(bob) = %v, %v, want the registered conn", got, ok)
	}
}

func TestPeerManager_DisconnectClosesAndForgetsTheSession(t *testing.T) {
	m := network.NewPeerManager()
	conn := &closeTrackingPeerConn{scriptedPeerConn: scriptedPeerConn{peer: "bob"}}
	m.Register(conn)

	if err := m.Disconnect("bob"); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if !conn.closed {
		t.Fatal("Disconnect did not close the session")
	}
	if _, ok := m.Connected("bob"); ok {
		t.Fatal("Connected(bob) = true after Disconnect")
	}
}

func TestPeerManager_DisconnectOnAnUnknownPeerIsANoOp(t *testing.T) {
	m := network.NewPeerManager()
	if err := m.Disconnect("nobody"); err != nil {
		t.Fatalf("Disconnect(nobody): %v, want nil", err)
	}
}

func TestPeerManager_ConnectedPeersListsEveryLiveSession(t *testing.T) {
	m := network.NewPeerManager()
	m.Register(&scriptedPeerConn{peer: "bob"})
	m.Register(&scriptedPeerConn{peer: "carol"})

	peers := m.ConnectedPeers()
	if len(peers) != 2 {
		t.Fatalf("ConnectedPeers = %v, want 2 entries", peers)
	}
}

type closeTrackingPeerConn struct {
	scriptedPeerConn
	closed bool
}

func (c *closeTrackingPeerConn) Close() error {
	c.closed = true
	return nil
}

func TestAnswerFetch_ReturnsHeldContentVerbatim(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	src := fakeContentSource{notes: map[string]network.Note{evt.ID: {ID: evt.ID, Raw: raw}}}
	peers := network.NewPeerManager()

	body, err := network.AnswerFetch(src, peers, "requester", evt.ID)
	if err != nil {
		t.Fatalf("AnswerFetch: %v", err)
	}
	data, _ := io.ReadAll(body)
	if string(data) != string(raw) {
		t.Fatalf("AnswerFetch body = %q, want the note's Raw bytes verbatim", data)
	}
}

func TestAnswerFetch_SuggestsAConnectedPeerOtherThanTheRequesterWhenNotHeld(t *testing.T) {
	src := fakeContentSource{notes: map[string]network.Note{}}
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "requester"})
	peers.Register(&scriptedPeerConn{peer: "carol"})

	_, err := network.AnswerFetch(src, peers, "requester", "unknown-id")
	var notHeld *network.NotHeldError
	if !errors.As(err, &notHeld) {
		t.Fatalf("AnswerFetch error = %v, want *NotHeldError", err)
	}
	if notHeld.Suggest != "carol" {
		t.Fatalf("Suggest = %q, want carol (never the requester itself)", notHeld.Suggest)
	}
}

func TestAnswerFetch_SuggestsNothingWhenNoOtherPeerIsConnected(t *testing.T) {
	src := fakeContentSource{notes: map[string]network.Note{}}
	peers := network.NewPeerManager()

	_, err := network.AnswerFetch(src, peers, "requester", "unknown-id")
	var notHeld *network.NotHeldError
	if !errors.As(err, &notHeld) {
		t.Fatalf("AnswerFetch error = %v, want *NotHeldError", err)
	}
	if notHeld.Suggest != "" {
		t.Fatalf("Suggest = %q, want empty with nobody else connected", notHeld.Suggest)
	}
}

type fakeContentSource struct {
	notes map[string]network.Note
}

func (f fakeContentSource) Has(id string) bool { _, ok := f.notes[id]; return ok }
func (f fakeContentSource) Get(id string) (network.Note, bool) {
	n, ok := f.notes[id]
	return n, ok
}
func (f fakeContentSource) Snapshot() []network.Note { return nil }
