package network

import (
	"errors"
	"io"
)

// This file sketches the PEER PLANE of the network layer: the boundary that
// keeps peer traffic from being forced through the relay Conn. It was written
// as a stub, before any of it existed, and the stub survived contact with the
// implementation intact — the verbs below are the ones PeerManager
// (peermanager.go) and pkg/rtc's peer plane (relays-as-trackers ticket 04)
// speak. What that ticket does not add is a production PeerDialer: the
// composition root registers one in stage 04d, and until it does this plane
// has sessions only when a test or a caller opens them.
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
// PeerManager (peermanager.go) is the sibling to ConnectionManager that owns
// this plane: the live sessions and the dialers that open them. The
// content-routing table this sketch promised is still not a thing — holdings
// are discovered per ask, by want-list on the relay plane and by a declining
// peer's suggestion (NotHeldError) on this one. Direct delivery below is the
// non-reflective tier of the anti-amplification design
// (docs/nips/content-requests.md): the destination is a cryptographic peer, not a
// relay, so it cannot be aimed at a third-party victim.

// PeerID identifies a peer by its cryptographic identity — the same pubkey the
// social layer knows it by. On self-authenticating paths (yggdrasil and libp2p
// derive the address from the key) the id *is* the address, which is exactly what
// makes direct delivery non-reflective.
type PeerID string

// PeerAddr is one concrete way to reach a peer over a single network path. It
// reuses Transport for the *path* (yggdrasil, libp2p, tor, i2p, webrtc) but
// never WSS — that is the relay plane. Distinct from Address, which locates a
// relay to store at, not a peer to talk to.
type PeerAddr struct {
	Peer      PeerID
	Transport Transport
	// Addr is the path-specific dial target — a ygg addr, a
	// /ip4/…/p2p/… multiaddr, a .onion or .i2p host. Empty for
	// TransportWebRTC, where there is no address to dial: the pubkey in
	// Peer *is* the rendezvous, because a WebRTC session is opened by
	// publishing signaling addressed to that key over relays we both
	// already speak to. An empty Addr is therefore a valid Addr, which is
	// why nothing in this plane may treat it as a missing-field sentinel —
	// PeerManager.Connect takes the Transport as the whole decision.
	Addr string
}

// PeerConn is a live, direct connection to one peer. Its verbs are content-
// addressed and direct — deliberately NOT the relay verbs on Conn — so the two
// planes cannot be crossed by accident.
type PeerConn interface {
	// Peer reports whose session this is.
	Peer() PeerID
	// Fetch pulls the content named by hash, streamed back (blobs and whole
	// signed events are bulk, not messages — hence a stream, not a return
	// value). Content-addressed, and the check follows what hash names: for a
	// media blob, hash(bytes) == hash; for an event id — the direct-fetch case,
	// ADR 0017 — the caller re-parses the bytes and requires evt.ID == hash
	// alongside CheckID and CheckSignature (parseAndVerifyEvent), because an
	// event's id is a hash of its own structured fields and nothing else. Either
	// way the serving peer need not be trusted for integrity, only for
	// availability.
	Fetch(hash string) (io.ReadCloser, error)
	// Deliver hands notes straight to this peer over the authenticated session —
	// the anti-amplification "direct mode". Verbatim (Note.Raw), like relay
	// fulfilment, but pointed at the peer itself rather than a SeenOn relay.
	// A session whose protocol has no unsolicited-message leg returns an error
	// naming that, never a nil: a caller that believes a note was handed over is
	// worse off than one that was told the rung is missing.
	Deliver(notes []Note) error
	// Close tears the session down.
	Close() error
}

// ErrSessionGone is what a Fetch failure carries when the reason is that the
// session can no longer carry asks — the association died, or the layer behind
// it retired it. It is a wrapper target, not a bare return: an implementation
// states its own reason and joins this one to it
// (fmt.Errorf("…: %w", ErrSessionGone)).
//
// The distinction exists because the pool cannot infer it. A Fetch that fails
// for any other reason may mean the peer declined — a serving gate with a
// window in it (directserve.go) refuses an ask on a perfectly healthy session,
// and one that refuses twice in an hour is not a broken session. Dropping the
// session on that answer would re-pay a handshake per refused fetch, which is
// the cost this plane exists to avoid; dropping it on a dead one means every
// later fetch wastes a hop discovering the same thing. So the implementation,
// which knows, says so.
var ErrSessionGone = errors.New("network: peer session is gone")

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
