//go:build !nop2p

package swarm

import (
	"context"
	cryptorand "crypto/rand"
	"fmt"
	mathrand "math/rand"
	"testing"
)

// TestConvergence_TenPeersRandomGraph spawns 10 real swarm peers over
// loopback TCP, wires up a random follow graph, has a few of them post
// random files, and drives the real Prefetcher until every follower has
// fetched what they should be able to reach — end to end, using the actual
// production SwarmHost/Gateway/Prefetcher code, no mocks.
func TestConvergence_TenPeersRandomGraph(t *testing.T) {
	const numPeers = 10
	const followProbability = 0.3
	const maxRounds = 5

	ctx := context.Background()

	peers := make([]*testPeer, numPeers)
	for i := range peers {
		peers[i] = newTestPeer(t, fmt.Sprintf("pub-%02d", i))
	}

	// Random follow graph: each peer follows ~30% of the others.
	rng := mathrand.New(mathrand.NewSource(1))
	follows := make([][]bool, numPeers)
	for i := range follows {
		follows[i] = make([]bool, numPeers)
	}
	for i, p := range peers {
		for j, other := range peers {
			if i == j {
				continue
			}
			if rng.Float64() < followProbability {
				seedFollow(t, p, other)
				follows[i][j] = true
			}
		}
	}

	// A few random peers each post a random file; deliver the post metadata
	// (but not the bytes) to every peer that follows them, simulating that
	// their feed already synced the post via Nostr before the media arrived.
	posterIdxs := []int{0, 3, 7}
	type posting struct {
		idx int
		pf  postedFile
	}
	var postings []posting
	for _, idx := range posterIdxs {
		data := make([]byte, 4096)
		if _, err := cryptorand.Read(data); err != nil {
			t.Fatalf("generate random file: %v", err)
		}
		pf := peers[idx].postFile(t, data)
		postings = append(postings, posting{idx: idx, pf: pf})

		for i, p := range peers {
			if i == idx || !follows[i][idx] {
				continue
			}
			p.receiveFeedEntry(t, pf)
		}
	}

	// Drive convergence deterministically: tick every peer's prefetcher
	// directly instead of waiting on the real 30s ticker.
	for round := 0; round < maxRounds; round++ {
		for _, p := range peers {
			p.prefetcher.tick(ctx)
		}
	}

	// Every peer that follows a poster should now have the block locally.
	for _, post := range postings {
		for i, p := range peers {
			if i == post.idx || !follows[i][post.idx] {
				continue
			}
			if _, err := p.db.Q.GetP2PBlockBySHA256(ctx, post.pf.sha256Hex); err != nil {
				t.Errorf("peer %d (follows poster %d) never fetched block %s: %v",
					i, post.idx, post.pf.sha256Hex[:8], err)
			}
		}
	}
}
