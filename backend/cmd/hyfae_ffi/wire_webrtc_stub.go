//go:build nowebrtc

package main

import (
	"context"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The nowebrtc twin of wire_webrtc.go: the tier is absent, not disabled.
// webrtcTierEnabled answers false whatever the config asks, so the
// composition root never hands the ladder a webrtc rung and never
// stands the 21006 leg — this build's wire behavior is identical to a
// pre-ADR-0038 node, which is the whole point of shipping the tier
// default-on: the escape hatch is a build tag, and a tagged build must
// be trustworthy as "the old node, plus everything since".
//
// When a config explicitly asks for a tier this build cannot have,
// that's said once, at boot, in the log — recorded, not silent (the
// ticket-02 ship-posture rule).

func webrtcTierEnabled(config engineConfigSpec) bool {
	if config.MediaWebrtc != nil && config.MediaWebrtc.Enabled != nil && *config.MediaWebrtc.Enabled {
		log.Printf("media: webrtc tier requested but this build excludes it (-tags nowebrtc) — media falls back to HTTP as before\n")
	}
	return false
}

// peerPlaneEnabled answers false whatever the config asks, for the same reason
// its twin above answers false for the tier: the peer plane rides the leg this
// build does not have. An explicit request is recorded once rather than dropped,
// and it is the announcement that matters here — a user who set peerPlane true
// and is running a nowebrtc build should be able to find out from the log why no
// kind-11003 is going out.
func peerPlaneEnabled(config engineConfigSpec) bool {
	if config.MediaWebrtc != nil && config.MediaWebrtc.PeerPlane != nil && *config.MediaWebrtc.PeerPlane {
		log.Printf("peers: direct event fetch requested but this build excludes WebRTC (-tags nowebrtc) — this node announces nothing and dials nobody\n")
	}
	return false
}

// startWebrtcTier keeps the composition root build-neutral; unreachable
// while webrtcTierEnabled answers false, and inert if ever called. The
// peer-plane spec is accepted and ignored for the same reason: the honest
// answer to "stand the peer plane" in a binary with no pion is no, not a
// call site that has to know which twin it is talking to.
func startWebrtcTier(_ network.SignerOfEvents, _ string, _ *media.Media, _ *media.WebRTCSource, _ func(context.Context, string) []string, _ engineConfigSpec, _ peerPlaneSpec) {
}

func stopWebrtcTier() {}
