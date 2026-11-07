//go:build !nop2p

package main

import (
	"context"

	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	p2pswarm "nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/swarm"
)

// mediaChunkBridge deliberately exposes only the local blockstore. Neither
// host.Bitswap nor OpenFile belongs behind WebRTC chunk possession checks.
type mediaChunkBridge struct{ host *p2pswarm.SwarmHost }

func (b mediaChunkBridge) Plan(ctx context.Context, root cid.Cid) ([]chunking.Piece, error) {
	return chunking.Plan(ctx, b.host.BS, root)
}
func (b mediaChunkBridge) Read(ctx context.Context, c cid.Cid) ([]byte, error) {
	block, err := b.host.BS.Get(ctx, c)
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
	return b.host.BS.Put(ctx, block)
}
