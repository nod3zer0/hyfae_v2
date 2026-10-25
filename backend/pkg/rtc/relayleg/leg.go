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
}

// Leg is one node's standing media-signaling half: the subscription,
// the manager, and the two pump goroutines between them. Stand returns
// immediately — the plan dials asynchronously, on purpose (see Stand).
type Leg struct {
	deps  Deps
	mgr   *rtc.Manager
	out   chan rtc.Signal
	self  social.Contact
	limit int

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
	l := &Leg{
		deps:  deps,
		out:   make(chan rtc.Signal, 64),
		self:  social.Contact{Node: social.NewNode(deps.SelfPubkey, "")},
		limit: deps.CandidateLimit,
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

func (l *Leg) stand() {
	defer close(l.doneCh)
	sub, err := l.deps.Conn.Subscribe(network.Filter{
		Kinds:       []int{network.KindMediaSignal},
		TagValues:   map[string][]string{"p": {l.deps.SelfPubkey}},
		GraphScoped: true,
	})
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

	// Inbound: 21006 notes → parse (From from the author, always) →
	// the manager. Parse failures are not logged per note: a
	// non-parsing 21006 is somebody else's junk, and the relay already
	// refused what it could not verify upstream of here.
	go func() {
		for {
			select {
			case note, ok := <-sub.Notes:
				if !ok {
					return
				}
				ms, valid := network.ParseMediaSignal(note)
				if !valid {
					continue
				}
				l.mgr.Ingest(signalFrom(ms, note.SeenOn))
			case <-stop:
				return
			}
		}
	}()

	// Outbound: signals → signed ephemeral events. A reply rides the
	// relays its request arrived on (the NIP-HR anti-reflection rule
	// the manager already carries in Signal.SeenOn); a who-has — which
	// saw nothing yet — fans to this leg's own subscription relays, the
	// relays where an answer could possibly reach us. No relays at all
	// means no session, said per signal because a dropped who-has is a
	// declined fetch, not a mystery.
	go func() {
		for {
			select {
			case sig := <-l.out:
				relays := fallbackRelays(sig, sub.Relays)
				if len(relays) == 0 {
					log.Printf("Media signal %s dropped: no relays to publish on (replies ride the request's provenance)\n", sig.Op)
					continue
				}
				note, err := signalTo(sig).SignedNote(l.deps.Signer, l.self, time.Now())
				if err != nil {
					log.Printf("Media signal %s unsigned, dropped: %v\n", sig.Op, err)
					continue
				}
				if err := l.deps.Conn.Fulfill([]network.Note{note}, relays); err != nil {
					log.Printf("Media signal %s not delivered: %v\n", sig.Op, err)
				}
			case <-stop:
				return
			}
		}
	}()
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
	if ms.Candidate != nil {
		s.Ice = &rtc.IceCandidate{
			Candidate:     ms.Candidate.Candidate,
			SDPMid:        ms.Candidate.SDPMid,
			SDPMLineIndex: ms.Candidate.SDPMLineIndex,
		}
	}
	return s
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
