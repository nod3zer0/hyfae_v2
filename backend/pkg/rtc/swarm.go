package rtc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/chunking"
)

// swarmRoute belongs to one selected have. Unlike the legacy winner field,
// several routes may legitimately steer one fetchSession.
type swarmRoute struct {
	claim  Signal
	answer chan Signal
	cands  chan Signal
	frames chan Frame
	opened chan struct{}
	pc     *webrtc.PeerConnection
	dc     *webrtc.DataChannel

	// pending holds CHUNK frames that arrived out of order (late replies
	// to timed-out earlier requests) keyed by piece index, so a retry
	// picks them up instead of treating the peer as broken (BUG 5).
	pendingMu sync.Mutex
	pending   map[int]Frame
	// consecutiveFails counts the route's failed chunk round trips since
	// its last success (BUG 4): transient blips retry in place, the
	// route is abandoned only after the cap.
	consecutiveFails int
}

// takePending returns a stashed CHUNK for the piece, if one arrived
// while this route was serving another piece.
func (r *swarmRoute) takePending(piece chunking.Piece) (Frame, bool) {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	fr, ok := r.pending[piece.Index]
	if ok {
		delete(r.pending, piece.Index)
	}
	return fr, ok
}

// stashPending parks an out-of-order CHUNK for later pickup. Cap: the
// frames channel already bounds in-flight volume; the stash holds at
// most the same.
func (r *swarmRoute) stashPending(fr Frame) {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	if r.pending == nil {
		r.pending = make(map[int]Frame)
	}
	if len(r.pending) < 64 {
		r.pending[fr.Piece.Index] = fr
	}
}

func newSwarmRoute(claim Signal) *swarmRoute {
	return &swarmRoute{claim: claim, answer: make(chan Signal, 1), cands: make(chan Signal, 64),
		frames: make(chan Frame, 128), opened: make(chan struct{}, 1), pending: make(map[int]Frame)}
}

// candidateDesc renders one ICE candidate for the log: the fields that
// answer "why did this pair fail" - address, port, transport and typ
// (host / srflx / relay) - parsed from the SDP candidate line. Anything
// that does not split that way logs verbatim rather than guessed.
func candidateDesc(c webrtc.ICECandidateInit) string {
	fields := strings.Fields(c.Candidate)
	if len(fields) >= 8 && strings.HasPrefix(fields[0], "candidate:") {
		return fmt.Sprintf("%s:%s typ=%s", fields[4], fields[5], fields[8])
	}
	if c.Candidate == "" {
		return "(gathering-complete)"
	}
	return c.Candidate
}

// derefMid renders an optional SDP mid for the same log line.
func derefMid(mid *string) string {
	if mid == nil || *mid == "" {
		return "-"
	}
	return *mid
}

// fetchSwarm collects a bounded responder set, then connects the selected
// peers. Without a valid manifest it deliberately selects one connection and
// speaks the original whole-file dialect on that same fetch attempt.
func (m *Manager) fetchSwarm(ctx context.Context, sha256sum, rootCID string, candidates []string) (string, error) {
	h := newHandle()
	fs := &fetchSession{haves: make(chan Signal, 32), swarm: true}
	m.mu.Lock()
	m.fetches[h] = fs
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.fetches, h); m.mu.Unlock() }()

	ask := func() { m.emit(Signal{Op: OpWhoHas, To: candidates, Handle: h, SHA256: sha256sum, CID: rootCID}) }
	ask()
	claims := make([]Signal, 0, m.cfg.MaxSources)
	seen := map[string]bool{}
	var first Signal
	half := time.NewTimer(m.cfg.WhoHasWait / 2)
	defer half.Stop()
	full := time.NewTimer(m.cfg.WhoHasWait)
	defer full.Stop()
	var collect <-chan time.Time
	var collectTimer *time.Timer
	defer func() {
		if collectTimer != nil {
			collectTimer.Stop()
		}
	}()
collect:
	for len(claims) < m.cfg.MaxSources {
		select {
		case s := <-fs.haves:
			if seen[s.From] {
				continue
			}
			seen[s.From] = true
			if len(claims) == 0 {
				first = s
				collectTimer = time.NewTimer(m.cfg.SwarmWait)
				collect = collectTimer.C
			}
			claims = append(claims, s)
		case <-collect:
			break collect
		case <-half.C:
			ask()
		case <-full.C:
			return "", fmt.Errorf("%w: %s", ErrNoResponder, shortHash(sha256sum))
		case <-ctx.Done():
			return "", mapCtx(ctx, "rtc: waiting for who-has answers")
		}
	}
	if len(claims) == 0 {
		return "", ErrNoResponder
	}

	manifest, ok := compatibleManifest(claims, sha256sum, rootCID)
	if !ok {
		path, err := m.fetchCompatible(ctx, fs, first, h, sha256sum, rootCID)
		if err != nil {
			m.emitEndTo(first, h, sha256sum, EndFailed)
			return "", err
		}
		m.emitEndTo(first, h, sha256sum, EndDone)
		return path, nil
	}
	manifest = chunking.Manifest{Root: rootCID, SHA256: sha256sum, Size: manifest.Size, Pieces: manifest.Pieces}
	if err := m.cfg.ChunkStore.SaveManifest(ctx, manifest); err != nil {
		return "", err
	}

	var valid []Signal
	for _, claim := range claims {
		if sameManifest(claim, manifest) {
			valid = append(valid, claim)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out, err := blobfile.CreateTemp("", "hyfae-rtc-swarm-*")
	if err != nil {
		return "", err
	}
	path := out.Name()
	var writeMu sync.Mutex
	var connected sync.WaitGroup
	var wg sync.WaitGroup
	dispatch := make(chan struct{})
	tasks := newSwarmTasks(manifest, valid, m.cfg.FetchPosition, m.cfg.SwarmLookAhead)
	for _, claim := range valid {
		claim := claim
		wg.Add(1)
		connected.Add(1)
		go func() {
			defer wg.Done()
			route, err := m.openSwarmRoute(ctx, fs, claim, h, sha256sum, rootCID)
			connected.Done()
			if err != nil {
				log.Printf("rtc: swarm peer %s: %v", shortHash(claim.From), err)
				m.emitEndTo(claim, h, sha256sum, EndFailed)
				return
			}
			defer route.pc.Close()
			select {
			case <-dispatch:
				m.serveSwarmRequests(ctx, route, manifest, out, &writeMu, tasks)
			case <-ctx.Done():
			}
		}()
	}
	// Bring up all selected routes before competing for pieces — BOUNDED
	// (BUG 3): a route whose ICE/DTLS never completes used to pin this
	// barrier for the whole FetchCap while healthy routes sat idle. The
	// grace window bounds route bring-up; when it expires the healthy
	// routes proceed, and a late opener still joins (a closed dispatch
	// channel receives immediately).
	grace := time.NewTimer(m.cfg.connectGrace())
	defer grace.Stop()
	connectedDone := make(chan struct{})
	go func() {
		connected.Wait()
		close(connectedDone)
	}()
	select {
	case <-connectedDone:
	case <-grace.C:
		log.Printf("rtc: swarm connect grace expired; proceeding without the routes still opening\n")
	}
	close(dispatch)
	wg.Wait()
	// A source that ended cleanly after the last task emits done; a failed one
	// has already emitted failed. No connection outlives this wait.
	for _, claim := range valid {
		m.emitEndTo(claim, h, sha256sum, EndDone)
	}
	if err := ctx.Err(); err != nil {
		out.Close()
		blobfile.Remove(path)
		// The terminal wrap keeps the failure classifier honest: a
		// deadline reached AFTER chunks moved is a transfer-phase fact,
		// one the dedupe-in swarm flow reports once.
		return "", fmt.Errorf("rtc: swarm ended: %w (%s)", err, "fetch budget expired after chunk phase")
	}
	if !tasks.done() {
		out.Close()
		blobfile.Remove(path)
		return "", errors.New("rtc: swarm ended before all chunks were verified")
	}

	writeMu.Lock()
	defer writeMu.Unlock()
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		out.Close()
		blobfile.Remove(path)
		return "", err
	}
	hasher := sha256.New()
	n, err := io.Copy(hasher, out)
	if err != nil {
		out.Close()
		blobfile.Remove(path)
		return "", err
	}
	if err := out.Close(); err != nil {
		blobfile.Remove(path)
		return "", err
	}
	if n != manifest.Size || hex.EncodeToString(hasher.Sum(nil)) != sha256sum {
		blobfile.Remove(path)
		return "", errors.New("rtc: swarm could not reassemble and verify every requested leaf")
	}
	for _, claim := range valid {
		m.recordFetched(claim, -1)
	}
	return path, nil
}

func compatibleManifest(claims []Signal, sha, root string) (chunking.Manifest, bool) {
	for _, claim := range claims {
		if claim.CID != root || claim.Size <= 0 || claim.Size > maxFetchBytes ||
			len(claim.Chunks) == 0 || len(claim.Chunks) > chunking.MaxPieces {
			continue
		}
		var offset int64
		valid := true
		for i, p := range claim.Chunks {
			if p.Index != i || p.Offset != offset || p.Size <= 0 || p.CID == "" {
				valid = false
				break
			}
			offset += p.Size
		}
		if valid && offset == claim.Size {
			return chunking.Manifest{Root: root, SHA256: sha, Size: claim.Size, Pieces: claim.Chunks}, true
		}
	}
	return chunking.Manifest{}, false
}

func sameManifest(claim Signal, manifest chunking.Manifest) bool {
	if claim.Size != manifest.Size || len(claim.Chunks) != len(manifest.Pieces) {
		return false
	}
	for i, piece := range manifest.Pieces {
		if claim.Chunks[i] != piece {
			return false
		}
	}
	return true
}

func (m *Manager) fetchCompatible(ctx context.Context, fs *fetchSession, claim Signal, handle, sha, root string) (string, error) {
	route, err := m.openPeer(ctx, fs, claim, handle, sha, root, false)
	if err != nil {
		return "", err
	}
	defer route.pc.Close()
	path, err := m.drainFrames(ctx, route.frames, sha)
	if err == nil {
		m.recordFetched(claim, claim.Size)
	}
	return path, err
}

func (m *Manager) openSwarmRoute(ctx context.Context, fs *fetchSession, claim Signal, handle, sha, root string) (*swarmRoute, error) {
	return m.openPeer(ctx, fs, claim, handle, sha, root, true)
}

// openPeer establishes one selected connection. All per-peer signaling and
// frames stay in that route instead of sharing the legacy winner channels.
func (m *Manager) openPeer(ctx context.Context, fs *fetchSession, claim Signal, handle, sha, root string, swarm bool) (*swarmRoute, error) {
	route := newSwarmRoute(claim)
	fs.routes.Store(claim.From, route)
	// step marks: the browser tier's failures surface as pion-recovered
	// js errors whose phase classifier cannot place them (ticket 10) —
	// these markers name the last milestone the fetcher reached.
	const step = "media: fetcher step %s handle=%s from=%s\n"
	log.Printf(step, "pc-new", shortHash(handle), shortID(claim.From))
	pc, err := newPeerConnection(m.cfg)
	if err != nil {
		return nil, err
	}
	pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
		log.Printf("rtc: fetcher ice state %s handle=%s from=%s\n", state.String(), shortHash(handle), shortHash(claim.From))
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("rtc: fetcher peer state %s handle=%s from=%s\n", state.String(), shortHash(handle), shortHash(claim.From))
	})
	route.pc = pc
	defer func() {
		if err != nil {
			pc.Close()
		}
	}()
	dc, err := pc.CreateDataChannel(channelLabel, nil)
	if err != nil {
		return nil, err
	}
	log.Printf(step, "dc-created", shortHash(handle), shortID(claim.From))
	route.dc = dc
	dc.OnOpen(func() {
		select {
		case route.opened <- struct{}{}:
		default:
		}
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		if msg.IsString {
			return
		}
		f, derr := DecodeFrame(msg.Data)
		if derr != nil {
			f = Frame{Type: FrameErr, Reason: derr.Error()}
		}
		tryPush(route.frames, f, handle, "chunk frame")
	})
	batch := newIceBatcher(handle, sha, []string{claim.From}, claim.SeenOn, m.emit)
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			log.Printf("rtc: fetcher ice gathering complete handle=%s\n", shortHash(handle))
			batch.flush()
			return
		}
		j := c.ToJSON()
		log.Printf("rtc: fetcher ice gathered %s mid=%s handle=%s\n", candidateDesc(j), derefMid(j.SDPMid), shortHash(handle))
		batch.add(*iceFromInit(j))
	})
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, err
	}
	log.Printf(step, "offer-created", shortHash(handle), shortID(claim.From))
	if err = pc.SetLocalDescription(offer); err != nil {
		return nil, err
	}
	log.Printf(step, "local-set", shortHash(handle), shortID(claim.From))
	m.emit(Signal{Op: OpChoose, To: []string{claim.From}, Handle: handle, SHA256: sha, CID: root, SeenOn: claim.SeenOn})
	offer.SDP = finalizeSDP(pc, batch, offer)
	log.Printf(step, "offer-gathered", shortHash(handle), shortID(claim.From))
	m.emit(Signal{Op: OpOffer, To: []string{claim.From}, Handle: handle, SHA256: sha, CID: root, SDP: offer.SDP, SeenOn: claim.SeenOn})
	log.Printf(step, "offer-sent", shortHash(handle), shortID(claim.From))
	var answer Signal
	select {
	case answer = <-route.answer:
	case fr := <-route.frames:
		if fr.Type == FrameErr {
			return nil, errors.New(fr.Reason)
		}
	case <-ctx.Done():
		return nil, mapCtx(ctx, "rtc: waiting for answer")
	}
	if err = pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer.SDP}); err != nil {
		return nil, err
	}
	log.Printf(step, "remote-set", shortHash(handle), shortID(claim.From))
	go func() {
		for {
			select {
			case s := <-route.cands:
				for _, ice := range s.Ices {
					log.Printf("rtc: fetcher ice received %s handle=%s from=%s\n", candidateDesc(webrtc.ICECandidateInit{Candidate: ice.Candidate, SDPMid: ice.SDPMid}), shortHash(handle), shortHash(claim.From))
					_ = pc.AddICECandidate(iceToInit(ice))
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	select {
	case <-route.opened:
	case <-ctx.Done():
		// The data channel never opened: SDP completed but DTLS/ICE did
		// not reach a working pair. Phase-ice, not phase-transfer — the
		// failure classifier keys on this wording (the misclassification
		// logged a 23 s signaling-complete stall as "transfer").
		return nil, mapCtx(ctx, "rtc: waiting for data channel")
	}
	open := EncodeOpen(sha, root)
	if swarm {
		open = EncodeSwarmOpen(sha, root)
	}
	if err = dc.Send(open); err != nil {
		return nil, err
	}
	log.Printf(step, "open-frame-sent", shortHash(handle), shortID(claim.From))
	return route, nil
}

// serveSwarmRequests takes tasks off the shared queue and serves them
// over one route. Transient failures (first-byte cap, single ERR,
// verification miss) RETRY in place — bounded, BUG 4: the route used to
// die on its first error while the server kept the session open, one
// bad chunk orphaned every remaining piece. The route is abandoned only
// after maxRouteFails consecutive failures or on a hard transport
// error; the task goes back to the shared queue either way.
func (m *Manager) serveSwarmRequests(ctx context.Context, route *swarmRoute, manifest chunking.Manifest, out *blobfile.File, writeMu *sync.Mutex, tasks *swarmTasks) {
	const maxConsecutiveRouteFails = 4
	fails := 0
	for {
		i, ok := tasks.next(ctx)
		if !ok {
			return
		}
		piece := manifest.Pieces[i]
		var fr Frame
		var err error
		// Bounded same-piece retry: a transient blip (cap timeout, one
		// ERR) asks again before the task is handed back to the queue.
		for attempt := 0; attempt < 2; attempt++ {
			if attempt > 0 {
				log.Printf("rtc: chunk %d from %s retrying (attempt %d): %v", i, shortHash(route.claim.From), attempt, err)
			}
			fr, err = m.requestChunk(ctx, route, piece)
			if err == nil && fr.Type == FrameChunk && fr.Piece.Index == piece.Index {
				err = chunking.VerifyPiece(piece, fr.Data)
			} else if err == nil {
				if fr.Type == FrameErr {
					err = errors.New(fr.Reason)
				} else {
					err = errors.New("rtc: peer returned the wrong chunk metadata")
				}
			}
			if err == nil {
				break
			}
		}
		if err == nil {
			writeMu.Lock()
			_, err = out.Seek(piece.Offset, io.SeekStart)
			if err == nil {
				_, err = out.Write(fr.Data)
			}
			writeMu.Unlock()
		}
		if err == nil {
			// Durability precedes the possession claim: another peer can read the
			// verified leaf even though the enclosing Fetch has not completed.
			err = m.cfg.ChunkStore.PutChunk(ctx, piece, fr.Data)
		}
		if err != nil {
			fails++
			tasks.retry(i)
			log.Printf("rtc: chunk %d from %s failed: %v", i, shortHash(route.claim.From), err)
			if fails >= maxConsecutiveRouteFails {
				log.Printf("rtc: route from %s abandoned after %d consecutive failures\n", shortHash(route.claim.From), fails)
				return
			}
			continue
		}
		fails = 0
		if tasks.complete(i) && m.cfg.OnPieceVerified != nil {
			m.cfg.OnPieceVerified(manifest.Root, piece)
		}
	}
}

func (m *Manager) requestChunk(ctx context.Context, route *swarmRoute, piece chunking.Piece) (Frame, error) {
	if route.dc == nil {
		return Frame{}, errors.New("rtc: no chunk data channel")
	}
	if err := route.dc.Send(EncodeRequest(piece)); err != nil {
		return Frame{}, err
	}
	timer := time.NewTimer(m.cfg.FirstByteCap)
	defer timer.Stop()
	for {
		select {
		case fr := <-route.frames:
			return fr, nil
		case <-timer.C:
			return Frame{}, fmt.Errorf("rtc: chunk %d exceeded first-byte cap", piece.Index)
		case <-ctx.Done():
			return Frame{}, ctx.Err()
		}
	}
}
