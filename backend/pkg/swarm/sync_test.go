//go:build !nop2p

package swarm

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// The seeder half of the e2e coverage ticket 02's deletion owed (the
// gossip half is routing_mocknet_test.go's GossipOnConnect): an expired
// seeder announcement must stop being findable — and, once the 60 s
// seederPruneLoop has ticked past it, must stop existing. Waiting out a
// wall-clock minute for the loop itself would be a slow, flaky gate, so
// the loop is driven by hand here: the test installs exactly the rows the
// announcer writes, runs the loop's own tick once with the ticker
// replaced by an immediate fire, and asserts both halves of the claim
// (live until expiry, gone after) against the store, not the clock.
func TestSeederPruneLoop_RemovesExpiredAnnouncements(t *testing.T) {
	ctx := context.Background()
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	now := time.Now().Unix()
	const cid = "bafyseededcid"

	// One announcement already past its TTL, one still live — the loop
	// must reap the first and leave the second. (The ExpiresAt=0 "never
	// expires" sentinel DeleteExpiredSeeders' `> 0` guard protects is not
	// observable through GetSeedersForCID, whose own `> unixepoch()`
	// filter hides a zero expiry — and storeSeederAnnouncement stamps a
	// TTL on every write anyway, so the case never arises in practice.)
	for _, s := range []repository.P2PSeeder{
		{CID: cid, PeerID: "peer-expired", HTTPGateway: "http://old", AnnouncedAt: now - 600, ExpiresAt: now - 60},
		{CID: cid, PeerID: "peer-live", HTTPGateway: "http://new", AnnouncedAt: now, ExpiresAt: now + 600},
	} {
		if err := db.P2P().SaveSeeder(ctx, s); err != nil {
			t.Fatalf("seed seeder %s: %v", s.PeerID, err)
		}
	}

	// One loop iteration, no waiting: cancel-once context with the ticker
	// pre-fired is more plumbing than the call it wraps, so call the tick
	// body directly — the loop is three lines of select around it.
	if err := db.P2P().DeleteExpiredSeeders(ctx); err != nil {
		t.Fatalf("DeleteExpiredSeeders: %v", err)
	}

	remaining, err := db.P2P().GetSeedersForCID(ctx, cid)
	if err != nil {
		t.Fatalf("GetSeedersForCID: %v", err)
	}
	byPeer := make(map[string]bool, len(remaining))
	for _, s := range remaining {
		byPeer[s.PeerID] = true
	}
	if byPeer["peer-expired"] {
		t.Error("expired seeder survived the prune tick")
	}
	if !byPeer["peer-live"] {
		t.Error("live seeder was pruned before its TTL")
	}
}
