package network

import "time"

// ParticipationRecord is one verified participation event, the row the
// participation ledger aggregates (relays-as-trackers ticket 05). It is
// what a serving component hands the composition root the moment something
// verifiable happened: a delivery the requester asked for, a coordination
// answer that matched one of our own outstanding wants, a decline the gate
// chose. The store keeps aggregate buckets, never a log of these — this
// type is the wire between the components that observe serving and the
// one place that persists it.
//
// Three rules carry over from the contribution ledger this plane extends:
// the row counts only requested deliveries and verified help (never
// unsolicited traffic), the amounts are what actually moved (a truncated
// delivery counts what went out, not what was asked for), and the peer is
// the wire identity — the note author on the in-direction rows, the
// requester pubkey on the out-direction ones.
type ParticipationRecord struct {
	// Peer is the counterparty: the requester when we served, the server
	// when we were served.
	Peer string
	// Direction is whose side of the exchange this row measures.
	Direction ParticipationDirection
	// Plane is which kind of traffic carried it: signed events, media
	// blobs, or relay/coordination help.
	Plane ParticipationPlane
	// Items is the event/item count that moved (ids served, help events).
	// Zero on byte-only planes.
	Items int
	// Bytes is the payload volume that moved. Zero on help-only planes.
	Bytes int64
	// Requests, Answered, Declined are the coordination-plane counters:
	// how many wants this row's window saw, how many got answers, how
	// many the gate or the store refused. Zero outside the relay plane.
	Requests int
	Answered int
	Declined int
	// At is when the event happened; the store buckets it by UTC day.
	At time.Time
}

// ParticipationDirection is whose side of the exchange a row measures.
type ParticipationDirection string

const (
	// ParticipationIn is traffic the counterparty served to us.
	ParticipationIn ParticipationDirection = "in"
	// ParticipationOut is traffic we served to the counterparty.
	ParticipationOut ParticipationDirection = "out"
)

// ParticipationPlane is the kind of traffic a row measures. HTTP/Blossom
// never produces one: it is visible as non-cooperative transport
// diagnostics only, never as participation (relays-as-trackers ticket 05).
type ParticipationPlane string

const (
	// ParticipationPlaneEvent is the signed-event plane: notes served and
	// received through the want-list protocol.
	ParticipationPlaneEvent ParticipationPlane = "event"
	// ParticipationPlaneBlob is the media plane: blob bytes moved over
	// relay-signaled WebRTC.
	ParticipationPlaneBlob ParticipationPlane = "blob"
	// ParticipationPlaneRelay is the coordination plane: verified
	// relay-list and want-list help — a Have that answered a tracked want,
	// a want we answered or the gate declined — not ordinary relay traffic.
	ParticipationPlaneRelay ParticipationPlane = "relay"
)
