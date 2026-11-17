//go:build nop2p

package main

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// wireMediaChunks is the wasm/nop2p stub for the local chunk bridge. The
// chunk store's Go files are nop2p-excluded, so the browser tier gets no
// native blockstore and no WebRTC candidate view; the media walk simply
// never sees this tier.
func wireMediaChunks(
	store repository.Store,
	selfPubkey string,
	dataDir string,
	mediaMod *media.Media,
	candidatePeers func(context.Context, string) []string,
) (func(context.Context, string) []string, error) {
	if candidatePeers == nil {
		return nil, fmt.Errorf("media chunks: a candidate view is required")
	}
	return candidatePeers, nil
}
