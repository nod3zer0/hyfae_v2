package e2e

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestE2E_SwarmPeerAddressPropagation is the capstone test: Alice's swarm
// service actually starts (real libp2p host + gateway), which triggers
// StartAnnouncer to publish a real Kind 10094 peer-address event through
// the relay. Bob — who has no follow relationship with Alice, just knows
// her as a graph node, matching production's storePeerAddress requirement
// — should end up with a real p2p_peer_addr row for her. This is real
// relay-driven peer discovery, complementary to the swarm package's own
// convergence test, which seeds p2p_peer_addr directly rather than
// deriving it from gossip.
func TestE2E_SwarmPeerAddressPropagation(t *testing.T) {
	lr := startLocalRelay(t)

	// Alice needs a real on-disk data dir since starting her swarm host
	// writes block files there — an in-memory-DB engine defaults to
	// dataDir="." which would pollute the repo's working directory.
	aliceDB := filepath.Join(t.TempDir(), "alice.db")
	alice := newE2EUserWithDB(t, lr.URL, "alice", aliceDB)
	bob := newE2EUser(t, lr.URL, "bob")

	alice.startSync(t)
	bob.startSync(t)

	// Bob must already know Alice as a graph node for storePeerAddress to
	// accept her announcement — no follow relationship is required.
	require.NoError(t, bob.eng.DB().Q.InsertNode(bob.eng.Context(), alice.testUser.NostrPub))

	startPayload, err := json.Marshal(map[string]int{"port": pickFreePort(t)})
	require.NoError(t, err)
	_, err = alice.eng.SwarmService().Handle("start", startPayload)
	require.NoError(t, err)

	waitFor(t, 5*time.Second, func() bool {
		addr, err := bob.eng.DB().Q.GetPeerAddr(bob.eng.Context(), alice.testUser.NostrPub)
		return err == nil && (addr.HttpGateway != "" || addr.YggAddr != "")
	})
}
