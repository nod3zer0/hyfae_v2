//go:build !js

package rtc

import "github.com/pion/webrtc/v4"

// newPeerConnection is the native seam: pion owns the ICE agent here, so
// this is where a SettingEngine exists to configure — including the
// LoopbackOnlyICE test posture, whose knobs (interface filter, loopback
// candidate inclusion) have no browser equivalent. Production native
// runs with defaults: real candidates, public STUN, no TURN.
func newPeerConnection(cfg Config) (*webrtc.PeerConnection, error) {
	se := webrtc.SettingEngine{}
	if cfg.LoopbackOnlyICE {
		se.SetIncludeLoopbackCandidate(true)
		se.SetInterfaceFilter(func(name string) bool { return name == "lo" })
	}
	if cfg.VirtualNet != nil {
		if err := cfg.VirtualNet(&se); err != nil {
			return nil, err
		}
	}
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	return api.NewPeerConnection(configuration(cfg))
}

// buffered reports the bytes still un-acked in the SCTP send queue —
// the pump's backpressure signal.
func buffered(dc *webrtc.DataChannel) uint64 { return dc.BufferedAmount() }
