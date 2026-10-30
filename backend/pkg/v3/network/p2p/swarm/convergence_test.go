//go:build !nop2p

package swarm

import (
	"context"
	cryptorand "crypto/rand"
	"fmt"
	mathrand "math/rand"
	"testing"
	"time"
)

// TestConvergence_TenPeersRandomGraph spawns 10 real swarm peers over
// loopback TCP, wires up a random follow graph, has a few of them post
// random files, and drives the real Prefetcher until every follower has
// fetched what they should be able to reach — end to end, using the actual
// production SwarmHost/Gateway/Prefetcher code, no mocks.
func TestConvergence_TenPeersRandomGraph(t *testing.T) {
	const numPeers = 30
	const followProbability = 0.3
	const maxRounds = 5

	ctx := context.Background()

	// Star each peer directly to peer 0 so any two non-hub peers still rely
	// on real Yggdrasil routing (not a direct link) to reach each other, but
	// the path length stays bounded at 2 hops regardless of numPeers — a
	// long chain forces up to numPeers-1 hops for the most distant pair,
	// which took the tree-routing protocol far too long to converge on in
	// practice for a test.
	peers := make([]*testPeer, numPeers)
	for i := range peers {
		// Explicit empty (not nil) keeps peer 0 isolated instead of falling
		// back to Yggdrasil's public bootstrap peers — see NewNode.
		yggPeers := []string{}
		if i > 0 {
			yggPeers = []string{yggPeerURI(peers[0])}
		}
		peers[i] = newTestPeer(t, fmt.Sprintf("pub-%02d", i), yggPeers)
	}
	waitForYggMesh(t, peers, 45*time.Second)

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

	// Every peer that follows a poster should now have the block locally,
	// and every peer that doesn't should not — convergence must respect the
	// follow graph rather than flooding the block to the whole swarm.
	for _, post := range postings {
		for i, p := range peers {
			if i == post.idx {
				continue
			}
			_, err := p.store.P2P().GetBlockBySHA256(ctx, post.pf.sha256Hex)
			if follows[i][post.idx] {
				if err != nil {
					t.Errorf("peer %d (follows poster %d) never fetched block %s: %v",
						i, post.idx, post.pf.sha256Hex[:8], err)
				}
			} else if err == nil {
				t.Errorf("peer %d (does not follow poster %d) fetched block %s but shouldn't have",
					i, post.idx, post.pf.sha256Hex[:8])
			}
		}
	}
}
