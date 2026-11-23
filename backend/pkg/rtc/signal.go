package rtc

import (
	"context"
	"io"
	"log"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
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
	SDP string
	// Ices carries a whole gathering pass in one signal (ticket 09,
	// opened by live 2026-11-22 rate limiting: one event per candidate
	// tripped relay rate limits mid-handshake, and the answer arrived
	// after the fetcher's own cap had killed the connection it had just
	// finished negotiating).
	Ices   []IceCandidate
	Reason string
	Chunks []chunking.Piece // non-empty only on a manifest-capable have

	// SeenOn carries the relays the inbound signal was observed on; the
	// Manager copies it onto the matching responses' SeenOn so answers go
	// only where the request came from — NIP-HR's anti-reflection rule,
	// enforced here structurally so no call site can "helpfully" route
	// someone's SDP elsewhere. Inbound-only on requests; Manager fills
	// it on every Signal it emits.
	SeenOn []string
}

// BudgetIcePerSignal caps one batched gathering pass; a mobile node
// with more interfaces than this emits the tail individually.
const BudgetIcePerSignal = 16

// iceBatcher collects one gathering pass. Over relays, trickle buys
// nothing (each hop costs a round trip through the relay anyway) and
// candidate-per-candidate events trip relay rate limits (live
// 2026-11-22: the android's handshake died under "slow down matey").
// Two-tier reduction:
//
//   - the offer/answer SDP waits (bounded) for the gather and carries
//     the candidates inline — standard SDP — so the common handshake
//     emits NO ice signal at all;
//   - a gather that missed the SDP window emits as ONE batched signal;
//   - candidates arriving after the SDP went out (interface churn)
//     emit individually, exactly as they always did.
type iceBatcher struct {
	mu       sync.Mutex
	ices     []IceCandidate
	done     bool          // gathering complete seen (nil sentinel)
	embedded bool          // the SDP took this pass
	missed   bool          // the SDP window closed without embedding
	emitted  bool          // the batch signal went out exactly once
	gathered chan struct{} // closed at done; the SDP waiter selects on it
	handle   string
	sha      string
	to       []string
	seenOn   []string
	emit     func(Signal)
}

func newIceBatcher(handle, sha string, to []string, seenOn []string, emit func(Signal)) *iceBatcher {
	return &iceBatcher{handle: handle, sha: sha, to: to, seenOn: seenOn, emit: emit, gathered: make(chan struct{})}
}

// gatheredChannel is the SDP waiter's wake: closed when the nil
// candidate sentinel says gathering is complete.
func (b *iceBatcher) gatheredChannel() <-chan struct{} {
	return b.gathered
}

// embed records that the SDP in flight carries this pass's candidates,
// so the batch must not also go out as ice signals.
func (b *iceBatcher) embed() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.embedded = true
}

// missSDP records that the SDP window closed bare; if the gather is
// already complete the batch goes out as one signal now.
func (b *iceBatcher) missSDP() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.missed = true
	b.emitBatchLocked()
}

// drainIfMissed is the missSDP for a window that closed before the
// gather did: the batch emits when the gather later completes.
func (b *iceBatcher) drainIfMissed() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.done {
		return
	}
	b.emitBatchLocked()
}

func (b *iceBatcher) emitBatchLocked() {
	if b.emitted || b.embedded || len(b.ices) == 0 {
		return
	}
	b.emitted = true
	b.emit(Signal{Op: OpIce, To: b.to, Handle: b.handle, SHA256: b.sha, Ices: b.ices, SeenOn: b.seenOn})
}

// flush completes the pass: it wakes the SDP waiter and leaves the
// emit decision to it — embed() suppresses the batch (candidates ride
// the SDP), missSDP() drains it. flush itself emits only when the
// window already declared its miss.
func (b *iceBatcher) flush() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return
	}
	b.done = true
	close(b.gathered)
	if b.missed {
		b.emitBatchLocked()
	}
}

func (b *iceBatcher) add(c IceCandidate) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done || len(b.ices) >= BudgetIcePerSignal {
		// pass closed (or full): back to one signal per candidate —
		// interface churn and over-cap tails are the trickle that remains.
		b.emit(Signal{Op: OpIce, To: b.to, Handle: b.handle, SHA256: b.sha, Ices: []IceCandidate{c}, SeenOn: b.seenOn})
		return
	}
	b.ices = append(b.ices, c)
}

// BlobOpener is the serve-side possession fact handed in at the
// composition root (the SetFetch closure doctrine, ADR 0038): open the
// blob by sha256, or error — including "held but corrupt", for which the
// media layer's OpenServe drops the row and errors like a miss. Called
// twice per served session: once on who-has (should I claim?) and once
// at OPEN (re-verify across the eviction window).
type BlobOpener func(ctx context.Context, sha256 string) (io.ReadCloser, int64, error)

// emitter is the only writer of the media Manager's outbound signal channel.
// Every signal leaves stamped with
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
