package main

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/chunkstore"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const mediaCandidateLimit = 64

// wireMediaChunks populates the LOCAL chunk store after engine.New has
// finished provisioning all modules. There is no longer a Swarm/host
// lifecycle: the store's on-disk Dag is what the current relay-signaled
// WebRTC manager serves, and subsequent local puts remain available to it.
//
// Peers for asking for media are the existing live friend-view. This
// repository/read primitive is deliberately separate from the retired
// swarm module, transport, Bitswap, and its "swarm.enabled" toggle.
func wireMediaChunks(
	store repository.Store,
	selfPubkey string,
	dataDir string,
	mediaMod *media.Media,
) (func(context.Context, string) []string, error) {
	if store == nil {
		return nil, fmt.Errorf("media chunks: a local store is required")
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
		followed, err := store.Follows().List(ctx, selfPubkey)
		if err != nil {
			return nil
		}
		friends := make(map[string]struct{}, len(followed))
		for _, pk := range followed {
			friends[pk] = struct{}{}
		}
		rows, err := store.P2P().ListPeerAddrsLive(ctx)
		if err != nil {
			return nil
		}
		out := make([]string, 0, mediaCandidateLimit)
		for _, row := range rows {
			if row.NostrPub == "" {
				continue
			}
			if _, ok := friends[row.NostrPub]; !ok {
				continue
			}
			out = append(out, row.NostrPub)
			if len(out) == mediaCandidateLimit {
				break
			}
		}
		return out
	}, nil
}
