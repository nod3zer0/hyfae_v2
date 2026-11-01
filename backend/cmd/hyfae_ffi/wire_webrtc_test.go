//go:build !nowebrtc

package main

import "testing"

// The ship posture in three assertions: the tier's default is ON (the
// cohort decision, written down as a test so no future "safer default"
// flip goes unnoticed), and each explicit answer is honored. The leg's
// wire behavior is relayleg's tests plus the hyfsim fabric proof.

func TestWebrtcTierEnabledThreeStates(t *testing.T) {
	if !webrtcTierEnabled(engineConfigSpec{}) {
		t.Fatal("absent section must default ON (cohort ship posture)")
	}
	off := false
	on := true
	if !webrtcTierEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{}}) {
		t.Fatal("absent enabled flag must default ON")
	}
	if webrtcTierEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{Enabled: &off}}) {
		t.Fatal("enabled:false requested OFF but got ON")
	}
	if !webrtcTierEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{Enabled: &on}}) {
		t.Fatal("enabled:true ignored")
	}
}

// TestPeerPlaneEnabledThreeStates is the same ship posture for the direct event
// fetch plane (relays-as-trackers ticket 04d), plus the one relation the flag does
// NOT own.
//
// The last two rows are the ones worth their keep. peerPlane is a sub-flag, so a
// reader could reasonably expect it to be independent of enabled — and it is not,
// because the plane rides the media leg: a leg with no blob plane does not exist,
// and neither do its 21008 ears. What follows from that is the sentence the test
// pins, because it is also a disclosure rule: turning the media tier off silences
// this node's kind-11003 announcement, so a user who disables WebRTC is not left
// with a public event inviting strangers to dial a node that stopped listening.
func TestPeerPlaneEnabledThreeStates(t *testing.T) {
	off := false
	on := true
	if !peerPlaneEnabled(engineConfigSpec{}) {
		t.Fatal("absent section must default the peer plane ON")
	}
	if !peerPlaneEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{}}) {
		t.Fatal("absent peerPlane flag must default ON")
	}
	if peerPlaneEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{PeerPlane: &off}}) {
		t.Fatal("peerPlane:false requested OFF but got ON")
	}
	if !peerPlaneEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{PeerPlane: &on, Enabled: &on}}) {
		t.Fatal("peerPlane:true ignored")
	}
	if peerPlaneEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{Enabled: &off, PeerPlane: &on}}) {
		t.Fatal("peerPlane ON on a node whose WebRTC tier is OFF — no leg stands, so nothing could answer the dial this announces")
	}
	if peerPlaneEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{Enabled: &off}}) {
		t.Fatal("the default ON leaked past a tier that is off")
	}
}
