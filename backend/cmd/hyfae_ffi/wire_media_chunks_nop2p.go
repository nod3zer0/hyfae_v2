//go:build nop2p

package main

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// wireMediaChunks is the wasm/nop2p stub for the native chunk bridge.
// The native chunkstore package is nop2p-excluded, so the browser tier
// has no SQLite P2P blockstore adapter; media.Chunks still provides the
// blobfile-backed chunk inventory, and WebRTC stays live with the
// rendezvous module's capability-aware candidate view. Chunking over
// WebRTC therefore works on wasm; it simply has no native blockstore
// fallback behind the blobfile store.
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
