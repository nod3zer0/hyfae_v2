package rtc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"math/big"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// channelLabel names the single ordered, reliable data channel every
// transfer rides (NIP: data channel "hyfae-media/1").
const channelLabel = "hyfae-media/1"

// backpressureHighWater parks the DATA pump once this many bytes sit
// un-acked in the SCTP send queue — the same 4 Mi budget the ticket-01
// spike streamed 5 MiB through without stalling or OOMing.
const backpressureHighWater = 4 << 20

// maxTotalServe caps this node's whole serve-side footprint — accepted
// claims plus live sessions, across every fetcher — so one enthusiastic
// corner of the graph cannot stack a dozen pion engines on us while each
// individual peer stays under MaxSessions.
const maxTotalServe = 8

// Manager runs the relay-signaled handshake on both sides: it fetches
// blobs (Fetch) and serves blobs (reacting to who-has through the
// BlobOpener), driving one pion session per handle. It owns no relay
// connection: signals arrive via Ingest, depart via the out channel
// given at construction; the host signs and publishes them, and delivers
// inbound ones only after the relay layer's p-scoping (the Manager has no
// way to second-guess which signals its host should have shown it).
//
// This is the BLOB plane — one session per blob, opened by a who-has
// ladder. Nostr events use the relay want-list protocol instead (ADR 0051).
//
// A Manager is safe for concurrent Ingest; Fetch may run concurrently
// with itself and with serving.
type Manager struct {
	cfg       Config
	emitter              // local pubkey + host's out channel; see emitter's two rules
	opener    BlobOpener // nil ⇒ this node never serves (announce-only posture)
	chunkGate ServeChunks
	// contributionRecorder is the chunk dialect's once-per-session
	// contribution writer (ticket 09: a peer who takes 12 of 40 chunks
	// still helped one fetch). Split from serveRecorder so the chunk
	// dialect's participation rows can book ACTUAL bytes per chunk
	// while the contribution stays once-per-session.
	contributionRecorder func(requester, sha256 string)
	// chunkParticipation is the per-chunk participation writer: the
	// ledger books what actually moved, not what was advertised.
	chunkParticipation func(requester string, bytes int64)
	// serveRecorder is the contribution ledger's blob-plane writer
	// (media-webrtc ticket 09), fired once per served fetch session.
	// Composition-time assignment like the fulfiller's recordServing:
	// set before sessions exist, never mutated mid-run.
	serveRecorder func(requester, sha256 string, bytes int64)
	// observeServing records exact resource decisions for the local operator.
	observeServing func(network.ServeObservation)

	// signalIntake is the per-sender budget for inbound kind-21006
	// signaling events (relays-as-trackers ticket 07): a sender past its
	// per-minute budget has its signals dropped at the door, so a signal
	// flood costs the sender nothing but its own budget. nil-safe at the
	// call site; a nil limiter admits everything, the pre-ticket posture.
	signalIntake *network.IntakeLimiter

	mu         sync.Mutex
	fetches    map[string]*fetchSession        // ours, by handle
	claims     map[string]*serveClaim          // who-has we accepted, by handle
	sessions   map[string]*serveSession        // served transfers, by handle
	claimsSeen map[string]map[string]time.Time // handle -> claimant -> last seen (anti-herd)
}

// New builds a Manager. out is written from many goroutines and must be
// buffered and drained by the host until process exit; a full out drops
// the signal with a log rather than blocking the session — ephemeral
// fan-out already tolerates loss (that is why who-has re-issues), and a
// stalled out channel means the host's wire layer is stalled anyway.
func New(cfg Config, self func() string, opener BlobOpener, out chan<- Signal) *Manager {
	return &Manager{
		cfg:          cfg.withDefaults(),
		emitter:      emitter{self: self, out: out},
		opener:       opener,
		chunkGate:    cfg.ServeChunks,
		fetches:      map[string]*fetchSession{},
		claims:       map[string]*serveClaim{},
		sessions:     map[string]*serveSession{},
		claimsSeen:   map[string]map[string]time.Time{},
		signalIntake: network.NewIntakeLimiter(network.BudgetSignalPerSenderMinute, 1024),
	}
}

// SetServeChunks installs the shared trust/allowance gate. Nil disables new
// chunk claims and denies requests on already-established connections.
func (m *Manager) SetServeChunks(gate ServeChunks) {
	m.mu.Lock()
	m.chunkGate = gate
	m.mu.Unlock()
}

// SetServeRecorder wires the contribution ledger's blob-plane writer
// (media-webrtc ticket 09): fired exactly once per served fetch
// session — when the first verified chunk goes out in the chunk
// dialect, or the whole-file stream completes — with the requesting
// peer and the blob's sha256. A session denied by policy, or one that
// never moves content, fires nothing: a refused or failed transfer is
// not a contribution, same rule the event plane's fulfiller applies.
// Pass nil to stop recording.
func (m *Manager) SetServeRecorder(record func(requester, sha256 string, bytes int64)) {
	m.serveRecorder = record
}

// SetServeObservationRecorder installs the local per-resource activity sink.
func (m *Manager) SetServeObservationRecorder(record func(network.ServeObservation)) {
	m.observeServing = record
}

// recordServed fires the recorder once per session. Both call sites
// run in serveTransfer's goroutine, so the plain flag is race-free;
// the lock is not taken because nothing else reads it.
// recordServed books the whole-file dialect's serve: one completed
// stream, one row, the bytes are the whole payload — correct there,
// where the stream completed or died after delivering everything.
func (m *Manager) recordServed(ss *serveSession) {
	if ss.served {
		return
	}
	ss.served = true
	// The claim's size is the whole served session's payload: one fetch
	// session = one row = one item, and the bytes are what actually sat
	// behind the sha256 (relays-as-trackers ticket 05).
	if m.serveRecorder != nil {
		m.serveRecorder(ss.claim.fetcher, ss.claim.sha256, ss.claim.size)
	}
	if m.observeServing != nil {
		m.observeServing(network.ServeObservation{
			Requester: ss.claim.fetcher,
			Resource:  network.Resource{MediaSHA256: ss.claim.sha256, MediaCID: ss.claim.cid, Bytes: ss.claim.size},
			Class:     network.AskBlob, Direction: "out", Items: 1, Bytes: ss.claim.size,
			RuleID: ss.decision.RuleID, Reason: ss.decision.Reason,
		})
	}
}

// recordChunkServed books the CHUNK dialect's serving: the contribution
// is once-per-session (ticket 09), the participation bytes are per
// delivered chunk with the actual moved size — a session that dies
// after one 16 KiB chunk books 16 KiB, not the whole advertised blob
// (the participation ledger's own invariant: amounts are what actually
// moved). The recorder fires after the frame left the buffer.
// recordFetched records a verified inbound blob and the peer that supplied it.
// A negative byte count means exact per-source attribution is unavailable in a
// multi-source transfer; it is never rendered as zero measured bytes.
func (m *Manager) recordFetched(claim Signal, bytes int64) {
	if m.observeServing == nil {
		return
	}
	m.observeServing(network.ServeObservation{
		Requester: claim.From,
		Resource:  network.Resource{MediaSHA256: claim.SHA256, MediaCID: claim.CID, Bytes: claim.Size},
		Class:     network.AskBlob, Direction: "in", Items: 1, Bytes: bytes,
		Reason: "verified-media-fetch",
	})
}

func (m *Manager) recordChunkServed(ss *serveSession, bytes int64) {
	first := !ss.served
	if m.contributionRecorder != nil && first {
		ss.served = true
		m.contributionRecorder(ss.claim.fetcher, ss.claim.sha256)
	}
	if m.chunkParticipation != nil {
		m.chunkParticipation(ss.claim.fetcher, bytes)
	}
	if m.observeServing != nil {
		items := 0
		if first {
			items = 1
			ss.served = true
		}
		m.observeServing(network.ServeObservation{
			Requester: ss.claim.fetcher,
			Resource:  network.Resource{MediaSHA256: ss.claim.sha256, MediaCID: ss.claim.cid, Bytes: ss.claim.size},
			Class:     network.AskBlob, Direction: "out", Items: items, Bytes: bytes,
			RuleID: ss.decision.RuleID, Reason: ss.decision.Reason,
		})
	}
}

// SetContributionRecorder wires the chunk dialect's once-per-session
// contribution writer.
func (m *Manager) SetContributionRecorder(record func(requester, sha256 string)) {
	m.contributionRecorder = record
}

// SetChunkParticipationRecorder wires the per-chunk participation
// writer (feature-gap: the ledger books what moved).
func (m *Manager) SetChunkParticipationRecorder(record func(requester string, bytes int64)) {
	m.chunkParticipation = record
}

func (m *Manager) allowChunk(request network.ServeRequest) bool {
	m.mu.Lock()
	gate := m.chunkGate
	m.mu.Unlock()
	if gate == nil {
		// No serve policy installed: the "serving gate off" posture, this
		// node answers every peer that asks — the same nil-policy meaning
		// the fulfiller's nil ServePolicy carries. The whole-file opener
		// path shares this: a host without a policy has no policy for the
		// legacy dialect either (relays-as-trackers ticket 07).
		return true
	}
	return gate(request)
}

// emit is emitter's, promoted. SeenOn discipline stays this file's
// business rather than the emitter's: From is always the local identity,
// and the Manager only ever emits responses toward the SeenOn set of the
// request being answered — there is no API to name a destination relays at
// all, so the reflection hole stays structurally shut, as in NIP-HR.

// Ingest feeds one verified inbound signal. It never blocks on session
// work: every branch hands off to a buffered channel or a goroutine.
func (m *Manager) Ingest(s Signal) {
	if s.From != "" && s.From == m.emitter.self() {
		return // our own fan-out echoed back; khatru does this to subscribers who publish
	}
	// An end frees serve state — the claim it retires, the session it
	// closes — so a meaningful end must walk past the intake budget:
	// dropping it leaks the slot until ServeTTL, and a sender stuck in a
	// retry storm (exactly the one the budget throttles) is the one whose
	// ends matter most (live 2026-11-22: dropped ends held "peer serve
	// load full" shut while the storm kept cycling). The exemption stays
	// bounded: an end that maps to nothing we hold is pure flood, and the
	// budget still eats that one.
	endMeansSomething := false
	if s.Op == OpEnd {
		m.mu.Lock()
		endMeansSomething = m.claims[s.Handle] != nil || m.sessions[s.Handle] != nil
		m.mu.Unlock()
	}
	if !endMeansSomething && !m.signalIntake.Allow(s.From) {
		log.Printf("media: signal dropped: sender over intake budget from=%s op=%s\n", shortID(s.From), s.Op)
		return
	}
	now := time.Now()
	m.mu.Lock()
	fs := m.fetches[s.Handle]
	ss := m.sessions[s.Handle]
	cl := m.claims[s.Handle]
	if s.Op == OpHave && s.Handle != "" {
		// Every have is wisdom about herd size, whoever it is for: the
		// claim gate counts these so N peers with the blob answer a
		// who-has with at most MaxServers of them. Honesty note: on
		// today's wire a have is p-tagged to the fetcher alone, so the
		// only claimants a node ever overhears are its own — the set
		// stays keyed by claimant because that is a property of the wire
		// (MAX_SERVERS is opportunistic, see the NIP), not of the shape.
		//
		// Both maps are bounded (relays-as-trackers ticket 07): a
		// fresh-handle Have flood mints handles faster than ServeTTL
		// reaps them, so the handle set drops its oldest member at the
		// budget and one handle's claimant set drops its oldest claimant
		// at its own.
		set := m.claimsSeen[s.Handle]
		if set == nil {
			set = map[string]time.Time{}
			if len(m.claimsSeen) >= network.BudgetClaimsSeenHandles {
				oldestHandle, oldestAt := "", time.Time{}
				for h, claimants := range m.claimsSeen {
					newest := time.Time{}
					for _, at := range claimants {
						if at.After(newest) {
							newest = at
						}
					}
					if oldestHandle == "" || newest.Before(oldestAt) {
						oldestHandle, oldestAt = h, newest
					}
				}
				if oldestHandle != "" && oldestHandle != s.Handle {
					delete(m.claimsSeen, oldestHandle)
				}
			}
			m.claimsSeen[s.Handle] = set
		}
		for who, at := range set {
			if now.Sub(at) > m.cfg.ServeTTL {
				delete(set, who) // an unseen claimant ages out like a claim
			}
		}
		if len(set) >= network.BudgetClaimsSeenPerHandle {
			if _, unknown := set[s.From]; !unknown {
				oldestWho, oldestAt := "", time.Time{}
				for who, at := range set {
					if oldestWho == "" || at.Before(oldestAt) {
						oldestWho, oldestAt = who, at
					}
				}
				delete(set, oldestWho)
			}
		}
		set[s.From] = now
	}
	// A fetcher ending a handle whose claim we hold retires the claim
	// right now: it abandoned the fetch, and the slot must not stay warm
	// for the rest of the ServeTTL.
	if s.Op == OpEnd && cl != nil && s.From == cl.fetcher {
		delete(m.claims, s.Handle)
		delete(m.claimsSeen, s.Handle)
		cl = nil
	}
	m.mu.Unlock()

	switch s.Op {
	case OpWhoHas:
		if (m.opener != nil || m.cfg.ChunkStore != nil) && s.SHA256 != "" && s.Handle != "" && fs == nil {
			m.mu.Lock()
			m.pruneClaimsLocked(now) // lazy reaping happens at the gate
			cl = m.claims[s.Handle]
			m.mu.Unlock()
			if cl == nil {
				go m.considerClaim(s)
			}
		}
	case OpHave:
		if fs != nil && !fs.swarm {
			if w := fs.winner.Load(); w != nil && s.From != *w {
				// A claimant that answered after we chose someone else:
				// cancel it on arrival rather than parking it in the
				// drain loop, which the Fetch goroutine may already have
				// left behind.
				m.emit(Signal{Op: OpEnd, To: []string{s.From}, Handle: s.Handle,
					SHA256: s.SHA256, Reason: EndCancelled, SeenOn: s.SeenOn})
			} else {
				tryPush(fs.haves, s, s.Handle, "have")
			}
		} else if fs != nil {
			tryPush(fs.haves, s, s.Handle, "have")
		}
	case OpChoose:
		if cl != nil && cl.fetcher == s.From {
			m.mu.Lock()
			// Re-check the gates at choose, not just at claim: a
			// claim-time-only gate lets N who-haves with zero sessions
			// accept N claims and then serve them all. Refuse out loud —
			// end{failed}, not silence — because the fetcher on the
			// other end is waiting for an offer, and honesty sends it on
			// its way instead of making the ladder wait out the cap.
			over := m.peerServeLoadLocked(s.From) > m.cfg.MaxSessions ||
				len(m.claims)+len(m.sessions) > maxTotalServe
			if over {
				delete(m.claims, s.Handle)
				delete(m.claimsSeen, s.Handle)
				m.emit(Signal{Op: OpEnd, To: []string{s.From}, Handle: s.Handle,
					SHA256: cl.sha256, Reason: EndFailed, SeenOn: s.SeenOn})
				m.mu.Unlock()
			} else {
				delete(m.claims, s.Handle)
				delete(m.claimsSeen, s.Handle)
				ss = &serveSession{
					claim:  *cl,
					offer:  make(chan Signal, 1),
					cands:  make(chan Signal, 32),
					end:    make(chan Signal, 1),
					closed: make(chan struct{}),
				}
				prev := m.sessions[s.Handle]
				m.sessions[s.Handle] = ss
				m.mu.Unlock()
				if prev != nil {
					// One session per handle: a choose for a reused
					// handle replaces the live record, and the old pion
					// session is closed by its own goroutine rather than
					// streaming alongside the new one. closeSession's
					// identity guard (cur == ss) keeps the replacement
					// mapped while the old one drains.
					go m.closeSession(prev)
				}
				go m.serveTransfer(ss)
			}
		}
	case OpOffer:
		if ss != nil && s.From == ss.claim.fetcher {
			tryPush(ss.offer, s, s.Handle, "offer")
		}
	case OpAnswer:
		if route := fetchRoute(fs, s.From); route != nil {
			tryPush(route.answer, s, s.Handle, "answer")
		} else if fs != nil && fromWinner(fs, s) {
			tryPush(fs.answer, s, s.Handle, "answer")
		}
	case OpIce:
		switch {
		case fs != nil:
			if route := fetchRoute(fs, s.From); route != nil {
				tryPush(route.cands, s, s.Handle, "ice")
			} else if fromWinner(fs, s) {
				tryPush(fs.cands, s, s.Handle, "ice")
			}
		case ss != nil:
			if s.From == ss.claim.fetcher {
				tryPush(ss.cands, s, s.Handle, "ice")
			}
		}
	case OpEnd:
		if ss != nil && s.From == ss.claim.fetcher {
			tryPush(ss.end, s, s.Handle, "end")
		}
		if route := fetchRoute(fs, s.From); route != nil {
			tryPush(route.frames, Frame{Type: FrameErr, Reason: "peer ended: " + s.Reason}, s.Handle, "end→err")
		} else if fs != nil && fromWinner(fs, s) {
			// A server's end{failed} mid-transfer is exactly an ERR frame
			// with extra steps; fold the two paths together.
			tryPush(fs.frames, Frame{Type: FrameErr, Reason: "peer ended: " + s.Reason}, s.Handle, "end→err")
		}
	}
}

// fromWinner reports whether s may steer the fetch session fs. Before a
// winner is recorded every answer to our who-has is fair game; after,
// only the winner's — a handle names a session, not a peer, and every
// candidate learned it from the same who-has, so handle-alone routing
// would let any of them abort or steer a transfer it lost.
func fetchRoute(fs *fetchSession, peer string) *swarmRoute {
	if fs == nil || !fs.swarm {
		return nil
	}
	route, _ := fs.routes.Load(peer)
	r, _ := route.(*swarmRoute)
	return r
}

func fromWinner(fs *fetchSession, s Signal) bool {
	w := fs.winner.Load()
	return w == nil || *w == s.From
}

// considerClaim answers a who-has — off Ingest's caller goroutine,
// because possession probing and jitter waits have no business blocking
// the signal pump.
func (m *Manager) considerClaim(sig Signal) {
	ctx, cancel := context.WithTimeout(context.Background(), m.cfg.ServeTTL)
	defer cancel()

	var size int64
	var chunks []chunking.Piece
	m.mu.Lock()
	gate := m.chunkGate
	m.mu.Unlock()
	if m.cfg.ChunkStore != nil && gate != nil && sig.CID != "" {
		if manifest, err := m.cfg.ChunkStore.Manifest(ctx, sig.SHA256, sig.CID); err == nil &&
			manifest.Size > 0 && manifest.Size <= maxFetchBytes && len(manifest.Pieces) <= maxSignaledPieces {
			for _, piece := range manifest.Pieces {
				rc, err := m.cfg.ChunkStore.ReadChunk(ctx, piece)
				if err == nil {
					rc.Close()
					size, chunks = manifest.Size, manifest.Pieces
					break
				}
			}
		}
	}
	if size == 0 {
		if m.opener == nil {
			log.Printf("media: who-has ignored: no serve opener sha256=%s handle=%s from=%s\n",
				shortHash(sig.SHA256), sig.Handle, shortID(sig.From))
			return
		}
		rc, total, err := m.opener(ctx, sig.SHA256)
		if err != nil {
			// not held (or corrupt — OpenServe already dropped it): stay silent
			log.Printf("media: who-has ignored: blob not held sha256=%s handle=%s from=%s\n",
				shortHash(sig.SHA256), sig.Handle, shortID(sig.From))
			return
		}
		rc.Close()
		size = total
	}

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

	// The gate counts load, not just sessions: an accepted claim is a
	// promise to serve, and counting only live sessions at this line is
	// how N who-haves with zero sessions won N claims.
	m.mu.Lock()
	now := time.Now()
	m.pruneClaimsLocked(now)
	if len(m.claims)+len(m.sessions) >= maxTotalServe {
		m.mu.Unlock()
		log.Printf("media: who-has ignored: serve footprint full sha256=%s handle=%s from=%s\n",
			shortHash(sig.SHA256), sig.Handle, shortID(sig.From))
		return // whole serve footprint at cap, whoever the fetchers are
	}
	if m.peerServeLoadLocked(sig.From) >= m.cfg.MaxSessions {
		m.mu.Unlock()
		log.Printf("media: who-has ignored: peer serve load full sha256=%s handle=%s from=%s\n",
			shortHash(sig.SHA256), sig.Handle, shortID(sig.From))
		return // already carrying this peer at capacity; someone else's turn
	}
	if m.freshClaimsLocked(sig.Handle) >= m.cfg.MaxServers {
		m.mu.Unlock()
		log.Printf("media: who-has ignored: enough responders sha256=%s handle=%s from=%s\n",
			shortHash(sig.SHA256), sig.Handle, shortID(sig.From))
		return // enough peers already claimed; adding ours is pure herd
	}
	if m.claimsSeen[sig.Handle] == nil {
		m.claimsSeen[sig.Handle] = map[string]time.Time{}
	}
	m.claimsSeen[sig.Handle][m.emitter.self()] = now
	m.claims[sig.Handle] = &serveClaim{
		handle:  sig.Handle,
		fetcher: sig.From,
		sha256:  sig.SHA256,
		cid:     sig.CID,
		size:    size,
		chunks:  append([]chunking.Piece(nil), chunks...),
		seenOn:  append([]string(nil), sig.SeenOn...),
		at:      now,
	}
	m.mu.Unlock()

	log.Printf("media: who-has accepted sha256=%s handle=%s from=%s size=%d chunks=%d\n",
		shortHash(sig.SHA256), sig.Handle, shortID(sig.From), size, len(chunks))
	m.emit(Signal{
		Op: OpHave, To: []string{sig.From}, Handle: sig.Handle,
		SHA256: sig.SHA256, CID: sig.CID, Size: size, Chunks: chunks, SeenOn: sig.SeenOn,
	})
}

// peerServeLoadLocked counts what one fetcher currently costs this node
// on the serve side: live sessions plus accepted claims not yet chosen.
// Callers hold m.mu.
func (m *Manager) peerServeLoadLocked(peer string) int {
	n := 0
	for _, ss := range m.sessions {
		if ss.claim.fetcher == peer {
			n++
		}
	}
	for _, cl := range m.claims {
		if cl.fetcher == peer {
			n++
		}
	}
	return n
}

// ActiveBlobServes is the blob plane's total in-flight load: live
// sessions plus accepted claims not yet chosen, across every fetcher
// (relays-as-trackers ticket 06). The fair queue's plane cap reads it —
// the blob plane's scarcity in the shared uplink is exactly this number,
// and the queue must not guess it.
func (m *Manager) ActiveBlobServes() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions) + len(m.claims)
}

// ActiveBlobResources returns the same in-flight load broken down by content
// hash, so the operator can tell which objects are actively being served.
func (m *Manager) ActiveBlobResources() map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]int{}
	for _, claim := range m.claims {
		out[claim.sha256]++
	}
	for _, session := range m.sessions {
		out[session.claim.sha256]++
	}
	return out
}

// freshClaimsLocked counts the claimants seen for handle within ServeTTL
// — the anti-herd read, counting only claims that still mean something.
// Callers hold m.mu.
func (m *Manager) freshClaimsLocked(handle string) int {
	n := 0
	for _, at := range m.claimsSeen[handle] {
		if time.Since(at) <= m.cfg.ServeTTL {
			n++
		}
	}
	return n
}

// pruneClaimsLocked reaps expired claims and overheard-claimant entries.
// Lazy — it runs at the gates, no background goroutine: these maps only
// matter at the claim gate, so the gate reaps first. This is what makes
// fetch.go's promise true that a claim nobody chose expires on its own
// ServeTTL; before this, nothing ever expired. Callers hold m.mu.
func (m *Manager) pruneClaimsLocked(now time.Time) {
	for h, cl := range m.claims {
		if now.Sub(cl.at) > m.cfg.ServeTTL {
			delete(m.claims, h)
		}
	}
	for h, set := range m.claimsSeen {
		for who, at := range set {
			if now.Sub(at) > m.cfg.ServeTTL {
				delete(set, who)
			}
		}
		if len(set) == 0 {
			delete(m.claimsSeen, h)
		}
	}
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
	pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
		log.Printf("rtc: server ice state %s handle=%s from=%s\n", state.String(), shortHash(ss.claim.handle), shortHash(ss.claim.fetcher))
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("rtc: server peer state %s handle=%s from=%s\n", state.String(), shortHash(ss.claim.handle), shortHash(ss.claim.fetcher))
	})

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
	batch := newIceBatcher(ss.claim.handle, ss.claim.sha256, []string{ss.claim.fetcher}, ss.claim.seenOn, m.emit)
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			log.Printf("rtc: server ice gathering complete handle=%s\n", shortHash(ss.claim.handle))
			batch.flush()
			return
		}
		j := c.ToJSON()
		log.Printf("rtc: server ice gathered %s mid=%s handle=%s\n", candidateDesc(j), derefMid(j.SDPMid), shortHash(ss.claim.handle))
		batch.add(*iceFromInit(j))
	})

	offer := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sig.SDP}
	if err := pc.SetRemoteDescription(offer); err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	go m.drainServerCandidates(ss, ctx) // trickle that beat the SDP flows now; later trickle flows too

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		m.emitEnd(ss.claim, EndFailed)
		return
	}
	answer.SDP = finalizeSDP(pc, batch, answer)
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

// streamAnswered is the answer half of the wire promise, written once
// because it is a promise and not a step: OK names a size, then no byte
// more than that size goes out, then END names what was answered. Both
// serve paths call it — the blob one after a who-has claim, the peer one
// after an ask the serving policy allowed (relays-as-trackers ticket 04) —
// and both rely on the receiver's own verification as the last word, which
// is why a lying size here costs a failed transfer rather than trust.
//
// cancel is the requester's end channel: a peer that hangs up
// mid-transfer stops the pump instead of writing into a dead association.
func streamAnswered(ctx context.Context, dc *webrtc.DataChannel, chunkSize int, want string, size int64, rc io.Reader, cancel <-chan Signal) error {
	if !sendFrame(dc, EncodeOK(size)) {
		return errChannelClosed
	}
	buf := make([]byte, chunkSize)
	for {
		n, rerr := rc.Read(buf)
		if n > 0 {
			for buffered(dc) > backpressureHighWater {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case s := <-cancel:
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
	if !sendFrame(dc, EncodeEnd(want)) {
		return errChannelClosed
	}
	return nil
}

// streamBlob is the post-OPEN server body: re-verify possession, then
// stream the answer. Any error ends the attempt with ERR; the fetcher's
// hash gate is the peer's own defence if we lie.
func (m *Manager) streamBlob(ctx context.Context, ss *serveSession, dc *webrtc.DataChannel, fs *frameSource) error {
	var open Frame
	if err := fs.next(ctx, &open, 5*time.Second); err != nil {
		return err
	}
	if open.Type != FrameOpen || open.SHA256 != ss.claim.sha256 {
		return ErrUnknownFrame // OPEN expected first, naming the claimed blob — anything else is a protocol violation
	}
	if open.Swarm {
		if open.CID == "" || open.CID != ss.claim.cid || len(ss.claim.chunks) == 0 {
			return errors.New("rtc: chunk dialect was not offered for this claim")
		}
		return m.streamChunkRequests(ctx, ss, dc, fs)
	}

	// At OPEN time the client explicitly chooses the dialect. An older client
	// can therefore receive whole-file DATA even though my have advertised
	// leaves, provided the native-only inventory can reproduce the file.
	// Re-check possession in either view: eviction may happen after who-has.
	var rc io.ReadCloser
	var size int64
	var err error
	if m.opener != nil {
		// A missing/corrupt whole-file copy does not erase the native block
		// possession claim. The production opener is always installed, so the
		// chunk-backed compatibility view must also be tried after this error.
		var oerr error
		rc, size, oerr = m.opener(ctx, ss.claim.sha256)
		if oerr == nil && rc != nil {
			// The opener path is policy-gated like the chunk path
			// (relays-as-trackers ticket 07): a legacy OPEN chooses the
			// dialect, not the rules — the whole-file response is one
			// content allocation under the same serve policy and meter
			// every other byte the leg sends answers to. A distrusted
			// requester receives no DATA frames here either.
			policyRequest := network.MediaServeRequest(ss.claim.fetcher, ss.claim.sha256, ss.claim.cid, size)
			policyRequest.DecisionTrace = &ss.decision
			if !m.allowChunk(policyRequest) {
				rc.Close()
				return errors.New("media whole-file serving refused by policy or allowance")
			}
		}
	}
	if rc == nil && m.cfg.ChunkStore != nil && ss.claim.cid != "" {
		manifest, merr := m.cfg.ChunkStore.Manifest(ctx, ss.claim.sha256, ss.claim.cid)
		if merr == nil && manifest.Size <= maxFetchBytes {
			size = manifest.Size
			rc = &chunkSequence{ctx: ctx, store: m.cfg.ChunkStore, pieces: manifest.Pieces}
			// One whole-file compatibility response is one content allocation,
			// not a fresh allowance for every old-format DATA frame.
			policyRequest := network.MediaServeRequest(ss.claim.fetcher, ss.claim.sha256, ss.claim.cid, size)
			policyRequest.DecisionTrace = &ss.decision
			if !m.allowChunk(policyRequest) {
				rc.Close()
				return errors.New("media whole-file serving refused by policy or allowance")
			}
			err = nil
		}
	}
	if err != nil || rc == nil {
		if err != nil {
			return err
		}
		return errors.New("rtc: no whole-file copy for a legacy request")
	}
	defer rc.Close()

	if err := streamAnswered(ctx, dc, m.cfg.ChunkSize, ss.claim.sha256, size, rc, ss.end); err != nil {
		return err
	}
	// The whole-file dialect's one contribution record: only a
	// completed stream is a served fetch here — a truncated delivery
	// is a failed transfer, not a contribution, same rule the event
	// plane's fulfiller applies to its own failed sends.
	m.recordServed(ss)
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

func (m *Manager) streamChunkRequests(ctx context.Context, ss *serveSession, dc *webrtc.DataChannel, fs *frameSource) error {
	for {
		var request Frame
		select {
		case request = <-fs.ch:
			if request.Type == FrameErr {
				return errEnded(request.Reason)
			}
		case s := <-ss.end:
			if s.Reason == EndDone {
				return nil
			}
			return errEnded(s.Reason)
		case <-ctx.Done():
			return ctx.Err()
		}
		if request.Type != FrameRequest {
			return errors.New("rtc: whole-file frame received during chunk transfer")
		}
		var matched *chunking.Piece
		for i := range ss.claim.chunks {
			if ss.claim.chunks[i] == request.Piece {
				matched = &ss.claim.chunks[i]
				break
			}
		}
		if matched == nil {
			if !sendFrame(dc, EncodeErr("chunk not present in the advertised root")) {
				return errChannelClosed
			}
			continue
		}
		policyRequest := network.MediaServeRequest(ss.claim.fetcher, ss.claim.sha256, ss.claim.cid, matched.Size)
		policyRequest.DecisionTrace = &ss.decision
		if !m.allowChunk(policyRequest) {
			if !sendFrame(dc, EncodeErr("media chunk serving refused by policy or allowance")) {
				return errChannelClosed
			}
			continue
		}
		// The body is already bounded by DecodeFrame's declared-size check,
		// so a corrupt local block cannot cause an unbounded outgoing read.
		rc, err := m.cfg.ChunkStore.ReadChunk(ctx, *matched)
		if err != nil {
			if !sendFrame(dc, EncodeErr("chunk no longer locally available")) {
				return errChannelClosed
			}
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, matched.Size+1))
		rc.Close()
		if err == nil {
			err = chunking.VerifyPiece(*matched, data)
		}
		if err != nil || int64(len(data)) != matched.Size {
			if !sendFrame(dc, EncodeErr("chunk failed local verification")) {
				return errChannelClosed
			}
			continue
		}
		if !sendFrame(dc, EncodeChunk(*matched, data)) {
			return errChannelClosed
		}
		// First content out is the session's one contribution record
		// (ticket 09): a peer who takes 12 of 40 chunks still helped
		// one fetch. The participation bytes book per chunk — what
		// actually moved, not the advertised size.
		m.recordChunkServed(ss, int64(len(data)))
	}
}

// lastEnded checks an already-buffered terminal signal without waiting. A
// fetcher's end{done}, rather than the ServeTTL timer, is the normal server exit.
func lastEnded(ch <-chan Signal) (Signal, bool) {
	select {
	case s := <-ch:
		return s, true
	default:
		return Signal{}, false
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
	chunks  []chunking.Piece
	seenOn  []string
	at      time.Time // accepted at; pruneClaimsLocked ages it out on ServeTTL
}

type serveSession struct {
	claim serveClaim
	offer chan Signal
	cands chan Signal
	end   chan Signal

	pc       *webrtc.PeerConnection
	closed   chan struct{}
	decision network.Decision

	// served records that this session already fired the contribution
	// recorder (ticket 09): a chunked fetch asks many pieces, but it
	// is still one served fetch session, one row, one item.
	served bool
}

// drainServerCandidates feeds ICE candidates into pion for the whole
// life of the session, from the moment the remote offer lands: pion
// silently drops AddICECandidate before SetRemoteDescription (ticket 01,
// fetcher side), so the drainer must not start earlier — and it must not
// stop there either. A one-shot drain right after the SDP repeats the
// same lesson inverted: server-side srflx candidates gather after the
// offer is set, always arrive past a single drain, and were dropped
// silently ever since. The session's ctx (ServeTTL) ends the goroutine.
func (m *Manager) drainServerCandidates(ss *serveSession, ctx context.Context) {
	for {
		select {
		case s := <-ss.cands:
			if ss.pc != nil {
				for _, ice := range s.Ices {
					log.Printf("rtc: server ice received %s handle=%s from=%s\n", candidateDesc(webrtc.ICECandidateInit{Candidate: ice.Candidate, SDPMid: ice.SDPMid}), shortHash(ss.claim.handle), shortHash(ss.claim.fetcher))
					_ = ss.pc.AddICECandidate(iceToInit(ice))
				}
			}
		case <-ctx.Done():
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

// shortID keeps receiver-side media logs readable without printing full
// pubkeys: the operator is looking for "did this client ask us", not for
// an identity dump.
func shortID(s string) string {
	if len(s) > 8 {
		return s[:8]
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
	for _, s := range cfg.IceServers {
		servers = append(servers, webrtc.ICEServer{
			URLs:       []string{s.URL},
			Username:   s.Username,
			Credential: s.Credential,
		})
	}
	return webrtc.Configuration{ICEServers: servers}
}

func iceFromInit(i webrtc.ICECandidateInit) *IceCandidate {
	return &IceCandidate{Candidate: i.Candidate, SDPMid: i.SDPMid, SDPMLineIndex: i.SDPMLineIndex}
}

func iceToInit(c IceCandidate) webrtc.ICECandidateInit {
	return webrtc.ICECandidateInit{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
}
