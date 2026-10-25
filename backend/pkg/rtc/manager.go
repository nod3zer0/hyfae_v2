package rtc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
)

// channelLabel names the single ordered, reliable data channel every
// transfer rides (NIP: data channel "hyfae-media/1").
const channelLabel = "hyfae-media/1"

// backpressureHighWater parks the DATA pump once this many bytes sit
// un-acked in the SCTP send queue — the same 4 Mi budget the ticket-01
// spike streamed 5 MiB through without stalling or OOMing.
const backpressureHighWater = 4 << 20

// Manager runs the relay-signaled handshake on both sides: it fetches
// blobs (Fetch) and serves blobs (reacting to who-has through the
// BlobOpener), driving one pion session per handle. It owns no relay
// connection: signals arrive via Ingest, depart via the out channel
// given at construction; the host signs and publishes them, and delivers
// inbound ones only after the relay layer's p-scoping (the Manager has no
// way to second-guess which signals its host should have shown it).
//
// A Manager is safe for concurrent Ingest; Fetch may run concurrently
// with itself and with serving.
type Manager struct {
	cfg    Config
	self   func() string // local pubkey, stamped onto every emitted Signal
	opener BlobOpener    // nil ⇒ this node never serves (announce-only posture)
	out    chan<- Signal

	mu         sync.Mutex
	fetches    map[string]*fetchSession   // ours, by handle
	claims     map[string]*serveClaim     // who-has we accepted, by handle
	sessions   map[string]*serveSession   // served transfers, by handle
	claimsSeen map[string]map[string]bool // handle -> claimants overheard (anti-herd)
}

// New builds a Manager. out is written from many goroutines and must be
// buffered and drained by the host until process exit; a full out drops
// the signal with a log rather than blocking the session — ephemeral
// fan-out already tolerates loss (that is why who-has re-issues), and a
// stalled out channel means the host's wire layer is stalled anyway.
func New(cfg Config, self func() string, opener BlobOpener, out chan<- Signal) *Manager {
	return &Manager{
		cfg:        cfg.withDefaults(),
		self:       self,
		opener:     opener,
		out:        out,
		fetches:    map[string]*fetchSession{},
		claims:     map[string]*serveClaim{},
		sessions:   map[string]*serveSession{},
		claimsSeen: map[string]map[string]bool{},
	}
}

// emit publishes one signal onto the host channel. From and SeenOn
// discipline is enforced here, not at call sites: From is always the
// local identity, and the Manager only ever emits responses toward the
// SeenOn set of the request being answered (there is no API to name a
// destination relays at all — the reflection hole stays structurally
// shut, as in NIP-HR).
func (m *Manager) emit(s Signal) {
	s.From = m.self()
	select {
	case m.out <- s:
	default:
		log.Printf("rtc: dropping %s signal for handle %s: outbound buffer full", s.Op, s.Handle)
	}
}

// Ingest feeds one verified inbound signal. It never blocks on session
// work: every branch hands off to a buffered channel or a goroutine.
func (m *Manager) Ingest(s Signal) {
	if s.From != "" && s.From == m.self() {
		return // our own fan-out echoed back; khatru does this to subscribers who publish
	}
	m.mu.Lock()
	fs := m.fetches[s.Handle]
	ss := m.sessions[s.Handle]
	cl := m.claims[s.Handle]
	if s.Op == OpHave && s.Handle != "" {
		// Every have is overheard wisdom about herd size, whoever it is
		// for: the server-side claim gate counts these so N peers with
		// the blob answer a who-has with at most MaxServers of them.
		set := m.claimsSeen[s.Handle]
		if set == nil {
			set = map[string]bool{}
			m.claimsSeen[s.Handle] = set
		}
		set[s.From] = true
	}
	m.mu.Unlock()

	switch s.Op {
	case OpWhoHas:
		if m.opener != nil && s.SHA256 != "" && s.Handle != "" && cl == nil && fs == nil {
			go m.considerClaim(s)
		}
	case OpHave:
		if fs != nil {
			tryPush(fs.haves, s, s.Handle, "have")
		}
	case OpChoose:
		if cl != nil && cl.fetcher == s.From {
			m.mu.Lock()
			delete(m.claims, s.Handle)
			delete(m.claimsSeen, s.Handle)
			ss = &serveSession{
				claim:  *cl,
				offer:  make(chan Signal, 1),
				cands:  make(chan Signal, 32),
				end:    make(chan Signal, 1),
				closed: make(chan struct{}),
			}
			m.sessions[s.Handle] = ss
			m.mu.Unlock()
			go m.serveTransfer(ss)
		}
	case OpOffer:
		if ss != nil {
			tryPush(ss.offer, s, s.Handle, "offer")
		}
	case OpAnswer:
		if fs != nil {
			tryPush(fs.answer, s, s.Handle, "answer")
		}
	case OpIce:
		switch {
		case fs != nil:
			tryPush(fs.cands, s, s.Handle, "ice")
		case ss != nil:
			tryPush(ss.cands, s, s.Handle, "ice")
		}
	case OpEnd:
		if ss != nil {
			tryPush(ss.end, s, s.Handle, "end")
		}
		if fs != nil {
			// A server's end{failed} mid-transfer is exactly an ERR frame
			// with extra steps; fold the two paths together.
			tryPush(fs.frames, Frame{Type: FrameErr, Reason: "peer ended: " + s.Reason}, s.Handle, "end→err")
		}
	}
}

// considerClaim answers a who-has — off Ingest's caller goroutine,
// because possession probing and jitter waits have no business blocking
// the signal pump.
func (m *Manager) considerClaim(sig Signal) {
	ctx, cancel := context.WithTimeout(context.Background(), m.cfg.ServeTTL)
	defer cancel()

	rc, size, err := m.opener(ctx, sig.SHA256)
	if err != nil {
		return // not held (or corrupt — OpenServe already dropped it): stay silent
	}
	rc.Close()

	// Jitter first, then count: peers that claimed during our wait push
	// us under the cap. The jitter decorrelates the herd; the cap bounds
	// the damage. Both halves are the Fulfiller's claim discipline,
	// transplanted to the blob plane.
	if m.cfg.JitterMax > 0 {
		n, err := rand.Int(rand.Reader, big.NewInt(m.cfg.JitterMax.Milliseconds()))
		if err == nil {
			time.Sleep(time.Duration(n.Int64()) * time.Millisecond)
		}
	}

	m.mu.Lock()
	if m.peerSessionsLocked(sig.From) >= m.cfg.MaxSessions {
		m.mu.Unlock()
		return // already serving this peer at capacity; someone else's turn
	}
	if len(m.claimsSeen[sig.Handle]) >= m.cfg.MaxServers {
		m.mu.Unlock()
		return // enough peers already claimed; adding ours is pure herd
	}
	if m.claimsSeen[sig.Handle] == nil {
		m.claimsSeen[sig.Handle] = map[string]bool{}
	}
	m.claimsSeen[sig.Handle][m.self()] = true
	m.claims[sig.Handle] = &serveClaim{
		handle:  sig.Handle,
		fetcher: sig.From,
		sha256:  sig.SHA256,
		cid:     sig.CID,
		size:    size,
		seenOn:  append([]string(nil), sig.SeenOn...),
	}
	m.mu.Unlock()

	m.emit(Signal{
		Op: OpHave, To: []string{sig.From}, Handle: sig.Handle,
		SHA256: sig.SHA256, CID: sig.CID, Size: size, SeenOn: sig.SeenOn,
	})
}

// peerSessionsLocked counts live served sessions for one fetcher.
// Callers hold m.mu.
func (m *Manager) peerSessionsLocked(peer string) int {
	n := 0
	for _, ss := range m.sessions {
		if ss.claim.fetcher == peer {
			n++
		}
	}
	return n
}

// serveTransfer drives the server half of one accepted transfer:
// offer→answer→data channel→stream. The whole session lives inside
// ServeTTL, so a fetcher that chose us and then vanished costs one
// expired pion session, not a leak.
func (m *Manager) serveTransfer(ss *serveSession) {
	defer m.closeSession(ss)

	ctx, cancel := context.WithTimeout(context.Background(), m.cfg.ServeTTL)
	defer cancel()

	var sig Signal
	select {
	case sig = <-ss.offer:
	case <-ss.end:
		return // fetcher gave up before we even met
	case <-ctx.Done():
		return // offer never came; ServeTTL reaped the claim
	}

	pc, err := newPeerConnection(m.cfg)
	if err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	defer pc.Close()
	ss.pc = pc

	dcChan := make(chan *webrtc.DataChannel, 1)
	fs := &frameSource{ch: make(chan Frame, 32)}
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		// OnMessage attaches AT arrival, not after the channel hop to
		// the pump: the fetcher sends OPEN the moment its own OnOpen
		// fires, and a handler registered a goroutine later could miss
		// the very first frame of the transfer it exists to serve.
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			if msg.IsString {
				return
			}
			f, err := DecodeFrame(msg.Data)
			if err != nil {
				fs.fail(err)
				return
			}
			tryPush(fs.ch, f, ss.claim.handle, "frame")
		})
		tryPush(dcChan, dc, shortHash(ss.claim.sha256), "datachannel")
	})
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		j := c.ToJSON()
		m.emit(Signal{
			Op: OpIce, To: []string{ss.claim.fetcher}, Handle: ss.claim.handle,
			SHA256: ss.claim.sha256, Ice: iceFromInit(j), SeenOn: ss.claim.seenOn,
		})
	})

	offer := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sig.SDP}
	if err := pc.SetRemoteDescription(offer); err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	ss.remoteReady.Store(true)
	m.drainServerCandidates(ss) // trickle that beat the SDP: now they count

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	m.emit(Signal{
		Op: OpAnswer, To: []string{ss.claim.fetcher}, Handle: ss.claim.handle,
		SHA256: ss.claim.sha256, SDP: answer.SDP, SeenOn: ss.claim.seenOn,
	})

	var dc *webrtc.DataChannel
	select {
	case dc = <-dcChan:
	case <-ctx.Done():
		m.emitEnd(ss.claim, EndFailed)
		return
	}

	if err := m.streamBlob(ctx, ss, dc, fs); err != nil {
		log.Printf("rtc: served %s: %v", shortHash(ss.claim.sha256), err)
		sendFrame(dc, EncodeErr(err.Error()))
		m.emitEnd(ss.claim, EndFailed)
	}
}

// streamBlob is the post-OPEN server body: re-verify possession, OK,
// stream DATA under backpressure, END. Any error ends the attempt with
// ERR; the fetcher's hash gate is the peer's own defence if we lie.
func (m *Manager) streamBlob(ctx context.Context, ss *serveSession, dc *webrtc.DataChannel, fs *frameSource) error {
	var open Frame
	if err := fs.next(ctx, &open, 5*time.Second); err != nil {
		return err
	}
	if open.Type != FrameOpen || open.SHA256 != ss.claim.sha256 {
		return ErrUnknownFrame // OPEN expected first, naming the claimed blob — anything else is a protocol violation
	}

	// Re-check possession: the who-has→OPEN window can outlive a cache
	// eviction (NIP server step 3), and a stale claim must fail loudly
	// rather than stream nothing.
	rc, size, err := m.opener(ctx, ss.claim.sha256)
	if err != nil {
		return err
	}
	defer rc.Close()

	if !sendFrame(dc, EncodeOK(size)) {
		return errChannelClosed
	}
	buf := make([]byte, m.cfg.ChunkSize)
	for {
		n, rerr := rc.Read(buf)
		if n > 0 {
			for buffered(dc) > backpressureHighWater {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case s := <-ss.end:
					return errEnded(s.Reason)
				case <-time.After(20 * time.Millisecond):
				}
			}
			if !sendFrame(dc, EncodeData(buf[:n])) {
				return errChannelClosed
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if !sendFrame(dc, EncodeEnd(ss.claim.sha256)) {
		return errChannelClosed
	}
	// Stay until the fetcher closes it out (end done) or ServeTTL wins —
	// closing the pc right after END would race the last DATA flush.
	select {
	case s := <-ss.end:
		if s.Reason != EndDone {
			return errEnded(s.Reason)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) emitEnd(c serveClaim, reason string) {
	m.emit(Signal{
		Op: OpEnd, To: []string{c.fetcher}, Handle: c.handle,
		SHA256: c.sha256, Reason: reason, SeenOn: c.seenOn,
	})
}

func (m *Manager) closeSession(ss *serveSession) {
	m.mu.Lock()
	if cur, ok := m.sessions[ss.claim.handle]; ok && cur == ss {
		delete(m.sessions, ss.claim.handle)
	}
	m.mu.Unlock()
	select {
	case <-ss.closed:
	default:
		close(ss.closed)
		if ss.pc != nil {
			_ = ss.pc.Close()
		}
	}
}

// serveClaim is an accepted who-has awaiting choose; serveSession is the
// same claim promoted by choose into a live pion session.
type serveClaim struct {
	handle  string // fetcher-minted correlation handle
	fetcher string
	sha256  string
	cid     string
	size    int64
	seenOn  []string
}

type serveSession struct {
	claim serveClaim
	offer chan Signal
	cands chan Signal
	end   chan Signal

	remoteReady atomic.Bool // SetRemoteDescription done: queued candidates may flow
	pc          *webrtc.PeerConnection
	closed      chan struct{}
}

// drainServerCandidates feeds the ICE events that arrived before the SDP
// did — silently dropped by pion if added that early (ticket 01), so
// they waited in the channel and flow now, in order.
func (m *Manager) drainServerCandidates(ss *serveSession) {
	for {
		select {
		case s := <-ss.cands:
			if s.Ice != nil && ss.pc != nil {
				_ = ss.pc.AddICECandidate(iceToInit(*s.Ice))
			}
		default:
			return
		}
	}
}

// frameSource is a channel-of-Frames with sticky error: the pump that
// notices a decode failure records it so the reader stops with that
// cause rather than a timeout.
type frameSource struct {
	ch      chan Frame
	mu      sync.Mutex
	failErr error
}

func (fs *frameSource) fail(err error) {
	fs.mu.Lock()
	if fs.failErr == nil {
		fs.failErr = err
	}
	fs.mu.Unlock()
	select {
	case fs.ch <- Frame{Type: FrameErr, Reason: err.Error()}:
	default:
	}
}

func (fs *frameSource) next(ctx context.Context, out *Frame, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case f := <-fs.ch:
		*out = f
		if f.Type == FrameErr {
			return errEnded(f.Reason)
		}
		return nil
	case <-timer.C:
		return context.DeadlineExceeded
	case <-ctx.Done():
		return ctx.Err()
	}
}

// helpers ------------------------------------------------------------

func tryPush[T any](ch chan T, v T, handle, what string) {
	select {
	case ch <- v:
	default:
		log.Printf("rtc: dropping %s for handle %s: buffer full", what, handle)
	}
}

func sendFrame(dc *webrtc.DataChannel, f []byte) bool {
	return dc.Send(f) == nil
}

var errChannelClosed = errEnded("data channel closed")

type endedError struct{ reason string }

func (e endedError) Error() string { return "rtc: transfer ended: " + e.reason }

func errEnded(reason string) error { return endedError{reason: reason} }

func shortHash(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func newHandle() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("rtc: rand.Read: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// configuration is shared by both engine files: the ICE server list is
// the same shape everywhere; what differs is the engine behind it.
func configuration(cfg Config) webrtc.Configuration {
	var servers []webrtc.ICEServer
	if len(cfg.IceServers) > 0 {
		servers = append(servers, webrtc.ICEServer{URLs: cfg.IceServers})
	}
	return webrtc.Configuration{ICEServers: servers}
}

func iceFromInit(i webrtc.ICECandidateInit) *IceCandidate {
	return &IceCandidate{Candidate: i.Candidate, SDPMid: i.SDPMid, SDPMLineIndex: i.SDPMLineIndex}
}

func iceToInit(c IceCandidate) webrtc.ICECandidateInit {
	return webrtc.ICECandidateInit{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
}
