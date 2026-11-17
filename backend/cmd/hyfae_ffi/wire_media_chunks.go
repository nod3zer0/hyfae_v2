//go:build !nop2p

package main

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/chunkstore"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const mediaCandidateLimit = 16

// wireMediaChunks populates the LOCAL chunk store after engine.New has
// finished provisioning all modules. There is no longer a Swarm/host
// lifecycle: the store's on-disk Dag is what the current relay-signaled
// WebRTC manager serves, and subsequent local puts remain available to it.
//
// Peers for asking for media are the rendezvous module's capability-aware
// graph peers. A peer's capability document is the fact that matters to
// WebRTC; requiring a live P2P address row dropped browser peers and made
// media one Hyfae peer had fetched unavailable to another.
func wireMediaChunks(
	store repository.Store,
	selfPubkey string,
	dataDir string,
	mediaMod *media.Media,
	candidatePeers func(context.Context, string) []string,
) (func(context.Context, string) []string, error) {
	if store == nil {
		return nil, fmt.Errorf("media chunks: a local store is required")
	}
	if candidatePeers == nil {
		return nil, fmt.Errorf("media chunks: a candidate view is required")
	}
	blocks, err := chunkstore.NewSQLiteBlockstore(store.P2P(), dataDir)
	if err != nil {
		return nil, fmt.Errorf("media chunks: initialize the local blockstore: %w", err)
	}

	if chunks := mediaMod.Chunks(); chunks != nil {
		chunks.SetNative(mediaChunkBridge{bs: blocks})
	}
	mediaMod.SetOnPut(func(ctx context.Context, rootCID, sha256Hex, dataPath string) error {
		root, seededSHA, err := blocks.PutFileChunked(ctx, dataPath)
		if err != nil {
			return fmt.Errorf("seed local media blocks: %w", err)
		}
		if root.String() != rootCID {
			return fmt.Errorf("seed local media blocks: root is %s, want %s", root, rootCID)
		}
		if seededSHA != sha256Hex {
			return fmt.Errorf("seed local media blocks: hash is %s, want %s", seededSHA, sha256Hex)
		}
		return nil
	})

	return func(ctx context.Context, _ string) []string {
		return candidatePeers(ctx, selfPubkey)
	}, nil
}
