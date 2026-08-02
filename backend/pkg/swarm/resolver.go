package swarm

import (
	"context"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// ResolveBlock returns the best URL to fetch a block identified by sha256.
// Resolution chain: local blockstore → routing table → Blossom fallback.
func ResolveBlock(ctx context.Context, db *store.DB, sha256, fallbackURL string) string {
	if sha256 == "" {
		return fallbackURL
	}

	// 1. Local blockstore — already have the block
	if _, err := db.Q.GetP2PBlockBySHA256(ctx, sha256); err == nil {
		if gwURL, err := db.Q.GetConfig(ctx, "swarm.gateway_url"); err == nil && gwURL != "" {
			return gwURL + "/blocks/" + sha256
		}
	}

	// 2. Routing table — check if any known peer has it with an HTTP gateway
	routes, err := db.Q.GetRoutesForBlock(ctx, sha256)
	if err == nil {
		for _, r := range routes {
			if r.AddrHttpGateway != "" {
				return r.AddrHttpGateway + "/blocks/" + sha256
			}
		}
	}

	// 3. Legacy seeder table (backward compat with old Kind 20094 announcements)
	if seeders, err := FindSeeders(ctx, db, sha256); err == nil {
		for _, s := range seeders {
			if s.HTTPGateway != "" {
				return s.HTTPGateway + "/blocks/" + sha256
			}
		}
	}

	// 4. Blossom fallback
	if fallbackURL != "" {
		log.Printf("[resolver] No P2P source for %s, using Blossom", sha256[:min(8, len(sha256))])
	}
	return fallbackURL
}
