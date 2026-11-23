package rtc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// maxFetchBytes is the fetch-side absolute ceiling: no server may name a
// bigger size in OK, and no transfer may write past it — the size a
// fetcher asked for is a request, not a permission to fill the temp dir.
const maxFetchBytes = 256 << 20

// fetchSession is the fetcher's per-handle state. Ingest drops signals
// into its channels; the Fetch goroutine is the only consumer, which is
// what keeps this whole half single-threaded below the channel edges.
type fetchSession struct {
	haves  chan Signal
	answer chan Signal
	cands  chan Signal // buffered: ICE that beats the answer queues here, per ticket 01
	frames chan Frame
	opened chan struct{}

	// winner is the chosen server's pubkey, stored before the choose goes
	// out; from that moment only the winner's signals may steer the
	// session (a handle names a session, not a peer — every candidate
	// learned it from the same who-has).
	winner atomic.Pointer[string]
	swarm  bool
	routes sync.Map // peer pubkey -> *swarmRoute; only manifest fetches
}

type swarmTasks struct {
	mu        sync.Mutex
	pending   []int
	verified  int
	completed []bool
	position  int
	lookAhead int
	supply    []int
	wake      chan struct{}
}

func newSwarmTasks(manifest chunking.Manifest, claims []Signal, position int64, lookAhead int) *swarmTasks {
	t := &swarmTasks{
		pending: make([]int, len(manifest.Pieces)), completed: make([]bool, len(manifest.Pieces)),
		lookAhead: lookAhead, supply: make([]int, len(manifest.Pieces)), wake: make(chan struct{}, 1),
	}
	for i := range t.pending {
		t.pending[i] = i
		for _, claim := range claims {
			if claim.Chunks[i].CID == manifest.Pieces[i].CID {
				t.supply[i]++
			}
		}
	}
	for i, piece := range manifest.Pieces {
		if piece.Offset <= position {
			t.position = i
		}
	}
	if position >= manifest.Size {
		t.position = len(manifest.Pieces) - 1
	}
	return t
}

func (t *swarmTasks) signal() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

func (t *swarmTasks) next(ctx context.Context) (int, bool) {
	for {
		t.mu.Lock()
		if t.verified == len(t.completed) {
			t.mu.Unlock()
			return 0, false
		}
		if len(t.pending) > 0 {
			best, bestScore := 0, 0
			for k, i := range t.pending {
				score := t.supply[i]
				if i >= t.position && i < t.position+t.lookAhead {
					score = -1
				}
				if k == 0 || score < bestScore {
					best, bestScore = k, score
				}
				if score < 0 {
					break
				}
			}
			i := t.pending[best]
			t.pending = append(t.pending[:best], t.pending[best+1:]...)
			t.mu.Unlock()
			return i, true
		}
		t.mu.Unlock()
		select {
		case <-t.wake:
		case <-ctx.Done():
			return 0, false
		}
	}
}
func (t *swarmTasks) retry(i int) {
	t.mu.Lock()
	t.pending = append([]int{i}, t.pending...)
	t.mu.Unlock()
	t.signal()
}
func (t *swarmTasks) complete(i int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.completed[i] {
		return false
	}
	t.completed[i] = true
	t.verified++
	t.signal()
	return true
}
func (t *swarmTasks) done() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.verified == len(t.completed)
}

// stepFmt is the whole-file fetch's milestone marker (the swarm path's
// openPeer carries its own): the browser tier's failures surface as
// pion-recovered js errors the phase classifier cannot place — these
// name the last milestone reached.
const stepFmt = "media: fetcher step %s handle=%s from=%s\n"

// ErrNoResponder marks a who-has window that closed with no have from any
// candidate — a source decline, not an error the app shows: the ladder
// walks on to HTTP exactly as it does when this tier is absent.
var ErrNoResponder = errors.New("rtc: no responder for who-has")

// Fetch runs the requester half of the handshake for one blob and
// returns a temp path whose bytes hash to sha256 — verified here
// (transport-internal belt two) and again by the caller's ladder gate
// (the acceptance gate that matters, ADR 0038). candidates are the
// peer pubkeys to ask, best-first (the ranking policy — browser-only
// peers first, ygg-capable last — lives in the caller that built the
// list; the Manager just asks them).
//
// Every failure path returns an error after telling the peer so
// (end{failed|cancelled}) and unlinking the partial file; the caller
// treats all of them as "this source declined".
func (m *Manager) Fetch(ctx context.Context, sha256sum, cid string, candidates []string) (string, error) {
	if len(candidates) == 0 {
		return "", errors.New("rtc: fetch with no candidates")
	}
	ctx, cancel := context.WithTimeout(ctx, m.cfg.FetchCap)
	defer cancel()
	if m.cfg.ChunkStore != nil && cid != "" {
		return m.fetchSwarm(ctx, sha256sum, cid, candidates)
	}

	h := newHandle()
	fs := &fetchSession{
		haves:  make(chan Signal, 8),
		answer: make(chan Signal, 1),
		cands:  make(chan Signal, 64),
		frames: make(chan Frame, 128),
		opened: make(chan struct{}, 1),
	}
	m.mu.Lock()
	m.fetches[h] = fs
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.fetches, h)
		m.mu.Unlock()
	}()

	// ask: who-has to the candidate set, once now and once at the halfway
	// mark of the window — ephemeral fan-out mutes when no listener is
	// attached, so silence means "not now", never "nobody has it" (NIP).
	ask := func() {
		m.emit(Signal{Op: OpWhoHas, To: candidates, Handle: h, SHA256: sha256sum, CID: cid})
	}
	ask()

	var winner Signal
	half := time.NewTimer(m.cfg.WhoHasWait / 2)
	defer half.Stop()
	full := time.NewTimer(m.cfg.WhoHasWait)
	defer full.Stop()
collect:
	for {
		select {
		case s := <-fs.haves:
			winner = s
			break collect
		case <-half.C:
			ask()
		case <-full.C:
			// No one claimed in the window. Tell every candidate the fetch
			// is over; otherwise a holder that claimed during a late
			// delivery keeps its serve slot warm until ServeTTL, and the
			// user's next retry reads "peer serve load full" even though
			// the previous fetch never chose it. One signal per recipient:
			// the wire requires exactly one named recipient (live
			// 2026-11-22: a two-candidate end was dropped unsigned at the
			// network layer, leaking every holder's claim).
			for _, c := range candidates {
				m.emit(Signal{
					Op: OpEnd, To: []string{c},
					Handle: h, SHA256: sha256sum, Reason: EndFailed,
				})
			}
			return "", fmt.Errorf("%w: %s", ErrNoResponder, shortHash(sha256sum))
		case <-ctx.Done():
			for _, c := range candidates {
				m.emit(Signal{
					Op: OpEnd, To: []string{c},
					Handle: h, SHA256: sha256sum, Reason: endReasonForCtx(ctx),
				})
			}
			return "", ctx.Err()
		}
	}

	// Record the winner BEFORE the choose goes out: from that instant the
	// winner is the only peer whose answer/ice/end may steer this session
	// (Ingest enforces it), so a candidate we never chose cannot abort or
	// hijack it with a junk signal.
	w := winner.From
	fs.winner.Store(&w)

	// Choose the first claimant (the NIP's "first, or best" — best-first
	// is the candidate list's job, arrival order is ours). The others get
	// end{cancelled} as they arrive below and after (Ingest cancels late
	// claimants on arrival); claims nobody ever chose age out on their own
	// ServeTTL via pruneClaimsLocked, so nothing needs a broadcast here.
	m.emit(Signal{Op: OpChoose, To: []string{winner.From}, Handle: h, SHA256: sha256sum, CID: cid, SeenOn: winner.SeenOn})
drain:
	for {
		select {
		case s := <-fs.haves:
			if s.From != winner.From {
				m.emit(Signal{Op: OpEnd, To: []string{s.From}, Handle: h, SHA256: sha256sum, Reason: EndCancelled, SeenOn: s.SeenOn})
			}
		default:
			break drain
		}
	}

	// The fetcher always offers (glare-free, WebTorrent convention): pc,
	// channel, offer, trickle — in that order, with the channel created
	// BEFORE the offer so its m-line is in the SDP.
	log.Printf(stepFmt, "pc-new", shortHash(h), shortID(winner.From))
	pc, err := newPeerConnection(m.cfg)
	if err != nil {
		pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
			log.Printf("rtc: fetcher ice state %s handle=%s\n", state.String(), shortHash(h))
		})
		pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
			log.Printf("rtc: fetcher peer state %s handle=%s\n", state.String(), shortHash(h))
		})
		m.emit(Signal{Op: OpEnd, To: []string{winner.From}, Handle: h, SHA256: sha256sum, Reason: EndFailed, SeenOn: winner.SeenOn})
		return "", err
	}
	defer pc.Close()

	dc, err := pc.CreateDataChannel(channelLabel, nil)
	if err != nil {
		m.emitEndTo(winner, h, sha256sum, EndFailed)
		return "", err
	}
	dc.OnOpen(func() {
		select {
		case fs.opened <- struct{}{}:
		default:
		}
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		if msg.IsString {
			return
		}
		f, derr := DecodeFrame(msg.Data)
		if derr != nil {
			// A frame we cannot parse is the same class of event as an
			// ERR: this attempt is over, the ladder decides the rest.
			f = Frame{Type: FrameErr, Reason: derr.Error()}
		}
		tryPush(fs.frames, f, h, "frame")
	})
	batch := newIceBatcher(h, sha256sum, []string{winner.From}, winner.SeenOn, m.emit)
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil { // gathering-complete sentinel
			batch.flush()
			return
		}
		batch.add(*iceFromInit(c.ToJSON()))
	})

	log.Printf(stepFmt, "offer-created", shortHash(h), shortID(winner.From))
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		m.emitEndTo(winner, h, sha256sum, EndFailed)
		return "", err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		m.emitEndTo(winner, h, sha256sum, EndFailed)
		return "", err
	}
	log.Printf(stepFmt, "local-set", shortHash(h), shortID(winner.From))
	log.Printf(stepFmt, "sdp-finalized", shortHash(h), shortID(winner.From))
	offer.SDP = finalizeSDP(pc, batch, offer)
	m.emit(Signal{Op: OpOffer, To: []string{winner.From}, Handle: h, SHA256: sha256sum, CID: cid, SDP: offer.SDP, SeenOn: winner.SeenOn})

	// The answer completes the SDP pair; only now do the winner's queued
	// candidates mean anything to pion (AddICECandidate before this drops
	// them silently — the ticket-01 trickle lesson, handled by the queue
	// above and this goroutine's start point).
	var answerSig Signal
	select {
	case answerSig = <-fs.answer:
	case fr := <-fs.frames:
		// The server can only answer after choosing to serve us; if it
		// instead ended the session (end{failed} folds into an ERR
		// frame), fail now rather than wait out the cap wondering.
		if fr.Type == FrameErr {
			m.emitEndTo(winner, h, sha256sum, EndFailed)
			return "", fmt.Errorf("rtc: server ended before answering: %s", fr.Reason)
		}
	case <-ctx.Done():
		m.emitEndTo(winner, h, sha256sum, endReasonForCtx(ctx))
		return "", mapCtx(ctx, "rtc: waiting for answer")
	}
	log.Printf(stepFmt, "answer-received", shortHash(h), shortID(winner.From))
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answerSig.SDP}); err != nil {
		m.emitEndTo(winner, h, sha256sum, EndFailed)
		return "", fmt.Errorf("rtc: set answer: %w", err)
	}
	log.Printf(stepFmt, "remote-set", shortHash(h), shortID(winner.From))
	go func() {
		for {
			select {
			case s := <-fs.cands:
				for _, ice := range s.Ices {
					log.Printf("rtc: fetcher ice received %s handle=%s from=%s\n", candidateDesc(webrtc.ICECandidateInit{Candidate: ice.Candidate, SDPMid: ice.SDPMid}), shortHash(h), shortHash(winner.From))
					if err := pc.AddICECandidate(iceToInit(ice)); err != nil {
						log.Printf("rtc: handle %s add candidate: %v", shortHash(h), err)
					}
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	select {
	case <-fs.opened:
	case <-ctx.Done():
		m.emitEndTo(winner, h, sha256sum, endReasonForCtx(ctx))
		return "", mapCtx(ctx, "rtc: waiting for data channel")
	}
	if err := dc.Send(EncodeOpen(sha256sum, cid)); err != nil {
		m.emitEndTo(winner, h, sha256sum, EndFailed)
		return "", err
	}

	path, err := m.drainTransfer(ctx, fs, sha256sum)
	if err != nil {
		_ = blobfile.Remove(path)
		m.emitEndTo(winner, h, sha256sum, EndFailed)
		return "", err
	}
	m.emit(Signal{Op: OpEnd, To: []string{winner.From}, Handle: h, SHA256: sha256sum, Reason: EndDone, SeenOn: winner.SeenOn})
	return path, nil
}

// drainTransfer consumes frames until END: OK names the expected size,
// DATA appends (and marks the first byte the ticket-01 cap measures —
// ICE-connected meant nothing, this means something), END closes, ERR or
// unknown frame or timeout ends the attempt.
//
// The size discipline is the server's to state and ours to enforce: OK
// must come first, must come once, must be in range, and DATA past the
// promise is refused BEFORE the write — a chosen server cannot put a
// byte more than it promised into our temp dir, let alone restate want
// upward mid-flight.
func (m *Manager) drainTransfer(ctx context.Context, fs *fetchSession, sha256sum string) (string, error) {
	return m.drainFrames(ctx, fs.frames, sha256sum)
}

func (m *Manager) drainFrames(ctx context.Context, frames <-chan Frame, sha256sum string) (string, error) {
	f, err := blobfile.CreateTemp("", "hyfae-rtc-*")
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer f.Close()

	hasher := sha256.New()
	var got, want int64 = 0, -1

	firstByte := time.NewTimer(m.cfg.FirstByteCap)
	defer firstByte.Stop()
	first := true

	for {
		select {
		case fr := <-frames:
			switch fr.Type {
			case FrameOK:
				if want >= 0 {
					return path, errors.New("rtc: second OK frame mid-transfer")
				}
				if fr.Size < 0 || fr.Size > maxFetchBytes {
					return path, fmt.Errorf("rtc: OK size %d out of range", fr.Size)
				}
				want = fr.Size
			case FrameData:
				if want < 0 {
					return path, errors.New("rtc: DATA before OK — server must state the size first")
				}
				if got+int64(len(fr.Data)) > want {
					return path, fmt.Errorf("rtc: oversized: OK promised %d bytes, DATA runs past %d", want, want)
				}
				if first {
					first = false
					if !firstByte.Stop() {
						select {
						case <-firstByte.C:
						default:
						}
					}
				}
				if _, err := f.Write(fr.Data); err != nil {
					return path, err
				}
				hasher.Write(fr.Data)
				got += int64(len(fr.Data))
			case FrameEnd:
				if fr.SHA256 != "" && fr.SHA256 != sha256sum {
					return path, fmt.Errorf("rtc: END names %s, transfer was for %s", shortHash(fr.SHA256), shortHash(sha256sum))
				}
				if want >= 0 && got != want {
					return path, fmt.Errorf("rtc: truncated: OK promised %d bytes, END after %d", want, got)
				}
				if sum := hex.EncodeToString(hasher.Sum(nil)); sum != sha256sum {
					return path, fmt.Errorf("rtc: sha256 mismatch: got %s…, want %s…", shortHash(sum), shortHash(sha256sum))
				}
				if err := f.Close(); err != nil {
					return path, err
				}
				return path, nil
			case FrameErr:
				return path, fmt.Errorf("rtc: server error: %s", fr.Reason)
			default:
				return path, ErrUnknownFrame
			}
		case <-firstByte.C:
			return path, fmt.Errorf("rtc: no data frame within %s of the SDP exchange", m.cfg.FirstByteCap)
		case <-ctx.Done():
			return path, mapCtx(ctx, "rtc: during transfer")
		}
	}
}

func (m *Manager) emitEndTo(to Signal, handle, sha, reason string) {
	m.emit(Signal{Op: OpEnd, To: []string{to.From}, Handle: handle, SHA256: sha, Reason: reason, SeenOn: to.SeenOn})
}

func endReasonForCtx(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.Canceled) {
		return EndCancelled
	}
	return EndFailed
}

func mapCtx(ctx context.Context, what string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w (%s)", err, what)
	}
	return errors.New("rtc: " + what)
}
