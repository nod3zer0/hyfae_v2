package network

import (
	"fmt"
	"io"
	"sync"
)

// PeerManager owns the peer plane (see peer.go): the live, already-
// authenticated direct sessions to specific peers, and the PeerDialers
// that open them. Sibling to ConnectionManager, which owns the relay
// plane — kept as a separate type because the two planes cannot share
// one interface (peer.go's own doc comment).
type PeerManager struct {
	mu      sync.Mutex
	dialers map[Transport]PeerDialer
	conns   map[PeerID]PeerConn
}

// NewPeerManager creates an empty PeerManager: no dialers, no sessions.
func NewPeerManager() *PeerManager {
	return &PeerManager{
		dialers: make(map[Transport]PeerDialer),
		conns:   make(map[PeerID]PeerConn),
	}
}

// RegisterDialer adds d as the peer-plane dialer for its transport,
// mirroring ConnectionManager.RegisterDialer's relay-plane counterpart.
func (m *PeerManager) RegisterDialer(d PeerDialer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dialers[d.Transport()] = d
}

// Connect opens (or reuses) a session to addr.Peer, pooling it by peer
// id for reuse — a later Connect (or Connected check) for the same peer
// never redials while the session is still live. Dialing happens outside
// m.mu (it's blocking I/O), so two concurrent Connect calls for the same
// not-yet-connected peer can both dial; the pool is rechecked after
// dialing and the loser's connection is closed rather than silently
// discarded still-open, mirroring ConnectionManager.dial's own established
// pattern for the identical relay-plane race.
func (m *PeerManager) Connect(addr PeerAddr) (PeerConn, error) {
	m.mu.Lock()
	if conn, ok := m.conns[addr.Peer]; ok {
		m.mu.Unlock()
		return conn, nil
	}
	dialer, ok := m.dialers[addr.Transport]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("network: no peer dialer registered for transport %v", addr.Transport)
	}
	conn, err := dialer.Dial(addr)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.conns[addr.Peer]; ok {
		conn.Close()
		return existing, nil
	}
	m.conns[addr.Peer] = conn
	return conn, nil
}

// Register pools an already-established conn directly — for a session
// accepted inbound rather than dialed out, keyed by conn.Peer().
func (m *PeerManager) Register(conn PeerConn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conns[conn.Peer()] = conn
}

// Disconnect closes and forgets peer's session. A no-op if peer has none.
func (m *PeerManager) Disconnect(peer PeerID) error {
	m.mu.Lock()
	conn, ok := m.conns[peer]
	delete(m.conns, peer)
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return conn.Close()
}

// Connected reports whether peer currently has a live session, returning
// it if so — the fact SourceSelector's direct-mode decision hinges on.
func (m *PeerManager) Connected(peer PeerID) (PeerConn, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	conn, ok := m.conns[peer]
	return conn, ok
}

// CanDial reports whether some registered dialer would act on an address
// over tr — i.e. whether Connect to such an address would attempt anything at
// all. It exists so callers can tell "I have an address" from "I can use it":
// an address over a path nobody registered a dialer for is not a way to reach
// anyone, and a fetcher that tried it would pay a hop (DirectFetcher's budget)
// for a map lookup.
func (m *PeerManager) CanDial(tr Transport) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.dialers[tr]
	return ok
}

// ConnectedPeers lists every peer with a live session, in no particular
// (and not necessarily stable) order — callers that need a ranking use
// SourceSelector.Candidates instead.
func (m *PeerManager) ConnectedPeers() []PeerID {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]PeerID, 0, len(m.conns))
	for id := range m.conns {
		out = append(out, id)
	}
	return out
}

// NotHeldError is returned by PeerConn.Fetch when the peer does not hold
// the requested content. Suggest optionally names another peer who
// might (ADR 0017: "a friend who can't or won't answer may optionally
// point to someone else who might have it") — "" means no suggestion.
type NotHeldError struct {
	Suggest PeerID
}

func (e *NotHeldError) Error() string {
	if e.Suggest == "" {
		return "network: peer does not hold the requested content"
	}
	return fmt.Sprintf("network: peer does not hold the requested content, suggests %s", e.Suggest)
}

// AnswerFetch is the responder-side logic any concrete PeerConn
// implementation's own Fetch method delegates to: look up hash (a note's
// ID — content-addressed, per peer.go) in source, the same ContentSource
// Fulfiller itself answers relay-mode fetches from, and return its Raw
// bytes verbatim if held. This is ADR 0017's "same Fulfiller logic
// already used for relay mode, applied over a direct transport" — not a
// second, parallel serving mechanism.
//
// If not held, AnswerFetch optionally suggests another currently-
// connected peer (never the requester itself) who might have it, per
// ticket 16's decline-with-suggestion criterion.
//
// It is now a two-line shim over DirectServer rather than a second
// implementation, and that is the whole point of the shape: an uncapped
// DirectServer answers exactly as this function always did, so a transport
// that has not been given a gate keeps the behaviour it shipped with, while
// a host that wants one passes the same Policy and Meter to both entry
// points and gets one window per requester instead of one per plane. The
// byte count DirectServer returns is dropped here because PeerConn.Fetch's
// contract is a bare ReadCloser — a framing transport that needs a size up
// front (rtc's peer plane) calls ServeFetch instead.
func AnswerFetch(source ContentSource, peers *PeerManager, requester PeerID, hash string) (io.ReadCloser, error) {
	rc, _, err := (&DirectServer{Source: source, Peers: peers}).ServeFetch(requester, hash)
	return rc, err
}

// declineFetch is the decline both direct serve paths answer with when we do
// not hold the id: a NotHeldError naming another connected peer (never the
// requester) when there is one to name. One author because the rule is a
// rule, not a detail — a peer that gets a suggestion from one entry point and
// none from the other would rank one of them better for no reason.
func declineFetch(peers *PeerManager, requester PeerID) *NotHeldError {
	if peers != nil {
		for _, candidate := range peers.ConnectedPeers() {
			if candidate != requester {
				return &NotHeldError{Suggest: candidate}
			}
		}
	}
	return &NotHeldError{}
}
