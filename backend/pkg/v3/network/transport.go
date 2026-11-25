package network

// Transport is a wire protocol a relay can be reached over. The network layer is
// transport-agnostic: relay selection (Rendezvous) treats transport as one more
// ranking input, while the actual dialing lives behind a Dialer adapter in
// ConnectionManager.
type Transport int

const (
	TransportWSS Transport = 0 // plain websocket relays
	TransportP2P Transport = 2 // direct peer transport placeholder
	TransportI2P Transport = 3 // i2p
	TransportTor Transport = 4 // tor / onion
	// TransportWebRTC names the relay-signaled blob plane (ADR 0038).
	// It exists for the 21004/21005 transport vocabulary and the
	// media tier's own bookkeeping; deliberately it is NOT in
	// allTransports, so the event-path Fulfiller never advertises it
	// servable in a FetchReject — a 21004 naming "webrtc" correctly
	// degrades to the next transport, because event-content delivery
	// over WebRTC is explicitly future work (ADR 0038).
	TransportWebRTC Transport = 5 // relay-signaled webrtc data channel (blob plane)
)

// allTransports lists every defined transport, in preference order (WSS first),
// for iterating capability sets (e.g. filling a FetchReject's supported list).
var allTransports = []Transport{
	TransportWSS, TransportP2P, TransportI2P, TransportTor,
}

func (t Transport) String() string {
	switch t {
	case TransportWSS:
		return "wss"
	case TransportP2P:
		return "p2p"
	case TransportI2P:
		return "i2p"
	case TransportTor:
		return "tor"
	case TransportWebRTC:
		return "webrtc"
	default:
		return "unknown"
	}
}

// Address is one concrete way to reach a relay over a single transport.
type Address struct {
	Transport Transport
	Addr      string // transport-specific address, e.g. wss://…
}

// Endpoint is a fully-resolved way to reach one relay: the relay identity plus
// the transport address Rendezvous chose as best. Rendezvous emits ranked
// Endpoints; ConnectionManager dials them (falling back through the relay's other
// Addresses if the chosen one fails).
type Endpoint struct {
	Relay   Relay
	Address Address
}

// Conn is a live connection to a relay over some transport. The concrete type is
// owned by the Dialer's transport adapter; ConnectionManager pools these.
type Conn interface {
	// Endpoint reports which relay/transport this connection reaches.
	Endpoint() Endpoint
	// Healthy reports whether the underlying connection is still live —
	// the pool's reuse check. A pooled conn that lost its socket must be
	// redialed, not handed to another Subscribe: a REQ sent on a dead
	// socket is silently lost, and the subscription standing on it waits
	// forever for events nothing will ever send (the rotating static-feed
	// shortfall the static-overlay study kept hitting).
	Healthy() bool
	// Publish sends a note to the relay. The adapter handles protocol
	// serialisation (e.g. Nostr ["EVENT", {...}] over WebSocket).
	Publish(note Note) error
	// Query fetches the stored notes matching filter and returns once the relay
	// reports end-of-stored-events (a one-shot request/response).
	Query(filter Filter) ([]Note, error)
	// Subscribe opens a live subscription: matching notes arrive on the channel
	// until the returned cancel func is called, which also closes the channel.
	Subscribe(filter Filter) (<-chan Note, func(), error)
	// Close tears the connection down.
	Close() error
}

// Dialer is a transport adapter (the "port" in ports-and-adapters). One is
// registered per supported transport, keeping transport-specific code out of
// ConnectionManager and Rendezvous.
type Dialer interface {
	// Transport reports which transport this dialer handles.
	Transport() Transport
	// Dial opens a connection to addr, which must be for this dialer's transport.
	Dial(addr Address) (Conn, error)
}
