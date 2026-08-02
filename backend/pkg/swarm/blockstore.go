//go:build !nop2p

package swarm

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// SQLiteBlockstore implements a blockstore backed by filesystem files
// with a SQLite metadata index for lookups.
type SQLiteBlockstore struct {
	db       *store.DB
	blockDir string
}

func NewSQLiteBlockstore(db *store.DB, dataDir string) (*SQLiteBlockstore, error) {
	blockDir := filepath.Join(dataDir, "blocks")
	if err := os.MkdirAll(blockDir, 0o755); err != nil {
		return nil, fmt.Errorf("create block dir: %w", err)
	}
	return &SQLiteBlockstore{db: db, blockDir: blockDir}, nil
}

func (bs *SQLiteBlockstore) blockPath(c cid.Cid) string {
	return filepath.Join(bs.blockDir, c.String())
}

func (bs *SQLiteBlockstore) Has(ctx context.Context, c cid.Cid) (bool, error) {
	_, err := bs.db.Q.GetP2PBlock(ctx, c.String())
	if err != nil {
		return false, nil
	}
	return true, nil
}

func (bs *SQLiteBlockstore) Get(ctx context.Context, c cid.Cid) (blocks.Block, error) {
	rec, err := bs.db.Q.GetP2PBlock(ctx, c.String())
	if err != nil {
		return nil, fmt.Errorf("block not found: %s", c.String())
	}
	data, err := os.ReadFile(rec.DataPath)
	if err != nil {
		return nil, fmt.Errorf("read block file: %w", err)
	}
	return blocks.NewBlockWithCid(data, c)
}

func (bs *SQLiteBlockstore) GetSize(ctx context.Context, c cid.Cid) (int, error) {
	rec, err := bs.db.Q.GetP2PBlock(ctx, c.String())
	if err != nil {
		return 0, fmt.Errorf("block not found: %s", c.String())
	}
	return int(rec.SizeBytes), nil
}

func (bs *SQLiteBlockstore) Put(ctx context.Context, b blocks.Block) error {
	c := b.Cid()
	path := bs.blockPath(c)

	if err := os.WriteFile(path, b.RawData(), 0o644); err != nil {
		return fmt.Errorf("write block file: %w", err)
	}

	sha256Hex, err := CIDToSHA256(c)
	if err != nil {
		sha256Hex = ""
	}

	return bs.db.Q.UpsertP2PBlock(ctx, dbgen.UpsertP2PBlockParams{
		Cid:        c.String(),
		Sha256Hash: sha256Hex,
		DataPath:   path,
		SizeBytes:  int64(len(b.RawData())),
		Pinned:     0,
	})
}

func (bs *SQLiteBlockstore) PutMany(ctx context.Context, blks []blocks.Block) error {
	for _, b := range blks {
		if err := bs.Put(ctx, b); err != nil {
			return err
		}
	}
	return nil
}

func (bs *SQLiteBlockstore) DeleteBlock(ctx context.Context, c cid.Cid) error {
	rec, err := bs.db.Q.GetP2PBlock(ctx, c.String())
	if err != nil {
		return nil
	}
	os.Remove(rec.DataPath)
	return bs.db.Q.DeleteP2PBlock(ctx, c.String())
}

func (bs *SQLiteBlockstore) AllKeysChan(ctx context.Context) (<-chan cid.Cid, error) {
	ch := make(chan cid.Cid, 64)
	go func() {
		defer close(ch)
		recs, err := bs.db.Q.ListP2PBlocks(ctx, 10000)
		if err != nil {
			return
		}
		for _, rec := range recs {
			c, err := cid.Decode(rec.Cid)
			if err != nil {
				continue
			}
			select {
			case ch <- c:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func (bs *SQLiteBlockstore) HashOnRead(_ bool) {}

// PutFile stores a file on disk and indexes it in SQLite,
// given a file path and its known SHA256 hash.
func (bs *SQLiteBlockstore) PutFile(ctx context.Context, filePath, sha256Hex string) (cid.Cid, error) {
	c, err := SHA256ToCID(sha256Hex)
	if err != nil {
		return cid.Undef, err
	}

	destPath := bs.blockPath(c)

	data, err := os.ReadFile(filePath)
	if err != nil {
		return cid.Undef, fmt.Errorf("read source file: %w", err)
	}

	if err := os.WriteFile(destPath, data, 0o644); err != nil {
		return cid.Undef, fmt.Errorf("write block file: %w", err)
	}

	if err := bs.db.Q.UpsertP2PBlock(ctx, dbgen.UpsertP2PBlockParams{
		Cid:        c.String(),
		Sha256Hash: sha256Hex,
		DataPath:   destPath,
		SizeBytes:  int64(len(data)),
		Pinned:     1,
	}); err != nil {
		return cid.Undef, fmt.Errorf("index block: %w", err)
	}

	return c, nil
}
