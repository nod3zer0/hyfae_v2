//go:build !nowebrtc

package main

import (
	"context"
	"encoding/json"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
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

// defaultTurnServers is the out-of-the-box TURN fallback (media-webrtc
// ticket 09's posture amendment in practice): cross-network pairs —
// phone on mobile data against a NAT'd desktop — need a relayed path
// when direct ICE fails, and the public metered.ca open relay is the
// standard free default (published credentials, multi-port). The
// owner's own coturn overrides this via mediaWebrtc.turnUrls the
// moment one is deployed; third-party relayed media is the trade the
// default makes, and the config field is the way out.
var defaultTurnServers = []string{
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:80?transport=udp",
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:80?transport=tcp",
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:443?transport=udp",
	"turn:openrelayproject:openrelayproject@openrelay.metered.ca:443?transport=tcp",
}

// defaultBlossomServer is the out-of-the-box BUD-02 mirror: put
// fan-out uploads composer-created attachments there, the post's imeta
// carries the URL, and a plain Nostr client (or a node whose webrtc
// tier declined) fetches the bytes through it. NIP-98 authorization
// means the upload is signed by the node's own identity — the server
// never sees a passphrase.
const defaultBlossomServer = "https://cdn.hzrd149.com"

// startWebrtcTier stands the leg. candidates is the swarm module's
// live friend view (nil under nop2p, where the rung declines unseen
// and the media walk never notices it exists); the STUN list defaults
// to relayleg's public three unless config overrides it.
//
// Events use the relay want-list protocol; this tier carries media blob bytes only.
func startWebrtcTier(signer network.SignerOfEvents, selfPub string, mediaMod *media.Media, src *media.WebRTCSource, candidates func(context.Context, string) []string, config engineConfigSpec, store repository.Store) {
	iceServers := relayleg.DefaultIceServers
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.StunUrls) > 0 {
		iceServers = config.MediaWebrtc.StunUrls
	}
	// Ticket 07's TURN fallback: appended after the STUN list, so ICE
	// prefers direct paths and only pairs direct ICE cannot serve fall
	// through to the relay. Resolution order: the reader's persisted
	// override (settings table, via the transport.set op), then the
	// built-in default TURN servers (cross-network pairs out of the
	// box); the fabric harness overrides the manager factory wholesale,
	// so its loopback posture is unaffected.
	if config.MediaWebrtc != nil && len(config.MediaWebrtc.TurnUrls) > 0 {
		iceServers = append(append([]string(nil), iceServers...), config.MediaWebrtc.TurnUrls...)
	} else if store != nil {
		if v, err := store.Settings().Get(context.Background(), "media.turnUrls"); err == nil && strings.TrimSpace(v) != "" {
			var turn []string
			if json.Unmarshal([]byte(v), &turn) == nil && len(turn) > 0 {
				iceServers = append(append([]string(nil), iceServers...), turn...)
			} else {
				iceServers = append(append([]string(nil), iceServers...), defaultTurnServers...)
			}
		} else {
			iceServers = append(append([]string(nil), iceServers...), defaultTurnServers...)
		}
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
