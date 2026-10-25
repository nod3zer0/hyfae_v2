//go:build js

package rtc

import "github.com/pion/webrtc/v4"

// newPeerConnection is the browser seam: under js/wasm pion's shim
// drives the page's own RTCPeerConnection — there is no ICE agent to
// tune and no UDP listener to own (ticket 01's harness knowledge,
// formalised as an ADR 0038 build split). LoopbackOnlyICE has no
// meaning here and is silently absent, which is exactly right: the
// browser gathers what the browser gathers, and the FirstByteCap +
// HTTP fallthrough is the posture that protects it, same as native.
// TURN URLs are rejected by the shim itself, so the no-TURN owner
// decision is enforced by the platform, not by us.
func newPeerConnection(cfg Config) (*webrtc.PeerConnection, error) {
	return webrtc.NewPeerConnection(configuration(cfg))
}

// buffered: the shim exposes no bufferedAmount, so the pump streams at
// its own pace — acceptable because ChunkSize sits far below the SCTP
// message limit and the browser's own send buffer absorbs the rest.
func buffered(*webrtc.DataChannel) uint64 { return 0 }
