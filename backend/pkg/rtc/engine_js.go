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
// TURN URLs ride through to the browser's own RTCPeerConnection when
// the host configures them (ticket 07): the browser handles turn:/
// turns: schemes natively, and withDefaults only filters out
// non-ICE schemes. Unconfigured (the default) stays STUN-only.
func newPeerConnection(cfg Config) (*webrtc.PeerConnection, error) {
	return webrtc.NewPeerConnection(configuration(cfg))
}

// buffered reports the SCTP send-queue depth. The shim does expose
// bufferedAmount — pion v4.1.2's datachannel_js.go reads the page's own
// value — so the serve pump parks at the same high-water mark as native.
// The previous 0-stub rested on a false premise and made streamBlob's
// parking loop dead code: the whole blob queued into the page's SCTP
// buffer at read speed, the OOM-and-abort path on the tier ticket 02
// ships.
func buffered(dc *webrtc.DataChannel) uint64 { return dc.BufferedAmount() }
