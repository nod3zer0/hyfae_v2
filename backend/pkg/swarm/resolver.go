package swarm

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

var probeClient = &http.Client{Timeout: 4 * time.Second}
var fastProbeClient = &http.Client{Timeout: 2 * time.Second}

// ResolveBlock returns the best URL to fetch a block identified by sha256.
// This is the synchronous, on-demand resolution path — it runs inline while
// building feed responses, so it must stay fast. It intentionally does NOT
// probe common followers or other store-and-forward peers; that fan-out is
// the background prefetcher's job (pkg/swarm/prefetch.go), which can afford
// the latency and already does its own independent peer discovery.
// Resolution chain: local blockstore → author's gateway → Blossom fallback.
func ResolveBlock(ctx context.Context, db *store.DB, sha256, authorPub, fallbackURL string) string {
	if sha256 == "" {
		return fallbackURL
	}

	// 1. Local blockstore
	if _, err := db.Q.GetP2PBlockBySHA256(ctx, sha256); err == nil {
		if gwURL, err := db.Q.GetConfig(ctx, "swarm.gateway_url"); err == nil && gwURL != "" {
			return gwURL + "/blocks/" + sha256
		}
	}

	// 2. Author's gateway (fast probe — this runs inline in the feed request path)
	if authorPub != "" {
		if addr, err := db.Q.GetPeerAddr(ctx, authorPub); err == nil {
			if gwURL := peerGatewayURL(addr); gwURL != "" {
				blockURL := gwURL + "/blocks/" + sha256
				if probeGatewayFast(ctx, blockURL) {
					return blockURL
				}
			}
		}
	}

	// 3. Blossom fallback
	if fallbackURL != "" {
		log.Printf("[resolver] No P2P source for %s, using Blossom", sha256[:min(8, len(sha256))])
	}
	return fallbackURL
}

func peerGatewayURL(addr dbgen.P2pPeerAddr) string {
	if addr.HttpGateway != "" {
		return addr.HttpGateway
	}
	if addr.YggAddr != "" {
		return fmt.Sprintf("http://[%s]:4002", addr.YggAddr)
	}
	return ""
}

func probeGateway(ctx context.Context, url string) bool {
	return doProbe(ctx, probeClient, url)
}

func probeGatewayFast(ctx context.Context, url string) bool {
	return doProbe(ctx, fastProbeClient, url)
}

func doProbe(ctx context.Context, client *http.Client, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
