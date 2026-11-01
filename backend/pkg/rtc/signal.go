package rtc

import (
	"context"
	"io"
	"log"
)

// The ops of the kind-21006 handshake (docs/nips/webrtc-signaling.md).
// They are strings because they ARE the wire values inside the event's
// JSON content; the network layer's MediaSignal translates.
const (
	OpWhoHas = "who-has"
	OpHave   = "have"
	OpChoose = "choose"
	OpOffer  = "offer"
	OpAnswer = "answer"
	OpIce    = "ice"
	OpEnd    = "end"
)

// End reasons (NIP: end adds reason).
const (
	EndDone      = "done"
	EndCancelled = "cancelled"
	EndFailed    = "failed"
)

// IceCandidate is one trickle candidate in wire shape — the JSON the ice
// op carries, mirroring ICECandidateInit. The NIP orders ice events
// after the offer/answer that scoped them, and the Manager enforces that
// ordering against pion's own drop-on-early-AddICECandidate behavior
// (ticket 01's trickle lesson).
type IceCandidate struct {
	Candidate     string  `json:"candidate"`
	SDPMid        *string `json:"sdpMid,omitempty"`
	SDPMLineIndex *uint16 `json:"sdpMLineIndex,omitempty"`
}

// Signal is one handshake message in transport-neutral shape. The host
// (wire_webrtc.go) builds these from parsed, verified kind-21006 events
// — From is the AUTHOR of the event, stamped there, never taken from a
// payload field (NIP-HR's identity rule, inherited verbatim) — and
// consumes the ones the Manager emits to sign and publish.
type Signal struct {
	Op     string
	From   string   // author pubkey (stamped; Manager ignores its own)
	To     []string // p-tag recipients; repeatable only for who-has
	Handle string
	SHA256 string
	CID    string
	Size   int64
	SDP    string
	Ice    *IceCandidate
	Reason string

	// SeenOn carries the relays the inbound signal was observed on; the
	// Manager copies it onto the matching responses' SeenOn so answers go
	// only where the request came from — NIP-HR's anti-reflection rule,
	// enforced here structurally so no call site can "helpfully" route
	// someone's SDP elsewhere. Inbound-only on requests; Manager fills
	// it on every Signal it emits.
	SeenOn []string
}

// BlobOpener is the serve-side possession fact handed in at the
// composition root (the SetFetch closure doctrine, ADR 0038): open the
// blob by sha256, or error — including "held but corrupt", for which the
// media layer's OpenServe drops the row and errors like a miss. Called
// twice per served session: once on who-has (should I claim?) and once
// at OPEN (re-verify across the eviction window).
type BlobOpener func(ctx context.Context, sha256 string) (io.ReadCloser, int64, error)

// PeerAsk is the same posture one plane over: answer the peer's ask for one
// event by id, or error (not held, refused, store down). It names the
// *requester* alongside the id because the answer depends on both — the same
// bytes are full service to a peer we follow and a stranger's welcome
// allowance (relays-as-trackers ticket 05), and the layer that owns that
// decision is the one installing this closure.
//
// Called once per OPEN frame, never speculatively: the accept path has
// already paid for the session by the time an ask arrives, so refusal is
// stated as an ERR frame and not as a silent drop (doctrine 2: a client that
// asked correctly gets an answer, and "no" is an answer).
type PeerAsk func(ctx context.Context, requester, id string) (io.ReadCloser, int64, error)

// emitter is the only writer of a service's outbound signal channel, shared
// by the blob Manager and the peer PeerService. Two rules make it a type
// rather than two copies of a channel send: every signal leaves stamped with
// the local identity (From is never taken from a caller's idea of who is
// sending — the same NIP-HR identity rule the inbound path enforces against
// payload lies), and sending never blocks a session — a full channel means
// the host's wire layer is stalled, and ephemeral fan-out already tolerates
// loss far better than a stalled SDP exchange does.
type emitter struct {
	self func() string
	out  chan<- Signal
}

func (e emitter) emit(s Signal) {
	s.From = e.self()
	select {
	case e.out <- s:
	default:
		log.Printf("rtc: dropping %s signal for handle %s: outbound buffer full", s.Op, s.Handle)
	}
}
