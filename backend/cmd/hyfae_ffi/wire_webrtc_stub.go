//go:build nowebrtc

package main

import (
	"context"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/rtc/relayleg"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// netWebrtcLeg mirrors wire_webrtc.go's declaration for this build:
// always nil, because startWebrtcTier is inert here. wire_coordination
// and the composition root read it build-neutrally, so the variable
// must exist in both shapes.
var netWebrtcLeg *relayleg.Leg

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

// startWebrtcTier keeps the composition root build-neutral; unreachable
// while webrtcTierEnabled answers false, and inert if ever called. The
// repository param exists so both build shapes share one call site.
func startWebrtcTier(_ network.SignerOfEvents, _ string, _ *media.Media, _ *media.WebRTCSource, _ func(context.Context, string) []string, _ engineConfigSpec, _ repository.Store) {
}

func stopWebrtcTier() {}
