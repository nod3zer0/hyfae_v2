package swarm

import (
	"context"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// ResolveBlock returns the best URL to fetch a block identified by sha256.
// This is the synchronous, on-demand resolution path — it runs inline while
// building feed responses, so it must stay fast: just a local-cache check
// and (if that misses) the Blossom fallback. Anything not already cached
// locally is the background prefetcher's job (pkg/swarm/prefetch.go's
// tryBitswap), which can afford the connect+fetch latency; a later feed
// refresh will then hit the local-cache branch here once that completes.
func ResolveBlock(ctx context.Context, db *store.DB, sha256, fallbackURL string) string {
	if sha256 == "" {
		return fallbackURL
	}

	// 1. Local blockstore
	if _, err := db.Q.GetP2PBlockBySHA256(ctx, sha256); err == nil {
		if gwURL, err := db.Q.GetConfig(ctx, "swarm.gateway_url"); err == nil && gwURL != "" {
			return gwURL + "/blocks/" + sha256
		}
	}

	// 2. Blossom fallback
	if fallbackURL != "" && blossomEnabled(ctx, db) {
		log.Printf("[resolver] No P2P source for %s, using Blossom", sha256[:min(8, len(sha256))])
		return fallbackURL
	}
	return ""
}

// blossomEnabled reports whether the "blossom.enabled" config flag allows
// falling back to Blossom. Duplicated from pkg/media's identical check
// (rather than imported) because pkg/media already imports pkg/swarm.
// Default true when unset, matching pkg/media/media.go's isBlossomEnabled.
func blossomEnabled(ctx context.Context, db *store.DB) bool {
	val, err := db.Q.GetConfig(ctx, "blossom.enabled")
	if err != nil || val == "" {
		return true
	}
	return val != "false"
}
