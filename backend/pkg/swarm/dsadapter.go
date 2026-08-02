//go:build !nop2p

package swarm

import (
	"context"
	"fmt"

	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	ds "github.com/ipfs/go-datastore"
	dsq "github.com/ipfs/go-datastore/query"
	"github.com/multiformats/go-multihash"
)

// datastoreAdapter wraps SQLiteBlockstore to implement ds.Batching,
// which is required by blockstore.NewBlockstore.
type datastoreAdapter struct {
	bs *SQLiteBlockstore
}

func newDatastoreAdapter(bs *SQLiteBlockstore) ds.Batching {
	return &datastoreAdapter{bs: bs}
}

func dsKeyToCID(k ds.Key) (cid.Cid, error) {
	raw := k.Bytes()[1:]
	_, c, err := cid.CidFromBytes(raw)
	if err != nil {
		mh, err2 := multihash.Cast(raw)
		if err2 != nil {
			return cid.Undef, fmt.Errorf("key is neither CID nor multihash: %w", err)
		}
		return cid.NewCidV1(cid.Raw, mh), nil
	}
	return c, nil
}

func (a *datastoreAdapter) Get(ctx context.Context, key ds.Key) ([]byte, error) {
	c, err := dsKeyToCID(key)
	if err != nil {
		return nil, ds.ErrNotFound
	}
	blk, err := a.bs.Get(ctx, c)
	if err != nil {
		return nil, ds.ErrNotFound
	}
	return blk.RawData(), nil
}

func (a *datastoreAdapter) Has(ctx context.Context, key ds.Key) (bool, error) {
	c, err := dsKeyToCID(key)
	if err != nil {
		return false, nil
	}
	return a.bs.Has(ctx, c)
}

func (a *datastoreAdapter) GetSize(ctx context.Context, key ds.Key) (int, error) {
	c, err := dsKeyToCID(key)
	if err != nil {
		return -1, ds.ErrNotFound
	}
	return a.bs.GetSize(ctx, c)
}

func (a *datastoreAdapter) Put(ctx context.Context, key ds.Key, value []byte) error {
	c, err := dsKeyToCID(key)
	if err != nil {
		return err
	}
	blk, err := blocks.NewBlockWithCid(value, c)
	if err != nil {
		return err
	}
	return a.bs.Put(ctx, blk)
}

func (a *datastoreAdapter) Delete(ctx context.Context, key ds.Key) error {
	c, err := dsKeyToCID(key)
	if err != nil {
		return nil
	}
	return a.bs.DeleteBlock(ctx, c)
}

func (a *datastoreAdapter) Sync(_ context.Context, _ ds.Key) error {
	return nil
}

func (a *datastoreAdapter) Close() error {
	return nil
}

func (a *datastoreAdapter) Query(_ context.Context, q dsq.Query) (dsq.Results, error) {
	return dsq.ResultsWithContext(q, func(ctx context.Context, out chan<- dsq.Result) {
		ch, err := a.bs.AllKeysChan(ctx)
		if err != nil {
			return
		}
		for c := range ch {
			select {
			case out <- dsq.Result{Entry: dsq.Entry{Key: "/" + c.String()}}:
			case <-ctx.Done():
				return
			}
		}
	}), nil
}

func (a *datastoreAdapter) Batch(_ context.Context) (ds.Batch, error) {
	return &dsBatch{a: a}, nil
}

type dsBatch struct {
	a    *datastoreAdapter
	ops  []func(context.Context) error
}

func (b *dsBatch) Put(ctx context.Context, key ds.Key, value []byte) error {
	b.ops = append(b.ops, func(ctx context.Context) error {
		return b.a.Put(ctx, key, value)
	})
	return nil
}

func (b *dsBatch) Delete(ctx context.Context, key ds.Key) error {
	b.ops = append(b.ops, func(ctx context.Context) error {
		return b.a.Delete(ctx, key)
	})
	return nil
}

func (b *dsBatch) Commit(ctx context.Context) error {
	for _, op := range b.ops {
		if err := op(ctx); err != nil {
			return err
		}
	}
	return nil
}
