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

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// signalBuffer is how many unsigned emissions the media pump may hold before
// drops start: a host whose wire layer is keeping up drains a few dozen signals
// in a burst.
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

// DefaultIceServers is the STUN-only default list (ticket 07 amended
// ADR 0038's no-TURN posture: the DEFAULT stays relay-free — public
// STUN lets peers learn their reflexive addresses — while a host that
// runs a TURN relay configures it via mediaWebrtc TURN entries for the
// pairs direct ICE cannot serve. HTTP/Blossom stays the final
// fallback either way). Ordinary public STUN servers, not
// availability commitments.
var DefaultIceServers = []rtc.ICEServer{
	{URL: "stun:stun.l.google.com:19302"},
	{URL: "stun:stun1.l.google.com:19302"},
	{URL: "stun:stun.framalab.org:3478"},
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
	// timings; nil = rtc.New. A fabric test pins loopback ICE this way without
	// a production config knob that could ever ship flipped.
	ManagerFactory func(cfg rtc.Config, self func() string, opener rtc.BlobOpener, out chan<- rtc.Signal) *rtc.Manager
}

// Leg is one node's media signaling half: the subscription, the blob plane's
// Manager, and the pump goroutines between them. Stand returns immediately —
// the plan dials asynchronously, on purpose (see Stand).
type Leg struct {
	deps  Deps
	mgr   *rtc.Manager
	out   chan rtc.Signal
	self  social.Contact
	limit int

	mu  sync.Mutex
	sub *network.Subscription
	// quietReset re-arms the resubscribe watchdog on any inbound signal.
	quietReset chan struct{}
	stopCh     chan struct{} // closed by Stop, read by the pump
	doneCh     chan struct{} // closed when the stand goroutine ends (sub settled or refused)
	stopped    bool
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
	l := &Leg{
		deps:       deps,
		out:        make(chan rtc.Signal, signalBuffer),
		quietReset: make(chan struct{}, 1),
		self:       social.Contact{Node: social.NewNode(deps.SelfPubkey, "")},
		limit:      deps.CandidateLimit,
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

	// The ladder slot is wired in stand(), AFTER the subscription lands
	// — NOT synchronously here. The old wiring installed it in Stand()
	// so a media.get issued between Stand() and the dial's completion
	// ran a who-has into a pump that did not exist yet: the window
	// burned (WhoHasWait), came back ErrNoResponder, and the source
	// stamped the blob's five-minute no-answer cooldown against an
	// attempt that had asked nobody — every later fetch declined
	// instantly, the "fails too quickly" the live session reported
	// (2026-12-06). With ears established first, the pre-stand rung is
	// simply unwired (SetFetch(nil,nil), the source's honest decline),
	// nothing is cooled, and the walk reaches HTTP at once; the first
	// post-dial fetch reaches peers normally.

	l.stopCh = make(chan struct{})
	l.doneCh = make(chan struct{})
	go l.stand()
	return l
}

// subRelays is the live relay set under l.mu (callers hold it). A leg
// whose Subscribe hasn't landed yet — or never did — has no set, which
// the fetch closure reads as "nothing to publish on".
func (l *Leg) subRelays() []string {
	if l.sub == nil {
		return nil
	}
	return l.sub.Relays
}

func (l *Leg) stand() {
	defer close(l.doneCh)
	// A composition-root shutdown can clear the connection manager while this
	// startup goroutine is still settling. That is a stopped leg, not a panic:
	// do not dereference the old pointer after the manager has gone away.
	if l.deps.Conn == nil || l.deps.Source == nil {
		if l.deps.Source != nil {
			l.deps.Source.SetFetch(nil, nil)
		}
		return
	}
	// SignalFilter keeps media handshakes p-tagged to this node and graph-scoped
	// through the same relay planner as other standing subscriptions.
	sub, err := l.deps.Conn.Subscribe(network.SignalFilter(l.deps.SelfPubkey, l.subscriptionKinds()...))
	l.mu.Lock()
	if l.stopped {
		l.mu.Unlock()
		if sub != nil {
			sub.Cancel()
			// Stop may have landed while Subscribe was dialing. Its cancel
			// releases the subscription, but the late dial has already pooled
			// the connection; forget that ownerless relay just as a superseded
			// app pump does, or a concurrently removed pin stays connected.
			for _, id := range sub.Relays {
				l.deps.Conn.ForgetIdle(id)
			}
		}
		l.deps.Source.SetFetch(nil, nil)
		return
	}
	if err != nil {
		l.mu.Unlock()
		var subscribeErr *network.RelaySubscribeError
		if errors.As(err, &subscribeErr) {
			for _, id := range subscribeErr.Attempted {
				l.deps.Conn.ForgetIdle(id)
			}
		}
		log.Printf("Media signaling leg not standing (%v) — this node runs no direct WebRTC media this session\n", err)
		l.deps.Source.SetFetch(nil, nil)
		return
	}
	l.sub = sub
	stop := l.stopCh
	l.mu.Unlock()
	log.Printf("media: signaling leg standing self=%s relays=%v\n",
		shortPubkey(l.deps.SelfPubkey), sub.Relays)

	// The ladder slot wires here, not in Stand(): ears first, then asks
	// (the cold-boot cooldown-burn the move removes — see Stand's
	// comment above).
	l.deps.Source.SetFetch(l.fetchClosure, l.deps.Candidates)

	// Inbound: notes → parse (From from the author, always) → whichever service
	// speaks this note's kind. Parse failures are not logged per note: a
	// non-parsing coordination event is somebody else's junk, and the relay
	// already refused what it could not verify upstream of here.
	go l.routeInbound(sub, stop)

	// Outbound: media signals become signed ephemeral events. A reply rides the
	// relays its request arrived on (the anti-reflection rule carried by
	// Signal.SeenOn); a conversation starter fans to this leg's own subscription
	// relays. No relays at all means no session, logged per dropped signal.
	go l.pumpPlane(plane{
		name:  "Media signal",
		ch:    l.out,
		where: fallbackRelays,
		sign: func(s rtc.Signal) (network.Note, error) {
			return signalTo(s).SignedNote(l.deps.Signer, l.self, time.Now())
		},
	}, sub, stop)
}

// fetchClosure is the ladder slot's ask half, built once at Stand and
// installed by stand() when the subscription lands. The method form
// keeps the closure body readable and testable against the leg state
// it reads.
func (l *Leg) fetchClosure(ctx context.Context, sha, cid string, peers []string) (string, error) {
	// The subscription's live relay set, read per fetch: a zero set
	// means a who-has would be dropped in the pump ("no relays to
	// publish on") and the fetch session would burn its whole
	// WhoHasWait window learning nothing, then hand ErrNoResponder to
	// the source — which cools the blob for five minutes against an
	// attempt that never asked anyone. A mid-session relay drop lands
	// here (Relays changes under the leg); declining with ErrNotExist
	// instead moves the walk to HTTP immediately, no cooldown stamped,
	// and a later fetch re-reads the set.
	l.mu.Lock()
	relays := len(l.subRelays())
	l.mu.Unlock()
	if relays == 0 {
		return "", os.ErrNotExist
	}
	// peers IS the candidate set: the source built it (capability view,
	// author hint first). Re-deriving here dropped the author hint —
	// the one candidate a cold view still has (live 2026-11-22: a post
	// image with a known author fetched against an empty roster and
	// "candidates=0"). The leg only trims and logs.
	if len(peers) > l.limit {
		peers = peers[:l.limit]
	}
	path, err := l.mgr.Fetch(ctx, sha, cid, peers)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		ids := make([]string, 0, len(peers))
		for _, peer := range peers {
			ids = append(ids, shortPubkey(peer))
		}
		slog.Warn("media: webrtc tier failed",
			"phase", FailurePhase(err), "sha256", shortSHA(sha),
			"candidates", len(peers), "candidate_peers", ids, "err", err)
	}
	return path, err
}

// resubscribeQuiet is how long the leg tolerates zero inbound signals
// before deciding the standing REQ is dead. A relay can drop a
// subscription server-side without closing the client's websocket —
// the channel stays open, nothing arrives, and the client sees no
// error at all. Live 2026-11-23: the holder stood 4 REQs and received
// ZERO signals for 50 minutes while fetchers' who-hases were accepted
// by the same relays — the wasm's fetcher then read "no responder" for
// a blob the holder demonstrably held. The pump's watermark machinery
// covers the coordination plane; the media leg had nothing.
const resubscribeQuiet = 10 * time.Minute

// inboundSeen stamps the quiet-window clock: any inbound signal proves
// the standing REQ is alive, so the watchdog's next tick re-arms.
func (l *Leg) inboundSeen() {
	select {
	case l.quietReset <- struct{}{}:
	default:
	}
}

// resubscribeWatchdog re-issues the signaling REQ after a quiet window:
// the inbound dispatcher touches the clock, so any signal resets it.
// Re-REQ is one filter per relay per window — cheap against the
// alternative, where a fetcher's whole handshake dies because the
// holder's ears went deaf.
func (l *Leg) resubscribeWatchdog(stop <-chan struct{}) {
	timer := time.NewTimer(resubscribeQuiet)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-l.quietReset:
			timer.Reset(resubscribeQuiet)
		case <-timer.C:
			l.mu.Lock()
			old := l.sub
			dead := l.stopped
			l.mu.Unlock()
			if old == nil || dead {
				return
			}
			log.Printf("media: signaling REQ quiet %s — re-subscribing self=%s\n",
				resubscribeQuiet, shortPubkey(l.deps.SelfPubkey))
			old.Cancel()
			l.stand()
			return
		}
	}
}

// subscriptionKinds lists the media signaling kind after the event peer
// plane's retirement; media ticket 05 owns any future swarming vocabulary.
func (l *Leg) subscriptionKinds() []int {
	return []int{network.KindMediaSignal}
}

// routeInbound drains the media signaling subscription until the leg stops or
// the subscription closes. Raw arrival and stream end are logged because a
// silent subscription otherwise makes "relay did not deliver" indistinguishable
// from "the event arrived but failed to parse".
func (l *Leg) routeInbound(sub *network.Subscription, stop <-chan struct{}) {
	for {
		select {
		case note, ok := <-sub.Notes:
			if !ok {
				log.Printf("media: signaling stream ended self=%s relays=%v\n",
					shortPubkey(l.deps.SelfPubkey), sub.Relays)
				return
			}
			// Any inbound signal resets the resubscribe watchdog: the
			// quiet window exists to catch a DEAD subscription, and a
			// live one must not be torn down mid-handshake.
			l.inboundSeen()
			log.Printf("media: signaling event observed kind=%d from=%s relays=%v\n",
				note.Kind, shortPubkey(note.Author.Node.Pubkey), note.SeenOn)
			l.dispatch(note)
		case <-stop:
			log.Printf("media: signaling loop stopped self=%s relays=%v\n",
				shortPubkey(l.deps.SelfPubkey), sub.Relays)
			return
		}
	}
}

// dispatch accepts only the media signaling vocabulary subscribed by this leg.
// Other kinds and malformed payloads are ignored rather than guessed at.
// Every valid signal is logged with enough identity to say "that client sent
// this" without dumping full pubkeys or blob hashes into the log.
func (l *Leg) dispatch(note network.Note) {
	switch note.Kind {
	case network.KindMediaSignal:
		// Ticket 14's decrypt: the 1-1 ops arrive as NIP-44 ciphertext.
		// Undecryptable (wrong key, a plaintext reader on an encrypted
		// event) is the spec's ignore-never-error posture.
		dec, _ := l.deps.Signer.(network.SignalEncryptor)
		plain, ok := network.DecryptMediaSignal(dec, note)
		if !ok {
			// A p-scoped leg should only see events addressed to this
			// node, so an undecryptable one is rare enough to be worth a
			// visible diagnostic rather than a debug-only silent drop.
			log.Printf("media: signaling event undecryptable self=%s from=%s relays=%v\n",
				shortPubkey(l.deps.SelfPubkey), shortPubkey(note.Author.Node.Pubkey), note.SeenOn)
			return
		}
		ms, valid := network.ParseMediaSignal(plain)
		if !valid {
			log.Printf("media: signaling event not parseable self=%s from=%s relays=%v\n",
				shortPubkey(l.deps.SelfPubkey), shortPubkey(note.Author.Node.Pubkey), note.SeenOn)
			return
		}
		slog.Info("media: signal received",
			"op", ms.Op,
			"from", shortPubkey(ms.From),
			"sha256", shortSHA(ms.SHA256),
			"handle", ms.Handle,
			"relays", plain.SeenOn)
		l.mgr.Ingest(signalFrom(ms, plain.SeenOn))
	}
}

// plane is the media leg's outbound direction: its signal channel, signer,
// publish-set selection, and logging label.
type plane struct {
	name  string
	ch    <-chan rtc.Signal
	where func(sig rtc.Signal, subRelays []string) []string
	sign  func(rtc.Signal) (network.Note, error)
}

// pumpPlane publishes media signals. sub is read per emission and not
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
			if sig.Op == rtc.OpWhoHas {
				to := make([]string, 0, len(sig.To))
				for _, peer := range sig.To {
					to = append(to, shortPubkey(peer))
				}
				log.Printf("media: who-has publishing sha256=%s to=%v relays=%v\n",
					shortSHA(sig.SHA256), to, relays)
			}
			note, err := p.sign(sig)
			if err != nil {
				log.Printf("%s %s unsigned, dropped: %v\n", p.name, sig.Op, err)
				continue
			}
			if sig.Op == rtc.OpWhoHas {
				log.Printf("media: who-has signed id=%s p=%v x=%s handle=%s\n",
					shortSHA(note.ID), note.Mentions, shortSHA(sig.SHA256), sig.Handle)
			}
			if err := l.deps.Conn.Fulfill([]network.Note{note}, relays); err != nil {
				// The SeenOn relays refused the whole batch — the live
				// finding: one relay's editorial publish policy ("pubkey
				// is not in our web of trust") severed the reply set and
				// with it the entire session's ICE exchange, because a
				// reply rode ONLY the request's provenance. Escalate to
				// this leg's own subscription relays — the same set a
				// conversation starter already uses; correlation is by
				// handle, so cross-relay delivery is sound, and the
				//WoT's ranking role stays where the owner put it: the
				// serve queue, not the signaling plane.
				escalated := make([]string, 0, len(sub.Relays))
				for _, relay := range sub.Relays {
					duplicate := false
					for _, tried := range relays {
						if relay == tried {
							duplicate = true
							break
						}
					}
					if !duplicate {
						escalated = append(escalated, relay)
					}
				}
				if len(escalated) == 0 {
					log.Printf("%s %s not delivered: %v\n", p.name, sig.Op, err)
					continue
				}
				log.Printf("%s %s escalate relays=%v after %v\n", p.name, sig.Op, escalated, err)
				if err := l.deps.Conn.Fulfill([]network.Note{note}, escalated); err != nil {
					log.Printf("%s %s not delivered: %v\n", p.name, sig.Op, err)
				} else if sig.Op == rtc.OpWhoHas {
					log.Printf("media: who-has published relays=%d\n", len(escalated))
				}
			} else if sig.Op == rtc.OpWhoHas {
				log.Printf("media: who-has published relays=%d\n", len(relays))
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
	l.mu.Unlock()
	if sub != nil {
		sub.Cancel()
	}
}

// fallbackRelays decides where one outbound signal may be published.
// A reply rides the relays its request arrived on — the anti-reflection
// rule, and if that provenance is empty there is no honest answer to
// "where does this response go", so it drops rather than guesses. A
// who-has is the fetcher's own conversation starter: it saw nothing yet,
// and this leg's subscription relays are exactly where an answer could
// come back from, which makes them the right (and only) publish set.
// A fetcher's end{failed} after a no-responder timeout is the same
// fetcher-initiated cleanup, so it may ride that same subscription set;
// a responder's end always has the request's SeenOn provenance.
func fallbackRelays(sig rtc.Signal, subRelays []string) []string {
	if len(sig.SeenOn) > 0 {
		return sig.SeenOn
	}
	if sig.Op != rtc.OpWhoHas &&
		!(sig.Op == rtc.OpEnd && sig.Reason == rtc.EndFailed) {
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
		Chunks: append([]chunking.Piece(nil), ms.Chunks...),
		SDP:    ms.SDP,
		Reason: ms.Reason,
		SeenOn: append([]string(nil), seenOn...),
	}
	s.Ices = candidatesFrom(ms.Candidates)
	return s
}

// candidatesFrom and candidatesTo map the gathering pass between the
// wire shape and the transport shape. Both planes carry candidates, so
// they share these two: an ICE field added to one and not the other
// would not be a compile error or a failed test in either package,
// just a candidate that arrives with its sdpMid missing and a pair
// that silently never connects.
func candidatesFrom(cs []network.SignalCandidate) []rtc.IceCandidate {
	if len(cs) == 0 {
		return nil
	}
	out := make([]rtc.IceCandidate, len(cs))
	for i, c := range cs {
		out[i] = rtc.IceCandidate{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
	}
	return out
}

// candidatesTo is candidatesFrom's other direction.
func candidatesTo(ices []rtc.IceCandidate) []network.SignalCandidate {
	if len(ices) == 0 {
		return nil
	}
	out := make([]network.SignalCandidate, len(ices))
	for i, c := range ices {
		out[i] = network.SignalCandidate{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
	}
	return out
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
		Chunks:     append([]chunking.Piece(nil), s.Chunks...),
		Recipients: append([]string(nil), s.To...),
	}
	ms.Candidates = candidatesTo(s.Ices)
	return ms
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func shortPubkey(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
