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

// startWebrtcTier stands the leg. candidates is the swarm module's
// live friend view (nil under nop2p, where the rung declines unseen
// and the media walk never notices it exists); the STUN list defaults
// to relayleg's public three unless config overrides it.
//
// Events use the relay want-list protocol; this tier carries media blob bytes only.
func startWebrtcTier(signer network.SignerOfEvents, selfPub string, mediaMod *media.Media, src *media.WebRTCSource, candidates func(context.Context, string) []string, config engineConfigSpec) {
	iceServers := relayleg.DefaultIceServers
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.StunUrls) > 0 {
		iceServers = config.MediaWebrtc.StunUrls
	}
	// Ticket 07's TURN fallback: appended after the STUN list, so ICE
	// prefers direct paths and only pairs direct ICE cannot serve fall
	// through to the relay. An empty list is the pre-ticket posture.
	if config.MediaWebrtc != nil {
		iceServers = append(append([]string(nil), iceServers...), config.MediaWebrtc.TurnUrls...)
	}
	netWebrtcLeg = relayleg.Stand(relayleg.Deps{
		Conn:           netConn,
		Signer:         signer,
		SelfPubkey:     selfPub,
		Media:          mediaMod,
		Source:         src,
		Candidates:     candidates,
		Config:         rtc.Config{IceServers: iceServers, ChunkStore: mediaMod.Chunks()},
		ManagerFactory: rtcManagerFactory,
	})
	// wireServePolicy attaches its gate below, after this leg and its input
	// ranker both exist. Do not construct a second welcome meter here: the
	// relay-content and chunk byte ledgers have to be literally the same one.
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
