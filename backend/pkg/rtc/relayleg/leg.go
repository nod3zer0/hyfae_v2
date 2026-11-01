// Package relayleg is the meeting point of the relay plane and the rtc
// package: it stands the kind-21006 subscription, converts between
// wire events and rtc signals, signs and fans emissions out, and hands
// the media module's ladder a wired fetch rung. ADR 0038's composition
// seam, lifted out of package main so the app root and the hyfsim
// fabric stand THE SAME leg — wiring duplicated per host is wiring no
// test ever ran, and the fabric proof is worth nothing if it exercises
// a copy.
//
// Layering: pkg/rtc stays pion-and-stdlib (policy outside, facts
// inside); this sibling is the outside that holds policy — it may know
// network, media and rtc at once, and knows none of them's internals.
package relayleg

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// signalBuffer is how many unsigned emissions one plane's pump may hold before
// drops start. It is the same number for both planes because it measures the same
// thing on both — a host whose wire layer is keeping up drains a few dozen signals
// in a burst — and one name because a peer-plane burst (offer plus every gathered
// candidate) arriving during a media transfer is exactly the interleaving a
// shared, untuned buffer would get wrong.
//
// Overflow drops a signal rather than blocking a session: a stalled SDP exchange
// costs a session, while the ephemeral fan-out this plane speaks already tolerates
// loss (rtc's emitter documents the same rule one layer in).
const signalBuffer = 64

// DefaultCandidateLimit bounds the who-has's p-tag set. The candidate
// list is already friend-scoped upstream (LivePeerPubs); this cap
// bounds the privacy surface per ask — relays learn "this node might
// fetch blob X from these ≤16 peers", not from everybody it has met.
// The NIP answers at most MAX_SERVERS=2 anyway; the rest hear the
// choose's cancel.
const DefaultCandidateLimit = 16

// DefaultIceServers is the no-TURN STUN list (ADR 0038's owner
// decision: public STUN yes, relay fallback never): enough for peers to
// learn their reflexive addresses — "the service that shows how our
// address looks from outside" — while a pair behind two symmetric NATs
// simply falls through to HTTP, silently and measured. Ordinary public
// STUN servers, not availability commitments.
var DefaultIceServers = []string{
	"stun:stun.l.google.com:19302",
	"stun:stun1.l.google.com:19302",
	"stun:stun.framalab.org:3478",
}

// Deps is everything the leg stands on. Conn, Signer, SelfPubkey,
// Media and Source are required; the rest have defaults.
type Deps struct {
	Conn           *network.ConnectionManager
	Signer         network.SignerOfEvents
	SelfPubkey     string
	Media          *media.Media
	Source         *media.WebRTCSource
	Candidates     func(ctx context.Context, sha256 string) []string
	Config         rtc.Config // zero value = rtc's own defaults (no STUN: see IceServers note)
	CandidateLimit int        // 0 = DefaultCandidateLimit

	// ManagerFactory exists for harnesses that stand a Manager with test
	// timings (the peerDialer pattern); nil = rtc.New. A fabric test
	// pins loopback ICE this way without a production config knob that
	// could ever ship flipped.
	ManagerFactory func(cfg rtc.Config, self func() string, opener rtc.BlobOpener, out chan<- rtc.Signal) *rtc.Manager

	// Peers, when non-nil, stands the PEER plane (kind 21008, one session per
	// peer) on this leg's own subscription — see PeerDeps. nil is this node
	// running no peer plane at all, which is what every host stood before
	// relays-as-trackers ticket 04 and still stands when the config flag is off.
	Peers *PeerDeps
}

// Leg is one node's standing signaling half: the subscription, the
// services behind it (the blob plane's Manager, and the peer plane's
// PeerService when the host asked for one), and the pump goroutines
// between them — one inbound router and one outbound pump per plane
// standing. Stand returns immediately — the plan dials asynchronously,
// on purpose (see Stand).
type Leg struct {
	deps  Deps
	mgr   *rtc.Manager
	out   chan rtc.Signal
	self  social.Contact
	limit int

	// peers is nil when Deps.Peers was nil, and this node then speaks 21006 and
	// nothing else. peerOut is its independent back channel: the two planes
	// transfer at different rates (a media pull is one bulk stream; a peer
	// session's signals are a handshake burst then near-silence for its whole
	// life) and a full channel drops a signal rather than blocking a session, so
	// a shared channel would let a media burst strand a stranger's ICE candidates
	// — the one loss that cannot be re-sent, since trickle has no retransmit.
	peers   *rtc.PeerService
	peerOut chan rtc.Signal

	// ctx is the leg's own, cancelled by Stop, and its job is the handshake rather
	// than the session: network.PeerDialer.Dial takes no context, so this is what
	// bounds a dial in flight and makes one attempted after Stop fail at once
	// instead of standing up a session on a leg that has stopped listening. It is
	// NOT what ends a session that already connected — those are the peer plane's
	// to retire, and Stop closes them through PeerService.Close (see Stop). Blob
	// sessions do not use it: each is bounded by FetchCap/ServeTTL already.
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	sub     *network.Subscription
	stopCh  chan struct{} // closed by Stop, read by both pumps
	doneCh  chan struct{} // closed when the stand goroutine ends (sub settled or refused)
	stopped bool
}

// Stand wires the ladder slot and starts the leg. It never fails
// synchronously: netConn.Subscribe dials its whole plan before it
// returns, and a composition root must not wait on relays behind an
// app start — the same reasoning that defers the wantlist responder.
// If the subscription never stands (offline machine, unreachable plan),
// the ladder slot is uninstalled again (Source declines with
// os.ErrNotExist, the media walk becomes the pre-feature walk) and one
// log line says so.
//
// The subscription plan is graph relays plus pinned; and like every
// subscription here, an empty plan falls back inside Subscribe itself
// to pinned + bootstrap — a day-zero install still stands ears, which
// is who-has riding the fallback fleet exactly as the wantlist
// broadcast does.
func Stand(deps Deps) *Leg {
	ctx, cancel := context.WithCancel(context.Background())
	l := &Leg{
		deps:   deps,
		out:    make(chan rtc.Signal, signalBuffer),
		self:   social.Contact{Node: social.NewNode(deps.SelfPubkey, "")},
		limit:  deps.CandidateLimit,
		ctx:    ctx,
		cancel: cancel,
	}
	if l.limit <= 0 {
		l.limit = DefaultCandidateLimit
	}
	factory := deps.ManagerFactory
	if factory == nil {
		factory = rtc.New
	}
	if len(deps.Config.IceServers) == 0 && !deps.Config.LoopbackOnlyICE {
		// A leg with no STUN and no loopback test posture could only be
		// an omission; the harness posture (LoopbackOnlyICE, set by the
		// fabric tests' factory) is deliberately STUN-less.
		cfg := deps.Config
		cfg.IceServers = DefaultIceServers
		deps.Config = cfg
	}
	l.mgr = factory(deps.Config, func() string { return deps.SelfPubkey }, deps.Media.OpenServe, l.out)

	// The peer plane rides the same rtc.Config on purpose: ICE posture, chunk
	// size and the two deadlines are properties of this node's network, not of
	// which payload a session happens to carry, and a second knob set would
	// mostly create the option of a node with a loopback media tier and an
	// ordinary peer one.
	//
	// It is stood up before the subscription exists, like the Manager: the
	// service knows nothing about relays and needs nothing from the plan.
	if deps.Peers != nil {
		l.peerOut = make(chan rtc.Signal, signalBuffer)
		l.peers = rtc.NewPeerService(deps.Config, func() string { return deps.SelfPubkey }, deps.Peers.Serve, l.peerOut)
		// Installed at construction rather than at stand(): the hook fires when a
		// peer's data channel opens, which can be as soon as the subscription
		// exists, and a pool wired a moment later would miss the first session of
		// the session.
		installAcceptHook(l.peers, deps.Peers.Pool)
	}

	// The ladder slot: candidates capped for the wire, and one
	// diagnostics entry per failed attempt — ADR 0038's promise that
	// the silent fall-through is at least observable. ErrNotExist stays
	// silent on purpose: "unwired / nobody known" is not a failure
	// worth a warn per media item.
	src := deps.Source
	src.SetFetch(func(ctx context.Context, sha, cid string, peers []string) (string, error) {
		if len(peers) > l.limit {
			peers = peers[:l.limit]
		}
		path, err := l.mgr.Fetch(ctx, sha, cid, peers)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("media: webrtc tier failed",
				"phase", FailurePhase(err), "sha256", shortSHA(sha), "err", err)
		}
		return path, err
	}, deps.Candidates)

	l.stopCh = make(chan struct{})
	l.doneCh = make(chan struct{})
	go l.stand()
	return l
}

// dialPeer stands (or returns the live) peer session with peer, for the dialer in
// peerconn.go. It states ErrNoPeerPlane rather than returning nil, because the one
// way to reach it with no peer plane is a wiring bug and a wiring bug should say so.
func (l *Leg) dialPeer(ctx context.Context, peer string) (*rtc.PeerSession, error) {
	l.mu.Lock()
	peers := l.peers
	l.mu.Unlock()
	if peers == nil {
		return nil, ErrNoPeerPlane
	}
	return peers.Dial(ctx, peer)
}

func (l *Leg) stand() {
	defer close(l.doneCh)
	// The filter is network.SignalFilter's because the kind-11003 announcement
	// says "I read signaling on the relays this filter plans" — the publisher
	// asks StandRelays about the same value this call passes, so the
	// announcement cannot outlive a change to the subscription it describes.
	sub, err := l.deps.Conn.Subscribe(network.SignalFilter(l.deps.SelfPubkey, l.subscriptionKinds()...))
	l.mu.Lock()
	if l.stopped {
		l.mu.Unlock()
		if sub != nil {
			sub.Cancel()
		}
		l.deps.Source.SetFetch(nil, nil)
		return
	}
	if err != nil {
		l.mu.Unlock()
		log.Printf("Media signaling leg not standing (%v) — this node runs no direct WebRTC media this session\n", err)
		l.deps.Source.SetFetch(nil, nil)
		return
	}
	l.sub = sub
	stop := l.stopCh
	l.mu.Unlock()

	// Inbound: notes → parse (From from the author, always) → whichever service
	// speaks this note's kind. Parse failures are not logged per note: a
	// non-parsing coordination event is somebody else's junk, and the relay
	// already refused what it could not verify upstream of here.
	go l.routeInbound(sub, stop)

	// Outbound: signals → signed ephemeral events, one pump per plane over one
	// implementation. A reply rides the relays its request arrived on (the NIP-HR
	// anti-reflection rule the services already carry in Signal.SeenOn); a
	// conversation starter, which saw nothing yet, fans to this leg's own
	// subscription relays — the relays where an answer could possibly come back
	// from. No relays at all means no session, said per signal because a dropped
	// opener is a declined fetch, not a mystery.
	//
	// Two pumps, one loop body, because the planes' channels are separate on
	// purpose (see Leg.peerOut) and their fan-out rules genuinely differ (see
	// peerFallbackRelays for the argument). What is deliberately NOT duplicated is
	// the sign-and-publish sequence and its three log lines: a second copy of
	// those is where a fix to "unsigned emissions must not be retried" would land
	// on one plane and not the other.
	go l.pumpPlane(plane{
		name:  "Media signal",
		ch:    l.out,
		where: fallbackRelays,
		sign: func(s rtc.Signal) (network.Note, error) {
			return signalTo(s).SignedNote(l.deps.Signer, l.self, time.Now())
		},
	}, sub, stop)
	if l.peers != nil {
		go l.pumpPlane(plane{
			name:  "Peer signal",
			ch:    l.peerOut,
			where: peerFallbackRelays,
			sign: func(s rtc.Signal) (network.Note, error) {
				return peerSignalTo(s).SignedNote(l.deps.Signer, l.self, time.Now())
			},
		}, sub, stop)
	}
}

// subscriptionKinds is the leg's kind list: 21006 always, and 21008 only for a
// host that asked for the peer plane. A host that did not is not merely
// uninterested in these events — it is not listening for them, which is what
// makes a peer-plane offer unable to summon anything on it.
func (l *Leg) subscriptionKinds() []int {
	if l.peers == nil {
		return []int{network.KindMediaSignal}
	}
	return []int{network.KindMediaSignal, network.KindPeerSignal}
}

// routeInbound drains the subscription until the leg stops or the subscription
// closes. One router for both kinds rather than two subscriptions: see peerleg.go
// for the cost that decision is paying for.
func (l *Leg) routeInbound(sub *network.Subscription, stop <-chan struct{}) {
	for {
		select {
		case note, ok := <-sub.Notes:
			if !ok {
				return
			}
			l.dispatch(note)
		case <-stop:
			return
		}
	}
}

// dispatch hands one note to the service that speaks its kind. The kind is the
// only thing on the wire that says which vocabulary the payload uses, and the two
// vocabularies are closed and disjoint (media_signal.go and peer_signal.go each
// refuse the other's ops), so routing on it is total: no payload can be valid
// under both parsers, and a note of a kind this leg never asked for is dropped
// rather than guessed at.
func (l *Leg) dispatch(note network.Note) {
	switch note.Kind {
	case network.KindMediaSignal:
		ms, valid := network.ParseMediaSignal(note)
		if !valid {
			return
		}
		l.mgr.Ingest(signalFrom(ms, note.SeenOn))
	case network.KindPeerSignal:
		if l.peers == nil {
			return
		}
		ps, valid := network.ParsePeerSignal(note)
		if !valid {
			return
		}
		l.peers.Ingest(peerSignalFrom(ps, note.SeenOn))
	}
}

// plane is one plane's outbound direction: the channel to drain, how a signal on
// it becomes a signed note, where an emission may be published, and the word a
// dropped emission is logged under.
type plane struct {
	name  string
	ch    <-chan rtc.Signal
	where func(sig rtc.Signal, subRelays []string) []string
	sign  func(rtc.Signal) (network.Note, error)
}

// pumpPlane is that direction for both planes. sub is read per emission and not
// captured once: Subscription.Relays changes over the leg's life as the plan
// changes, and a fan-out set snapshotted at stand time would keep publishing
// openers to relays this node stopped listening on.
func (l *Leg) pumpPlane(p plane, sub *network.Subscription, stop <-chan struct{}) {
	for {
		select {
		case sig := <-p.ch:
			relays := p.where(sig, sub.Relays)
			if len(relays) == 0 {
				log.Printf("%s %s dropped: no relays to publish on (replies ride the request's provenance)\n", p.name, sig.Op)
				continue
			}
			note, err := p.sign(sig)
			if err != nil {
				log.Printf("%s %s unsigned, dropped: %v\n", p.name, sig.Op, err)
				continue
			}
			if err := l.deps.Conn.Fulfill([]network.Note{note}, relays); err != nil {
				log.Printf("%s %s not delivered: %v\n", p.name, sig.Op, err)
			}
		case <-stop:
			return
		}
	}
}

// Stop tears the leg down: pumps out, subscription cancelled, ladder
// slot left as the caller left it (the Leg does not own the media
// module). Idempotent, and it NEVER blocks on a stand still mid-Subscribe
// — shutdown must not wait behind relay dials any more than InitEngine
// waits in front of them (the pump's TestInitDoesNotBlockOnPumpDials
// pins that invariant for the app root, and the leg inherits it by
// construction): a stand in flight performs its own cancel through the
// stopped check once its dial yields, exactly like a hanging pump start
// self-cancelling on the cycle's done channel. In-flight transfer
// sessions are not killed either — each is bounded by its own
// FetchCap/ServeTTL and closes its pion state on its own, the same
// drain-not-kill shape the delivery queue leaves behind.
func (l *Leg) Stop() {
	l.mu.Lock()
	if l.stopped {
		l.mu.Unlock()
		return
	}
	l.stopped = true
	close(l.stopCh)
	sub := l.sub
	peers := l.peers
	l.mu.Unlock()
	if sub != nil {
		sub.Cancel()
	}
	// The peer plane needs an explicit Close where the blob plane does not, and
	// the difference is in what a session IS there: every Manager session ends
	// inside ServeTTL or FetchCap, which is why this function can leave in-flight
	// transfers to their own deadlines — but a peer session we dialled has no
	// deadline at all, because outliving its first ask is its whole purpose. A
	// leg that stopped without saying so would leave pion engines and their UDP
	// sockets held by a node that no longer has ears to answer them.
	if peers != nil {
		_ = peers.Close()
	}
	// The cancel above is not what ended those sessions. Close is, and it ends the
	// dialer's sessions too: PeerService.Dial registers a session before its
	// handshake completes, so a session is in that pool from the moment it is
	// dialled — including one whose answer never arrives, whose <-done arm returns
	// the same way. What the context still does is narrower and worth its bytes: a
	// handshake in flight at this instant dies with the leg rather than completing
	// into a node that has stopped listening, and a dial attempted from now on
	// fails immediately instead of earning a session nothing will ever signal.
	l.cancel()
}

// fallbackRelays decides where one outbound signal may be published.
// A reply rides the relays its request arrived on — the anti-reflection
// rule, and if that provenance is empty there is no honest answer to
// "where does this response go", so it drops rather than guesses. A
// who-has is the fetcher's own conversation starter: it saw nothing yet,
// and this leg's subscription relays are exactly where an answer could
// come back from, which makes them the right (and only) publish set.
func fallbackRelays(sig rtc.Signal, subRelays []string) []string {
	if len(sig.SeenOn) > 0 {
		return sig.SeenOn
	}
	if sig.Op != rtc.OpWhoHas {
		return nil
	}
	return subRelays
}

// FailurePhase classifies a Fetch error into ADR 0038's four diagnostic
// phases for the one-entry-per-attempt slog.Warn. Best effort by
// construction — the rtc package's error strings are ours and pinned by
// its tests — and anything unrecognised lands in "transfer" rather than
// lying about being something else.
func FailurePhase(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "no responder"),
		strings.Contains(msg, "waiting for answer"),
		strings.Contains(msg, "no candidates"):
		return "signaling"
	case strings.Contains(msg, "waiting for data channel"),
		strings.Contains(msg, "no data frame"):
		return "ice"
	case strings.Contains(msg, "sha256 mismatch"),
		strings.Contains(msg, "truncated"),
		strings.Contains(msg, "END names"):
		return "verify"
	default:
		return "transfer"
	}
}

// signalFrom turns a parsed inbound event into the manager's view;
// SeenOn comes from the Note's transient provenance, never the payload
// (a signaling event naming its own delivery relays is exactly the
// reflection hole the anti-reflection rule closes).
func signalFrom(ms network.MediaSignal, seenOn []string) rtc.Signal {
	s := rtc.Signal{
		Op:     ms.Op,
		From:   ms.From,
		To:     append([]string(nil), ms.Recipients...),
		Handle: ms.Handle,
		SHA256: ms.SHA256,
		CID:    ms.CID,
		Size:   ms.Size,
		SDP:    ms.SDP,
		Reason: ms.Reason,
		SeenOn: append([]string(nil), seenOn...),
	}
	s.Ice = candidateFrom(ms.Candidate)
	return s
}

// candidateFrom and candidateTo map one trickle candidate between the wire shape
// and the transport shape. Both planes carry candidates, so they share these two:
// an ICE field added to one and not the other would not be a compile error or a
// failed test in either package, just a candidate that arrives with its sdpMid
// missing and a pair that silently never connects.
func candidateFrom(c *network.SignalCandidate) *rtc.IceCandidate {
	if c == nil {
		return nil
	}
	return &rtc.IceCandidate{
		Candidate:     c.Candidate,
		SDPMid:        c.SDPMid,
		SDPMLineIndex: c.SDPMLineIndex,
	}
}

// candidateTo is candidateFrom's other direction.
func candidateTo(c *rtc.IceCandidate) *network.SignalCandidate {
	if c == nil {
		return nil
	}
	return &network.SignalCandidate{
		Candidate:     c.Candidate,
		SDPMid:        c.SDPMid,
		SDPMLineIndex: c.SDPMLineIndex,
	}
}

// signalTo is the outbound direction: an rtc.Signal becomes the event
// whose SignedNote the pump signs and fans out.
func signalTo(s rtc.Signal) network.MediaSignal {
	ms := network.MediaSignal{
		Op:         s.Op,
		Handle:     s.Handle,
		SHA256:     s.SHA256,
		CID:        s.CID,
		Size:       s.Size,
		SDP:        s.SDP,
		Reason:     s.Reason,
		Recipients: append([]string(nil), s.To...),
	}
	if s.Ice != nil {
		ms.Candidate = &network.SignalCandidate{
			Candidate:     s.Ice.Candidate,
			SDPMid:        s.Ice.SDPMid,
			SDPMLineIndex: s.Ice.SDPMLineIndex,
		}
	}
	return ms
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
