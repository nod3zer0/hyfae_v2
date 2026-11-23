package rtc

import (
	"time"

	"github.com/pion/webrtc/v4"
)

// gatherWait bounds how long the offer/answer SDP waits for ICE
// gathering so the candidates can ride inside it (non-trickle over
// relays: one event instead of one per candidate — ticket 09, opened
// by live 2026-11-22 relay rate limiting). A gather slower than this
// emits its batch as one ice signal after the SDP lands; post-SDP
// candidates trickle individually.
const gatherWait = 2 * time.Second

// finalizeSDP waits (bounded) for gathering and returns the SDP to put
// on the wire: the full local description with candidates embedded when
// the gather made it inside the window, the bare SDP otherwise. The
// batcher records which happened so its candidates emit exactly once.
func finalizeSDP(pc *webrtc.PeerConnection, batch *iceBatcher, local webrtc.SessionDescription) string {
	select {
	case <-batch.gatheredChannel():
		batch.embed()
	case <-time.After(gatherWait):
		batch.missSDP()
	}
	if ld := pc.LocalDescription(); ld != nil && ld.SDP != "" {
		return ld.SDP
	}
	return local.SDP
}
