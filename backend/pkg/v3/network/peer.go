package network

import "io"

// This file sketches the PEER PLANE of the network layer. It is a design stub —
// there is no implementation yet — written down so the boundary is explicit
// before anyone tries to force peer traffic through the relay Conn.
//
// The network layer has two planes that are easy to conflate but must not share
// one interface:
//
//   - Relay plane (transport.go: Conn/Dialer). Reaches a *relay* — ours or a
//     third party's — and speaks the Nostr relay protocol: Publish(Note),
//     Query(Filter), Subscribe→notes. The "transport" there is only a network
//     *path* (WSS/Tor/I2P/Yggdrasil) carrying that one protocol.
//   - Peer plane (this file). Reaches a *peer* directly and speaks a content-
//     addressed / direct protocol: fetch a blob by hash, deliver notes straight to
//     an authenticated session. No relay, no store, no Filter.
//
// The two are different *communication modes*, not different pipes — which is why
// blobs cannot ride on Conn: Publish(Note)/Query(Filter) have no meaning for a
// hash→bytes transfer. Network *paths* (yggdrasil, tor, i2p) are reusable across
// both planes; WSS is relay-only, because a public relay speaks Nostr and nothing
// else. libp2p is the peer-native stack, which is why it belongs here and not in
// the relay Transport set.
//
// A future PeerManager (sibling to ConnectionManager) owns this plane and the
// content-routing table; see the p2p-content-routing-yggdrasil design. Direct
// delivery below is the non-reflective tier of the anti-amplification design
// (docs/nips/content-requests.md): the destination is a cryptographic peer, not a
// relay, so it cannot be aimed at a third-party victim.

// PeerID identifies a peer by its cryptographic identity — the same pubkey the
// social layer knows it by. On self-authenticating paths (yggdrasil and libp2p
// derive the address from the key) the id *is* the address, which is exactly what
// makes direct delivery non-reflective.
type PeerID string

// PeerAddr is one concrete way to reach a peer over a single network path. It
// reuses Transport for the *path* (yggdrasil, libp2p, tor, i2p) but never WSS —
// that is the relay plane. Distinct from Address, which locates a relay to store
// at, not a peer to talk to.
type PeerAddr struct {
	Peer      PeerID
	Transport Transport
	Addr      string // ygg addr, /ip4/…/p2p/…, .onion, .i2p
}

// PeerConn is a live, direct connection to one peer. Its verbs are content-
// addressed and direct — deliberately NOT the relay verbs on Conn — so the two
// planes cannot be crossed by accident.
type PeerConn interface {
	// Peer reports whose session this is.
	Peer() PeerID
	// Fetch pulls the blob named by hash, streamed back (blobs are bulk media, not
	// messages — hence a stream, not a return value). Content-addressed: the caller
	// verifies hash(bytes) == hash, so the serving peer need not be trusted for
	// integrity, only for availability.
	Fetch(hash string) (io.ReadCloser, error)
	// Deliver hands notes straight to this peer over the authenticated session —
	// the anti-amplification "direct mode". Verbatim (Note.Raw), like relay
	// fulfilment, but pointed at the peer itself rather than a SeenOn relay.
	Deliver(notes []Note) error
	// Close tears the session down.
	Close() error
}

// PeerDialer is the peer-plane counterpart to Dialer: it opens sessions to peers
// rather than relays. Registered per peer-capable path (libp2p, yggdrasil, tor,
// i2p) so path-specific code stays out of the future PeerManager, mirroring how
// Dialer keeps it out of ConnectionManager.
type PeerDialer interface {
	// Transport reports the network path this dialer reaches peers over. Never WSS.
	Transport() Transport
	// Dial opens a session to the peer at addr.
	Dial(addr PeerAddr) (PeerConn, error)
}
