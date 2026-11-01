//go:build !nowebrtc

package main

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// This file is ADR 0038's ship-decision half of the composition seam:
// resolve the config's three states, give the ladder its rung, and
// stand (then stop) the leg. The leg itself — subscription, pumps,
// signing, conversions — is pkg/rtc/relayleg, shared verbatim with the
// hyfsim fabric so the proof runs the app's wiring and not a copy of
// it.
//
// The default is ON: the owner's cohort ships with direct media, and
// the off-switch (config.mediaWebrtc.enabled=false, or a -tags
// nowebrtc build) makes the tier absent rather than disabled — no
// ladder slot, no subscription — so a switched-off node is
// byte-for-byte the pre-feature node on the wire.

// rtcManagerFactory exists so a harness can stand a Manager with test
// timings (the peerDialer pattern); production reads rtc.New directly.
var rtcManagerFactory = rtc.New

// netWebrtcLeg is this Init cycle's leg, nil'd by stopWebrtcTier on
// shutdown or re-init (the lifecycleMu holder, shutdownLocked, owns the
// pointer; relayleg.Leg.Stop is idempotent and race-safe against its
// own stand, so no cycle-identity dance is needed here).
var netWebrtcLeg *relayleg.Leg

// webrtcTierEnabled resolves the config's three-state answer: absent
// section or absent enabled flag both mean the default — on. The stub
// twin in wire_webrtc_stub.go answers false unconditionally, which is
// how a nowebrtc build keeps the ladder, the leg, and the wire
// identical to a pre-feature node.
func webrtcTierEnabled(config engineConfigSpec) bool {
	if config.MediaWebrtc == nil || config.MediaWebrtc.Enabled == nil {
		return true
	}
	return *config.MediaWebrtc.Enabled
}

// peerPlaneEnabled resolves the peer plane's three-state answer: an absent
// section or an absent flag both mean the default, ON — the same shape as
// webrtcTierEnabled and servingGateEnabled, for the same reason (a shipped
// behaviour gets an escape hatch, not an opt-in a fresh node must discover).
//
// It also answers false whenever the media tier itself is off, and that is not a
// convenience: the peer plane rides the SAME leg, whose 21006/21008 subscription,
// ICE posture and pumps are all built by relayleg.Stand. A "peer plane on, media
// tier off" configuration has no implementation, and inventing one would mean
// either a leg standing with no blob plane or two subscriptions where the design
// says one. The consequence is deliberate and load-bearing: switching the media
// tier off also silences this node's kind-11003 announcement, because
// SetPeerPlaneEnabled reads this answer and the announcement is not published on a
// plane that does not stand (an announcement is an invitation to spend a hop).
func peerPlaneEnabled(config engineConfigSpec) bool {
	if !webrtcTierEnabled(config) {
		return false
	}
	if config.MediaWebrtc == nil || config.MediaWebrtc.PeerPlane == nil {
		return true
	}
	return *config.MediaWebrtc.PeerPlane
}

// startWebrtcTier stands the leg. candidates is the swarm module's
// live friend view (nil under nop2p, where the rung declines unseen
// and the media walk never notices it exists); the STUN list defaults
// to relayleg's public three unless config overrides it.
//
// pp is the peer plane's word (relays-as-trackers ticket 04d): with pp.enabled the
// same leg also grows 21008 ears, hands its dialer to a session pool, and installs
// the direct fetcher on the Backfill; without it this is the media leg ADR 0038
// shipped, byte for byte. The pool is a local rather than a cycle global because
// nothing outside that composition holds it — the leg and the fetcher it installs
// are the two references, and both are torn down with the cycle.
func startWebrtcTier(signer network.SignerOfEvents, selfPub string, mediaMod *media.Media, src *media.WebRTCSource, candidates func(context.Context, string) []string, config engineConfigSpec, pp peerPlaneSpec) {
	iceServers := relayleg.DefaultIceServers
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.StunUrls) > 0 {
		iceServers = config.MediaWebrtc.StunUrls
	}
	args := relayleg.PeerPlaneDeps{
		Deps: relayleg.Deps{
			Conn:           netConn,
			Signer:         signer,
			SelfPubkey:     selfPub,
			Media:          mediaMod,
			Source:         src,
			Candidates:     candidates,
			Config:         rtc.Config{IceServers: iceServers},
			ManagerFactory: rtcManagerFactory,
		},
	}
	if pp.enabled {
		args.Pool = network.NewPeerManager()
		// The Fulfiller's own three, so one stranger spends one window
		// (netServe's note, and PeerDeps.Serve's, both say why this is not a
		// detail).
		args.Serving = relayleg.Serving{
			Source: pp.serving.source,
			Policy: pp.serving.policy,
			Meter:  pp.serving.meter,
		}
		args.View = pp.view
		args.Backfill = pp.backfill
		if pp.rank != nil {
			// A typed-nil check: *PeerRanker.Score is nil-safe, so passing an
			// absent ranker would work — and would then rank every candidate at
			// zero, which is a sort by pubkey with a measurement's name.
			args.Score = pp.rank.Score
		}
	}
	netWebrtcLeg, _ = relayleg.StandPeerPlane(args)
}

// stopWebrtcTier tears the leg down with the other network halves.
// Called from shutdownLocked before netConn.DisconnectAll: the leg
// publishes through netConn, and its in-flight transfer sessions each
// bound themselves (FetchCap/ServeTTL) — drain, not kill.
func stopWebrtcTier() {
	if netWebrtcLeg != nil {
		netWebrtcLeg.Stop()
		netWebrtcLeg = nil
	}
}
