package media

import (
	"context"

	"github.com/ipfs/boxo/blockservice"
	"github.com/ipfs/boxo/ipld/merkledag"
	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	ipld "github.com/ipfs/go-ipld-format"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// manifestBlocks makes a verified whole media file populate the same chunk
// store WebRTC and Bitswap read. Layout traverses EphemeralDAGService's
// in-memory nodes while each block also reaches this persistent sink.
type manifestBlocks struct {
	store *ChunkStore
	root  string
}

func (b *manifestBlocks) DAG() ipld.DAGService {
	return merkledag.NewDAGService(blockservice.New(b, nil))
}
func (b *manifestBlocks) Put(ctx context.Context, block blocks.Block) error {
	return b.store.putBlock(ctx, block)
}
func (b *manifestBlocks) PutMany(ctx context.Context, blocks []blocks.Block) error {
	for _, block := range blocks {
		if err := b.Put(ctx, block); err != nil {
			return err
		}
	}
	return nil
}
func (b *manifestBlocks) Get(ctx context.Context, c cid.Cid) (blocks.Block, error) {
	return localChunkGetter{s: b.store}.Get(ctx, c)
}
func (b *manifestBlocks) GetSize(ctx context.Context, c cid.Cid) (int, error) {
	block, err := b.Get(ctx, c)
	if err != nil {
		return 0, err
	}
	return len(block.RawData()), nil
}
func (b *manifestBlocks) Has(ctx context.Context, c cid.Cid) (bool, error) {
	_, err := blobfile.Stat(b.store.blockPath(c.String()))
	return err == nil, nil
}
func (b *manifestBlocks) DeleteBlock(_ context.Context, c cid.Cid) error {
	return blobfile.Remove(b.store.blockPath(c.String()))
}
func (b *manifestBlocks) AllKeysChan(context.Context) (<-chan cid.Cid, error) {
	ch := make(chan cid.Cid)
	close(ch)
	return ch, nil
}
func (b *manifestBlocks) HashOnRead(bool) {}

func (s *ChunkStore) putBlock(ctx context.Context, block blocks.Block) error {
	data := block.RawData()
	if err := blobfile.MkdirAll(s.dir("")); err != nil {
		return err
	}
	if err := blobfile.MkdirAll(filepathJoinBlocks(s.media.dataDir)); err != nil {
		return err
	}
	if err := blobfile.WriteFile(s.blockPath(block.Cid().String()), data); err != nil {
		return err
	}
	if native := s.nativeView(); native != nil {
		return native.Put(ctx, block.Cid(), data)
	}
	return nil
}

// Isolated to keep chunk_blocks.go's filesystem surface obvious.
func filepathJoinBlocks(dataDir string) string {
	return dataDir + "/media/blocks"
}

type localChunkGetter struct{ s *ChunkStore }

func (g localChunkGetter) Get(_ context.Context, c cid.Cid) (blocks.Block, error) {
	body, err := blobfile.ReadFile(g.s.blockPath(c.String()))
	if err != nil {
		if native := g.s.nativeView(); native != nil {
			body, err = native.Read(context.Background(), c)
		}
	}
	if err != nil {
		return nil, ipld.ErrNotFound{Cid: c}
	}
	return blocks.NewBlockWithCid(body, c)
}
