package swarm_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
)

// The zero-value module is the state a who-has candidate query can hit
// before (or without) Provision — the nop2p tier's shape of "I know
// nobody reachable", minus the build tag. It must answer empty, not
// panic: the composition root's candidate closure treats this exactly
// like "no followed peer online", and the webrtc rung declines unseen.
func TestLivePeerPubsUnprovisionedIsQuiet(t *testing.T) {
	if got := (&swarm.Swarm{}).LivePeerPubs(context.Background(), 16); got != nil {
		t.Fatalf("unprovisioned module answered %v", got)
	}
	if got := (&swarm.Swarm{}).LivePeerPubs(context.Background(), 0); got != nil {
		t.Fatalf("nonpositive limit answered %v", got)
	}
}
