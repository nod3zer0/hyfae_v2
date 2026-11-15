//go:build !nop2p

package main

import (
	"context"

	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/chunkstore"
)

// mediaChunkBridge deliberately exposes only the local blockstore.
// No transport, peer session, or Swarm host is part of chunk availability.
type mediaChunkBridge struct{ bs *chunkstore.SQLiteBlockstore }

func (b mediaChunkBridge) Plan(ctx context.Context, root cid.Cid) ([]chunking.Piece, error) {
	return chunking.Plan(ctx, b.bs, root)
}
func (b mediaChunkBridge) Read(ctx context.Context, c cid.Cid) ([]byte, error) {
	block, err := b.bs.Get(ctx, c)
	if err != nil {
		return nil, err
	}
	return block.RawData(), nil
}
func (b mediaChunkBridge) Put(ctx context.Context, c cid.Cid, data []byte) error {
	block, err := blocks.NewBlockWithCid(data, c)
	if err != nil {
		return err
	}
	return b.bs.Put(ctx, block)
}
