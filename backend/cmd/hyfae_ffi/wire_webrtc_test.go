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
