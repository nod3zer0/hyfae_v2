//go:build nowebrtc

package main

import "testing"

// The nowebrtc build's answer, pinned for the one consequence that reaches the
// wire: this build must not announce a peer plane it does not have.
//
// The tier's own answer is the pre-ADR-0038 posture and has been tested by the
// absence of a leg for as long as the tag existed. The peer plane adds something
// new — a published kind-11003 that invites a stranger to spend a hop dialling us —
// so "the tag implies no announcement" is now a claim with a victim, and it lives in
// this file because the answer it tests only exists in this build. Run it with:
//
//	go test -tags nowebrtc ./cmd/hyfae_ffi/
func TestPeerPlaneOffInANowebrtcBuild(t *testing.T) {
	on := true
	if peerPlaneEnabled(engineConfigSpec{}) {
		t.Fatal("a nowebrtc build claims a peer plane it cannot stand")
	}
	if peerPlaneEnabled(engineConfigSpec{MediaWebrtc: &mediaWebrtcSpec{PeerPlane: &on, Enabled: &on}}) {
		t.Fatal("the config overrode the build tag: this node would announce a plane that answers nothing")
	}
}
