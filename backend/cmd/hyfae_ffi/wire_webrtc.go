//go:build !nowebrtc

package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"os"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// This file is ADR 0038's composition seam: the place where the relay
// plane (kind 21006 events over the pooled relays), the rtc package
// (sessions, framing, pion), and the media module (store, ladder slot)
// meet. Nothing here is policy the tiers could not enforce themselves —
// but the wiring is a composition decision, exactly the ladder-order
// and the budget are, which is why it lives in this root and not in a
// module.
//
// The default is ON: the owner's cohort ships with direct media, and
// the off-switch (config.mediaWebrtc.enabled=false, or a -tags
// nowebrtc build) makes the tier absent rather than disabled — no
// ladder slot, no subscription, no announce — so a switched-off node is
// byte-for-byte the pre-feature node on the wire.

// webrtcCandidateLimit bounds the who-has's p-tag set. The candidate
// list is already friend-scoped (LivePeerPubs); this cap bounds the
// privacy surface per ask — relays learn "this node might fetch blob X
// from these ≤16 friends", not from everybody it has ever met. The NIP
// answers at most MAX_SERVERS=2 anyway; the rest hear the choose's
// cancellation.
const webrtcCandidateLimit = 16

// defaultWebrtcIceServers is the no-TURN STUN list (ADR 0038's owner
// decision: public STUN yes, relay fallback never): enough for peers to
// discover their public reflexive addresses — "the service that shows
// how our address looks from outside" — while a pair behind two
// symmetric NATs simply falls through to HTTP, silently and measured.
// PeerTube's shape, kept honest: these three are ordinary public STUN
// servers, not availability commitments.
var defaultWebrtcIceServers = []string{
	"stun:stun.l.google.com:19302",
	"stun:stun1.l.google.com:19302",
	"stun:stun.framalab.org:3478",
}

// rtcManagerFactory exists so a harness can stand a Manager with test
// timings (the peerDialer pattern); production reads rtc.New directly.
var rtcManagerFactory = rtc.New

// webrtc leg state, owned by lifecycleMu the same way netSub/netFul are
// (see startBackfill's cycle-identity comment): the standing
// subscription and the pumps' stop channel, nil'd by stopWebrtcTier on
// shutdown or re-init.
var (
	netRtcSub     *network.Subscription
	netRtcLegStop chan struct{}
)

// webrtcTierEnabled resolves the config's three-state answer: absent
// section or absent flag both mean the default — on. The stub twin in
// wire_webrtc_stub.go answers false unconditionally, which is how a
// nowebrtc build keeps the ladder, the leg, and the wire identical to a
// pre-feature node.
func webrtcTierEnabled(config engineConfigSpec) bool {
	if config.MediaWebrtc == nil || config.MediaWebrtc.Enabled == nil {
		return true
	}
	return *config.MediaWebrtc.Enabled
}

// startWebrtcTier stands the relay-signaled WebRTC media tier: the
// manager (whose opener is the media store's own serve path, so
// "share what you fetch" now includes bytes that arrived over HTTP),
// the ladder slot's closures, and the 21006 leg over the pooled relays.
//
// The leg stands in a deferred goroutine, like the wantlist responder
// startBackfill defers: netConn.Subscribe dials its whole plan before
// it returns, and inline it would double the app's cold start behind
// hy_init. The plan is graph relays plus pinned; and like every
// subscription here, an empty plan falls back inside Subscribe itself
// to pinned + bootstrap — a day-zero install still stands ears, which
// is who-has riding the fallback fleet exactly as the wantlist
// broadcast does. Only when every dial fails (an offline machine, or a
// test engine whose relays are all unreachable) does Subscribe error;
// then the ladder slot is uninstalled again (src.SetFetch(nil, nil)
// makes the rung decline with os.ErrNotExist, and the walk is the
// pre-feature walk) and the one log line says so. That failed-dial
// background attempt is the same category of noise the wantlist
// responder already makes from ffi's hermetic tests — nothing this leg
// adds to it.
//
// Emission is signed at the seam (SignedNote — the change-3 doctrine:
// wssConn carries, never transcodes, and ephemeral kinds get no retry),
// and every reply flows only to the relays its request was seen on,
// the who-has alone fanning to the leg's own subscription relays.
func startWebrtcTier(signer network.SignerOfEvents, selfPub string, mediaMod *media.Media, src *media.WebRTCSource, candidates func(context.Context, string) []string, config engineConfigSpec) {
	iceServers := defaultWebrtcIceServers
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.StunUrls) > 0 {
		iceServers = config.MediaWebrtc.StunUrls
	}
	selfContact := social.Contact{Node: social.NewNode(selfPub, "")}
	out := make(chan rtc.Signal, 64)
	mgr := rtcManagerFactory(rtc.Config{IceServers: iceServers}, func() string { return selfPub }, mediaMod.OpenServe, out)

	// The ladder slot: candidates capped for the wire, and one
	// diagnostics entry per failed attempt — the ADR's promise that the
	// silent fall-through is at least observable in the log. ErrNotExist
	// stays silent on purpose: "unwired / nobody known" is not a
	// failure worth a warn per media.get.
	src.SetFetch(func(ctx context.Context, sha, cid string, peers []string) (string, error) {
		if len(peers) > webrtcCandidateLimit {
			peers = peers[:webrtcCandidateLimit]
		}
		path, err := mgr.Fetch(ctx, sha, cid, peers)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("media: webrtc tier failed",
				"phase", webrtcFailurePhase(err), "sha256", shortSHA(sha), "err", err)
		}
		return path, err
	}, candidates)

	connRef := netConn
	go func() {
		sub, err := netConn.Subscribe(network.Filter{
			Kinds:       []int{network.KindMediaSignal},
			TagValues:   map[string][]string{"p": {selfPub}},
			GraphScoped: true,
		})
		if err != nil {
			log.Printf("Media signaling leg not standing (%v) — this node runs no direct WebRTC media this session\n", err)
			src.SetFetch(nil, nil)
			return
		}
		lifecycleMu.Lock()
		if netConn != connRef {
			lifecycleMu.Unlock()
			sub.Cancel()
			src.SetFetch(nil, nil)
			return
		}
		netRtcSub = sub
		netRtcLegStop = make(chan struct{})
		stop := netRtcLegStop
		lifecycleMu.Unlock()

		// Inbound: 21006 notes → parse (From from the author, always) →
		// the manager. Parse failures are not logged per note: a
		// non-parsing 21006 is somebody else's junk, and the relay
		// already refused what it could not verify upstream of here.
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
					mgr.Ingest(rtcSignalFrom(ms, note.SeenOn))
				case <-stop:
					return
				}
			}
		}()

		// Outbound: signals → signed ephemeral events. A reply rides the
		// relays its request arrived on (the NIP-HR anti-reflection rule
		// the manager already carries in Signal.SeenOn); a who-has —
		// which saw nothing yet — fans to this leg's own subscription
		// relays, the relays where an answer could possibly reach us.
		// No relays at all means no session, said once per signal
		// because a dropped who-has is a declined fetch, not a mystery.
		go func() {
			for {
				select {
				case sig := <-out:
					relays := sig.SeenOn
					if len(relays) == 0 {
						relays = sub.Relays
					}
					if len(relays) == 0 {
						log.Printf("Media signal %s dropped: this leg stands on no relay\n", sig.Op)
						continue
					}
					note, err := mediaSignalFrom(sig).SignedNote(signer, selfContact, time.Now())
					if err != nil {
						log.Printf("Media signal %s unsigned, dropped: %v\n", sig.Op, err)
						continue
					}
					if err := netConn.Fulfill([]network.Note{note}, relays); err != nil {
						log.Printf("Media signal %s not delivered: %v\n", sig.Op, err)
					}
				case <-stop:
					return
				}
			}
		}()
	}()
}

// stopWebrtcTier tears the leg down. Called from shutdownLocked under
// lifecycleMu — the same lock the stand-up takes for its cycle-identity
// check, so a leg mid-Subscribe and a shutdown never race over who owns
// the subscription. In-flight transfer sessions are not killed here:
// each is bounded by its own FetchCap/ServeTTL and closes its pion
// state on its own, which is the same drain-not-kill shape the queue
// and healer leave behind.
func stopWebrtcTier() {
	if netRtcLegStop != nil {
		close(netRtcLegStop)
		netRtcLegStop = nil
	}
	if netRtcSub != nil {
		netRtcSub.Cancel()
		netRtcSub = nil
	}
}

// webrtcFailurePhase classifies a Fetch error into the ADR's four
// diagnostic phases for the one-entry-per-attempt slog.Warn. Best
// effort by construction — the rtc package's error strings are ours and
// pinned by its tests — and anything unrecognised lands in "transfer"
// rather than lying about being something else.
func webrtcFailurePhase(err error) string {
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

// rtcSignalFrom turns a parsed inbound event into the manager's view;
// SeenOn comes from the Note's transient provenance, never the payload
// (a signaling event naming its own delivery relays is exactly the
// reflection hole the anti-reflection rule closes).
func rtcSignalFrom(ms network.MediaSignal, seenOn []string) rtc.Signal {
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

// mediaSignalFrom is the outbound direction: an rtc.Signal becomes the
// event whose SignedNote the pump signs and fans out.
func mediaSignalFrom(s rtc.Signal) network.MediaSignal {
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
