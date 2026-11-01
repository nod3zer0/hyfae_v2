package rtc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"sync/atomic"

	"github.com/pion/webrtc/v4"
)

// peer.go is this package's PEER PLANE: one session per peer, carrying asks
// for individual events, where the rest of the package is a BLOB PLANE with
// one session per blob (ADR 0038, relays-as-trackers ticket 04).
//
// It is a second service rather than a mode on Manager even though the SDP
// exchange is the same code, for three reasons that each outgrew the
// shortcut:
//
//   - The blob half opens with a who-has ladder — three coordination round
//     trips before a byte moves — because a blob has no known holder. A peer
//     ask has a holder in mind already: whoever calls Dial ranked this peer.
//     Riding the ladder per ask would multiply coordination events to buy a
//     discovery answer the caller is holding.
//   - The blob plane's claim gate is a bound, not a step: an offer matching
//     no claim is dropped (manager.go's OpOffer branch) precisely so a
//     stranger cannot summon a pion engine on us by posting an event.
//     Relaxing that to serve the peer plane would hand the amplification
//     budget straight back, so this plane stands beside it with its own
//     bound — and in front of it, on the wire, sits its own event kind, so a
//     node that does not run this service is untouched by these signals.
//   - The two planes disagree on what a session is FOR. The blob one answers
//     one OPEN and is reaped; a peer session outlives its first ask, because
//     the only economy this plane offers over the relay want path is that the
//     second ask costs no handshake.
//
// What IS shared, deliberately: the frame codec, the ICE plumbing, the
// emitter's identity rule, and streamAnswered's size promise — the places
// where a silent divergence between the two planes would cost bytes on the
// wire rather than readability.

const (
	// peerChannelLabel names the peer plane's data channel. A separate label
	// rather than a reuse of "hyfae-media/1" because the two planes answer a
	// same-shaped OPEN differently — one looks a blob up by sha256, the other
	// looks an event up by id and then asks whether THIS peer may have it —
	// and a node that guessed wrong would answer with the wrong store's
	// opinion instead of refusing.
	peerChannelLabel = "hyfae-peer/1"

	// maxAskBytes bounds what one ask may return. The payload is a single
	// signed event, so this is not a streaming window but a ceiling far above
	// any event that could exist at all — NIP-01 directs relays to reject
	// event content above 64 KiB, and this node's relay checks no size
	// whatsoever, which is exactly why the receiver needs a ceiling of its own
	// instead of inheriting the network's. The blob plane's equivalent
	// (maxFetchBytes) is 256 MiB because there the payload IS the media.
	maxAskBytes = 1 << 20

	// pendingFrames is how many answer frames a session buffers while its
	// asker is not looking. Eight 64 Ki chunks is half a megabyte of queued
	// answer; past that a peer is streaming at a node that stopped reading,
	// and the honest response is to drop the session rather than absorb the
	// difference in heap.
	pendingFrames = 8
)

// maxPeerServe caps this node's peer-plane sessions, counted in both
// directions — an inbound one is the same held association. Deliberately half
// the blob plane's maxTotalServe: that one counts transient serve sessions that
// each end inside ServeTTL, while a session we dialled is held until its
// transport dies, so the two planes' footprints are not the same kind of
// temporary. It is also loose relative to demand: ticket 03's ranker hands the
// fetcher a top-K of three candidates, and all three holding a session still
// leaves room.
const maxPeerServe = 4

var (
	// ErrRefusedPeer is what a dial gets when the peer answered our offer with
	// end{failed} or hung up mid-handshake: they are at their own cap, or they
	// serve nothing.
	ErrRefusedPeer = errors.New("rtc: peer session refused")

	// ErrPeerCapFull is what both a Dial and an inbound offer meet when this
	// node will not stand another session. Distinct from ErrRefusedPeer
	// because the caller's next move differs: theirs names a peer to back off
	// from, ours is a reason to stop dialling until a session retires.
	ErrPeerCapFull = errors.New("rtc: peer-session capacity reached")
)

// PeerService dials peers and accepts their dials, one live session per peer,
// and answers an inbound ask only through the PeerAsk it was given. Like
// Manager it owns no relay connection: signals arrive through Ingest and depart
// on the out channel, and the host signs, scopes and publishes.
//
// Safe for concurrent Ingest and concurrent Dial. One session serialises its
// own outbound asks — the frame protocol carries no request id, so two asks in
// flight on one channel could not be told apart (see PeerSession.Ask).
type PeerService struct {
	cfg Config
	emitter
	ask PeerAsk // nil ⇒ this node answers no asks; it may still dial and fetch

	mu       sync.Mutex
	live     map[string]*PeerSession // by peer pubkey — one per peer, by construction
	byHandle map[string]*PeerSession // by signaling handle, either direction
}

// NewPeerService stands the peer plane. ask is the serving decision and may be
// nil: a node that fetches and never serves is a normal configuration, and
// taking nil is what lets the composition root hand this a policy-shaped
// closure without the package knowing what a policy is.
func NewPeerService(cfg Config, self func() string, ask PeerAsk, out chan<- Signal) *PeerService {
	return &PeerService{
		cfg:      cfg.withDefaults(),
		emitter:  emitter{self: self, out: out},
		ask:      ask,
		live:     map[string]*PeerSession{},
		byHandle: map[string]*PeerSession{},
	}
}

// PeerSession is one live session with one peer. The same type serves both
// directions, and a session carries asks in BOTH: a peer that dialled us handed
// us a working association, and refusing to fetch over it because we did not
// initiate would throw away the connection they offered.
//
// Nothing here decides whether a given ask deserves an answer — that is
// PeerAsk's job, and the layer installing that closure is the serving policy
// (ticket 05), not this package.
type PeerSession struct {
	svc    *PeerService
	peer   string // the other side's pubkey
	handle string // the signaling handle that established it
	seenOn []string
	dialer bool // we offered, so our signals fan out instead of echoing

	pc        *webrtc.PeerConnection
	dc        atomic.Pointer[webrtc.DataChannel]
	frames    chan Frame    // every inbound frame, decoded by the OnMessage callback
	fs        *frameSource  // sticky-error view onto frames, read by the pump
	pending   chan Frame    // answer frames, routed to the one asker in flight
	answer    chan Signal   // their answer, dialer side
	cands     chan Signal   // their trickle candidates, either direction
	end       chan Signal   // their end, as the answer pump's cancel
	opened    chan struct{} // their channel (or ours) opened
	done      chan struct{} // closed once, when this session is over
	closeOnce sync.Once

	askMu  sync.Mutex // one outbound ask at a time (frames name no request id)
	errMu  sync.Mutex
	sticky error // why the pump stopped; the asker's last word
	closed bool  // under svc.mu, so register cannot resurrect a dead session
}

// Peer names whose session this is.
func (s *PeerSession) Peer() string { return s.peer }

// isClosed reports whether the session has been torn down. Guarded by the
// service's mutex because register reads the same flag: their channel can close
// while we are still handing the session over, and a session must not be
// pooled after it is dead.
func (s *PeerSession) isClosed() bool {
	s.svc.mu.Lock()
	defer s.svc.mu.Unlock()
	return s.closed
}

// Dial opens — or returns the live — session with peer, waiting for the data
// channel to prove itself rather than for ICE: the blob plane learned that
// ICE-connected is not a data path (Config.FirstByteCap), and the channel
// opening is that same evidence one layer up. FetchCap bounds the attempt,
// because the caller's alternative — the relay want path — is already moving.
func (p *PeerService) Dial(ctx context.Context, peer string) (*PeerSession, error) {
	if peer == "" {
		return nil, errors.New("rtc: peer dial with no peer")
	}
	s := p.newSession(peer, newHandle(), nil, true)
	if !p.register(s) {
		// Either a live session won — including one they dialled us with a
		// moment ago, and from the caller's side of the API there is a usable
		// session with that peer either way, so hand it over instead of an
		// error — or this node is at capacity.
		if won, ok := p.Session(peer); ok {
			return won, nil
		}
		return nil, ErrPeerCapFull
	}
	standing := false
	defer func() {
		if !standing {
			_ = s.Close()
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, p.cfg.FetchCap)
	defer cancel()

	pc, err := newPeerConnection(p.cfg)
	if err != nil {
		return nil, err
	}
	s.pc = pc
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil { // the gathering-complete sentinel
			return
		}
		p.emit(Signal{Op: OpIce, To: []string{peer}, Handle: s.handle, Ice: iceFromInit(c.ToJSON()), SeenOn: s.seenOn})
	})
	dc, err := pc.CreateDataChannel(peerChannelLabel, nil)
	if err != nil {
		return nil, err
	}
	s.attach(dc, s.opened)

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		return nil, err
	}
	// The initiating signal of the peer plane carries no SeenOn, because
	// nothing was seen: the host fans it to the relays IT is listening on, the
	// only places an answer could reach us — exactly as a who-has does.
	p.emit(Signal{Op: OpOffer, To: []string{peer}, Handle: s.handle, SDP: offer.SDP})

	var endSeen []string // where their answer came from: where a refusal goes back
	select {
	case a := <-s.answer:
		endSeen = a.SeenOn
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: a.SDP}); err != nil {
			return nil, err
		}
	case <-s.done:
		return nil, ErrRefusedPeer
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	// From here the peer may be holding a session on us, so giving up has to
	// say so on the wire instead of leaving them streaming into a half-open
	// handshake.
	giveUp := func(err error) error {
		p.emit(Signal{Op: OpEnd, To: []string{peer}, Handle: s.handle, Reason: EndFailed, SeenOn: endSeen})
		return err
	}
	go p.drainCandidates(s)

	select {
	case <-s.opened:
	case <-s.done:
		return nil, giveUp(ErrRefusedPeer)
	case <-ctx.Done():
		return nil, giveUp(context.Cause(ctx))
	}
	go p.pump(s, context.Background(), dc)
	if s.isClosed() {
		// The channel died in the gap between OnOpen and the pump starting —
		// a hairpin pair that connected and fell over, say. Handing back a
		// corpse because the handoff succeeded would be worse than the error
		// the caller can act on.
		return nil, s.deadErr()
	}
	standing = true
	return s, nil
}

// Session returns the live session with peer, whichever side dialled.
func (p *PeerService) Session(peer string) (*PeerSession, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.live[peer]
	return s, ok
}

// Close ends every live session. The blob plane needs no equivalent — every
// Manager session is bounded by ServeTTL or FetchCap, which is why
// relayleg.Leg.Stop can leave in-flight transfers to their own deadlines — and
// this plane cannot: a session we dialled has no deadline at all, because
// outliving its first ask is its entire purpose, so teardown has to be stated
// rather than waited for. Idempotent.
func (p *PeerService) Close() error {
	p.mu.Lock()
	all := make([]*PeerSession, 0, len(p.live))
	for _, s := range p.live {
		all = append(all, s)
	}
	p.mu.Unlock()
	for _, s := range all {
		_ = s.Close()
	}
	return nil
}

// Ingest routes one verified peer-plane signal: by handle first, then by
// sender. The sender check is not redundant the way the blob plane's equivalent
// had to be — a peer-plane handle is never broadcast, so it names exactly one
// peer and any other sender is junk by construction rather than a competitor we
// lost a ladder to.
func (p *PeerService) Ingest(sig Signal) {
	if sig.From != "" && sig.From == p.emitter.self() {
		return // our own fan-out, echoed back
	}
	switch sig.Op {
	case OpOffer:
		p.accept(sig)
	case OpAnswer:
		if live := p.holder(sig); live != nil && live.dialer {
			tryPush(live.answer, sig, shortHash(sig.Handle), "answer")
		}
	case OpIce:
		// Both directions: the accepter needs the dialer's trickle too, and
		// pion dropping an early candidate silently is ticket 01's lesson on
		// both sides of an association.
		if live := p.holder(sig); live != nil {
			tryPush(live.cands, sig, shortHash(sig.Handle), "ice")
		}
	case OpEnd:
		// Either direction, and the SESSION is the unit that dies: a session
		// IS a handle here, so unlike the blob plane there is no claim left
		// underneath it worth keeping.
		if live := p.holder(sig); live != nil {
			tryPush(live.end, sig, shortHash(sig.Handle), "end")
			_ = live.Close()
		}
	}
}

// holder resolves a signal to the session that owns its handle, refusing any
// signal whose sender is not the peer that handle belongs to.
func (p *PeerService) holder(sig Signal) *PeerSession {
	p.mu.Lock()
	defer p.mu.Unlock()
	live := p.byHandle[sig.Handle]
	if live == nil || live.peer != sig.From {
		return nil
	}
	return live
}

// accept is the inbound half of Ingest: bound it, register it, then run the
// handshake off the ingest path. The session is registered HERE and not inside
// the goroutine, because their trickle candidates can arrive before a
// scheduled goroutine runs and holder drops an unregistered handle — losing
// candidates silently is the bug ticket 01 recorded.
func (p *PeerService) accept(sig Signal) {
	p.mu.Lock()
	if _, have := p.byHandle[sig.Handle]; have {
		p.mu.Unlock()
		return // a re-send of an offer we already hold; that session is live
	}
	p.mu.Unlock()

	s := p.newSession(sig.From, sig.Handle, sig.SeenOn, false)
	if !p.register(s) {
		// register is the single author of both bounds — this node's cap, and
		// one session per peer (their second offer, or a dial we started at the
		// same instant, holds the slot) — so the refusal has one statement and
		// no second copy to drift out of agreement with it.
		//
		// Refusing here, before the pion engine exists, is the point: building
		// one is the thing worth bounding. And it is said on the wire instead
		// of going quiet, because "I cannot" is an answer (doctrine 2); SeenOn
		// is the offer's, so the refusal travels only back the way it came.
		p.emit(Signal{Op: OpEnd, To: []string{sig.From}, Handle: sig.Handle, Reason: EndFailed, SeenOn: sig.SeenOn})
		return
	}
	go p.serveIncoming(s, sig)
}

func (p *PeerService) newSession(peer, handle string, seenOn []string, dialer bool) *PeerSession {
	frames := make(chan Frame, 32)
	return &PeerSession{
		svc:     p,
		peer:    peer,
		handle:  handle,
		seenOn:  append([]string(nil), seenOn...),
		dialer:  dialer,
		frames:  frames,
		fs:      &frameSource{ch: frames},
		pending: make(chan Frame, pendingFrames),
		answer:  make(chan Signal, 1),
		cands:   make(chan Signal, 64),
		end:     make(chan Signal, 1),
		opened:  make(chan struct{}, 1),
		done:    make(chan struct{}),
		sticky:  errChannelClosed,
	}
}

// attach wires one data channel's callbacks. OnMessage is attached AT arrival
// and not after the hop to whoever serves the session: the dialer sends OPEN
// the moment its own OnOpen fires, and a handler registered a goroutine later
// can miss the one frame the session exists to answer (manager.go's
// OnDataChannel comment records learning this once).
func (s *PeerSession) attach(dc *webrtc.DataChannel, opened chan struct{}) {
	s.dc.Store(dc)
	dc.OnOpen(func() {
		select {
		case opened <- struct{}{}:
		default:
		}
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		if msg.IsString {
			return
		}
		f, err := DecodeFrame(msg.Data)
		if err != nil {
			s.fs.fail(err)
			return
		}
		// ERR belongs to the ASK and so travels the asker's channel, not the
		// pump's: "I do not have that" ends one attempt (frame.go's own doc
		// says so) and must not retire a session a peer paid a handshake for.
		// A decode failure still goes through fs.fail, which is why the pump
		// can still see FrameErr — that one is our own read failing, and the
		// two have to stay tellable apart.
		if f.Type == FrameErr {
			tryPush(s.pending, f, shortHash(s.handle), "refusal")
			return
		}
		tryPush(s.frames, f, shortHash(s.handle), "frame")
	})
	dc.OnClose(func() { s.fs.fail(errChannelClosed) })
}

// register claims the session's two slots, first-writer-wins. A session that is
// already dead is refused: their channel can close before we finish handing it
// over, and pooling a corpse would hand every later caller a session that can
// only error.
func (p *PeerService) register(s *PeerSession) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s.closed || len(p.live) >= maxPeerServe {
		return false
	}
	if _, taken := p.live[s.peer]; taken {
		return false
	}
	p.live[s.peer] = s
	p.byHandle[s.handle] = s
	return true
}

// retire drops the session's slots — with the identity guard Close uses too, so
// a session that has already been replaced cannot unregister its replacement on
// the way out.
func (p *PeerService) retire(s *PeerSession) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if cur, ok := p.live[s.peer]; ok && cur == s {
		delete(p.live, s.peer)
	}
	if cur, ok := p.byHandle[s.handle]; ok && cur == s {
		delete(p.byHandle, s.handle)
	}
}

// Close tears the session down. No signal is emitted: the peer learns the
// association is gone from the association itself, and a signal published after
// the host stopped draining its channel would be dropped on the floor anyway.
func (s *PeerSession) Close() error {
	s.closeOnce.Do(func() {
		s.svc.mu.Lock()
		s.closed = true
		s.svc.mu.Unlock()
		s.svc.retire(s)
		close(s.done)
		if s.pc != nil {
			_ = s.pc.Close()
		}
	})
	return nil
}

// Ask requests one event by id and returns its bytes.
//
// The bytes come back unverified ON PURPOSE, and the split is the point: the
// blob plane hashes what it receives because a sha256 says nothing about what
// the bytes MEAN, while here the receiver verifies the event's own id and
// signature (network.parseAndVerifyEvent), which is strictly stronger — it
// proves an author signed these exact fields, not merely that some bytes hash
// to something. So this function's job ends at "the transfer the server
// promised, no byte more", and the acceptance gate stays the one the layer that
// knows what an event is already runs.
//
// Asks serialise per session because the frame protocol names no request id:
// two in flight could not be told apart. That is a throughput choice and not a
// correctness one — a caller wanting parallelism opens another session, and one
// is what a fetch for one id needs.
func (s *PeerSession) Ask(ctx context.Context, id string) ([]byte, error) {
	if id == "" {
		return nil, errors.New("rtc: ask with no id")
	}
	s.askMu.Lock()
	defer s.askMu.Unlock()

	// A dead session answers with the reason it died rather than with pion's
	// "closed pipe": the pump's last word is the one that explains something.
	if s.isClosed() {
		return nil, s.deadErr()
	}
	dc := s.dc.Load()
	if dc == nil {
		return nil, s.deadErr()
	}
	// Drop whatever a peer queued while nobody was asking: a refusal that
	// arrives unsolicited must not become the answer to the next honest ask.
	for {
		select {
		case <-s.pending:
			continue
		default:
		}
		break
	}
	if err := dc.Send(EncodeOpen(id, "")); err != nil {
		return nil, err
	}
	// One FetchCap for the whole ask and no per-frame cap: FirstByteCap exists
	// on the blob plane because ICE-connected can be a blackhole, and here the
	// channel already opened before this session was handed out.
	ctx, cancel := context.WithTimeout(ctx, s.svc.cfg.FetchCap)
	defer cancel()

	var (
		body []byte
		want int64 = -1
	)
	for {
		var f Frame
		select {
		case got, open := <-s.pending:
			if !open {
				return nil, s.deadErr()
			}
			f = got
		case <-s.done:
			return nil, s.deadErr()
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
		switch f.Type {
		case FrameErr:
			// The peer's own words, and the session stays open: one refused
			// ask is not a reason to lose the association.
			return nil, fmt.Errorf("rtc: the peer refused this ask: %s", f.Reason)
		case FrameOK:
			if want >= 0 {
				return nil, errors.New("rtc: second OK on one ask")
			}
			if f.Size > maxAskBytes {
				return nil, errors.New("rtc: OK names a size past the event ceiling")
			}
			want = f.Size
		case FrameData:
			if want < 0 {
				return nil, errors.New("rtc: DATA before OK")
			}
			if int64(len(body))+int64(len(f.Data)) > want {
				// Refused before the append: a server cannot put one byte more
				// than it promised into our heap — the rule drainTransfer
				// enforces before the write to disk.
				return nil, errors.New("rtc: DATA past the promised size")
			}
			body = append(body, f.Data...)
		case FrameEnd:
			if f.SHA256 != "" && f.SHA256 != id {
				return nil, errors.New("rtc: END names a different ask")
			}
			if int64(len(body)) != want {
				return nil, errors.New("rtc: END after a short transfer")
			}
			return body, nil
		default:
			return nil, ErrUnknownFrame
		}
	}
}

// serveIncoming is the accept half: meet their SDP, take their channel, then
// hand the session to the pump. Every failure leaves quietly, with a local log
// line, because there is no ladder to walk on to — the peer chose us, and a
// broken association is one they discover on their own side too.
func (p *PeerService) serveIncoming(s *PeerSession, sig Signal) {
	defer func() { _ = s.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), p.cfg.ServeTTL)
	defer cancel()

	pc, err := newPeerConnection(p.cfg)
	if err != nil {
		log.Printf("rtc: peer %s: %v", shortHash(s.peer), err)
		return
	}
	s.pc = pc
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		p.emit(Signal{Op: OpIce, To: []string{s.peer}, Handle: s.handle, Ice: iceFromInit(c.ToJSON()), SeenOn: s.seenOn})
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) { s.attach(dc, s.opened) })

	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sig.SDP}); err != nil {
		log.Printf("rtc: peer %s set offer: %v", shortHash(s.peer), err)
		return
	}
	go p.drainCandidates(s)
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		return
	}
	p.emit(Signal{Op: OpAnswer, To: []string{s.peer}, Handle: s.handle, SDP: answer.SDP, SeenOn: s.seenOn})

	select {
	case <-s.opened:
	case <-s.done:
		return
	case <-ctx.Done():
		return
	}
	p.pump(s, ctx, s.dc.Load())
}

// pump is the session's single reader, in both directions: an OPEN frame is an
// ask to answer, and anything else in the OK/DATA/END family belongs to the one
// ask we have out. One loop rather than two because both halves are true at
// once — a peer we dialled can ask us back on the same association — and a
// reader that understood only its own direction would make every inbound
// session one frame away from a protocol violation.
//
// When it stops, the session stops: there is no resuming a frame stream that
// was misread mid-message.
func (p *PeerService) pump(s *PeerSession, ctx context.Context, dc *webrtc.DataChannel) {
	// ServeTTL is the idle bound in BOTH directions: a stranger cannot hold a
	// session open on us forever, and a session we dialled is worth keeping
	// only while it is moving. Re-paying one handshake after an idle ServeTTL
	// is the same cost the blob plane pays per transfer, which is the floor
	// this plane improves on rather than escapes — and symmetric bounds are the
	// kind a simulation can predict.
	var err error
	for {
		var f Frame
		if err = s.fs.next(ctx, &f, p.cfg.ServeTTL); err != nil {
			break
		}
		switch f.Type {
		case FrameOpen:
			// One answer at a time: an ask arriving mid-stream waits its turn,
			// which is why the serve side takes its own per-ask deadline inside
			// answerAsk instead of inheriting this loop's.
			err = p.answerAsk(ctx, s, dc, f.SHA256)
		case FrameOK, FrameData, FrameEnd:
			// FrameErr is absent from this table on purpose: attach routes it
			// straight to the asker, since a refusal ends an attempt and not a
			// session.
			select {
			case s.pending <- f:
			default:
				err = errors.New("rtc: answer frames with no asker keeping up")
			}
		default:
			err = ErrUnknownFrame
		}
		if err != nil {
			break
		}
	}
	s.failWith(err)
	_ = s.Close()
}

// answerAsk answers one OPEN. Every non-delivery is an ERR frame followed by the
// NEXT OPEN, and not a closed session: "I do not have that" and "I will not talk
// to you" are different answers, and collapsing them would let a single miss end
// a session a peer earned. A failure that belongs to the channel does end it —
// stating a refusal into a dead association helps nobody.
func (p *PeerService) answerAsk(ctx context.Context, s *PeerSession, dc *webrtc.DataChannel, id string) error {
	if id == "" {
		return errors.New("rtc: OPEN frame without an id") // DecodeFrame already refuses this; belt, and a stated reason
	}
	actx, cancel := context.WithTimeout(ctx, p.cfg.ServeTTL)
	defer cancel()

	if p.ask == nil {
		// Bidirectional sessions make this reachable: we dialled a peer who
		// serves nothing, so the offer we would have refused arrives here
		// instead. The session stays up — we can still fetch from them.
		if !sendFrame(dc, EncodeErr("rtc: this node serves no peer asks")) {
			return errChannelClosed
		}
		return nil
	}
	rc, size, err := p.ask(actx, s.peer, id)
	if err != nil {
		if !sendFrame(dc, EncodeErr(err.Error())) {
			return errChannelClosed
		}
		return nil
	}
	defer rc.Close()
	if size > maxAskBytes {
		if !sendFrame(dc, EncodeErr("rtc: content past the event ceiling")) {
			return errChannelClosed
		}
		return nil
	}
	// LimitReader is not redundant with the check above: the check reads the
	// source's own claim, this one refuses to be bounded by a claim at all.
	err = streamAnswered(actx, dc, p.cfg.ChunkSize, id, size, io.LimitReader(rc, maxAskBytes), s.end)
	if err == nil {
		return nil
	}
	// A transfer that failed after it started still gets its ERR: the asker is
	// holding an open promise with a size in it, and the choice on offer is a
	// stated refusal or a deadline. Only a dead association is worth ending the
	// session over — stating a refusal into one helps nobody.
	sendFrame(dc, EncodeErr(err.Error()))
	if errors.Is(err, errChannelClosed) {
		return err
	}
	return nil
}

// drainCandidates applies trickle candidates for the life of the session, and
// takes no context to say so: the handshake's own deadline is the wrong
// lifetime for this goroutine. The dial path's FetchCap context expires the
// moment Dial returns — one frame into a session that exists to outlive its
// first ask — and candidates that arrive after the answer are the ones that
// decide whether a pair across NAT connects at all (ticket 01 recorded exactly
// this on the blob plane's serve side, where a one-shot drain after the SDP
// silently dropped every server-side srflx candidate). The session's own end
// channel is the only correct stop signal, and Close always closes it.
func (p *PeerService) drainCandidates(s *PeerSession) {
	for {
		select {
		case sig := <-s.cands:
			if sig.Ice == nil || s.pc == nil {
				continue
			}
			if err := s.pc.AddICECandidate(iceToInit(*sig.Ice)); err != nil {
				log.Printf("rtc: peer %s add candidate: %v", shortHash(s.peer), err)
			}
		case <-s.done:
			return
		}
	}
}

// failWith records why the pump stopped, then lets an asker read that reason
// instead of a bare closed channel. Only the pump calls it, and only before
// closing pending, so the read needs no handshake beyond this mutex.
func (s *PeerSession) failWith(err error) {
	s.errMu.Lock()
	if err != nil {
		s.sticky = err
	}
	s.errMu.Unlock()
	close(s.pending)
}

func (s *PeerSession) deadErr() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.sticky
}
