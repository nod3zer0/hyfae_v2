//go:build !nop2p

package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ipfs/boxo/blockservice"
	chunker "github.com/ipfs/boxo/chunker"
	"github.com/ipfs/boxo/exchange"
	dag "github.com/ipfs/boxo/ipld/merkledag"
	unixfsio "github.com/ipfs/boxo/ipld/unixfs/io"
	"github.com/ipfs/boxo/ipld/unixfs/importer/balanced"
	unixfsHelpers "github.com/ipfs/boxo/ipld/unixfs/importer/helpers"
	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	ipld "github.com/ipfs/go-ipld-format"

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
		// Must be ipld.ErrNotFound specifically (not just any error) —
		// that's the sentinel boxo's blockservice/merkledag/Bitswap check
		// for "not local, fall through to the exchange" (see
		// go-ipld-format's IsNotFound). Any other error type here silently
		// breaks fetching from peers: it short-circuits as an outright
		// failure instead of a cache-miss.
		return nil, ipld.ErrNotFound{Cid: c}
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

// allKeysChanPageSize is how many rows AllKeysChan reads per page. Chunking
// files into many small blocks makes exceeding a single unpaginated LIMIT
// (the old behavior here) much easier to hit than when every file was one
// block — this walks the full table regardless of size.
const allKeysChanPageSize = 5000

func (bs *SQLiteBlockstore) AllKeysChan(ctx context.Context) (<-chan cid.Cid, error) {
	ch := make(chan cid.Cid, 64)
	go func() {
		defer close(ch)
		for offset := int64(0); ; offset += allKeysChanPageSize {
			recs, err := bs.db.Q.ListP2PBlocksPage(ctx, dbgen.ListP2PBlocksPageParams{
				Limit:  allKeysChanPageSize,
				Offset: offset,
			})
			if err != nil || len(recs) == 0 {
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
			if int64(len(recs)) < allKeysChanPageSize {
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

// dagService builds a DAG service over this blockstore, optionally backed by
// an exchange (Bitswap) so ipld.NodeGetter.Get calls transparently fetch
// missing blocks from peers. Pass nil for local-only writes (e.g. chunking a
// file we already have in full) and the running exchange for reads that may
// need to pull blocks the local store doesn't have.
func (bs *SQLiteBlockstore) dagService(exch exchange.Interface) ipld.DAGService {
	return dag.NewDAGService(blockservice.New(bs, exch))
}

// PutFileChunked splits a file into a UnixFS-style DAG of fixed-size blocks
// (small files collapse to a single raw leaf — same CID a plain
// SHA256ToCID(sha256) would produce, so this is a drop-in replacement for
// PutFile with no format break for anything already stored). Returns the
// root CID and the file's SHA-256 (computed in the same pass, so callers no
// longer need to read the whole file into memory themselves just to hash it).
func (bs *SQLiteBlockstore) PutFileChunked(ctx context.Context, filePath string) (cid.Cid, string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return cid.Undef, "", fmt.Errorf("open source file: %w", err)
	}
	defer f.Close()

	hasher := sha256.New()
	spl := chunker.DefaultSplitter(io.TeeReader(f, hasher))

	dbp := unixfsHelpers.DagBuilderParams{
		Dagserv:   bs.dagService(nil),
		Maxlinks:  unixfsHelpers.DefaultLinksPerBlock,
		RawLeaves: true,
	}
	db, err := dbp.New(spl)
	if err != nil {
		return cid.Undef, "", fmt.Errorf("dag builder: %w", err)
	}
	root, err := balanced.Layout(db)
	if err != nil {
		return cid.Undef, "", fmt.Errorf("build dag: %w", err)
	}

	// balanced.Layout fully drains spl (and so f, via the tee) before
	// returning, so the hash is complete here.
	sha256Hex := hex.EncodeToString(hasher.Sum(nil))

	st, err := f.Stat()
	if err != nil {
		return cid.Undef, "", fmt.Errorf("stat source file: %w", err)
	}

	// The generic Put() called during DAG construction already wrote a
	// p2p_block row for the root, but for a multi-block (dag-pb) root that
	// row's sha256_hash/size_bytes describe the root node's own serialized
	// bytes, not the file — overwrite with the real file-level values so
	// GetP2PBlockBySHA256 (used by imeta's "x" tag / ResolveBlock) finds it.
	if err := bs.SetFileMetadata(ctx, root.Cid(), sha256Hex, st.Size()); err != nil {
		return cid.Undef, "", err
	}

	return root.Cid(), sha256Hex, nil
}

// SetFileMetadata overwrites a root block's indexed sha256/size with the
// real file-level values. Needed both after building a DAG (PutFileChunked)
// and after fetching one from peers (pkg/swarm/prefetch.go's Bitswap tier),
// since the generic Put() called for every block during DAG
// construction/reception derives sha256_hash from the block's own raw bytes
// — correct for a raw leaf, wrong for a multi-block dag-pb root.
func (bs *SQLiteBlockstore) SetFileMetadata(ctx context.Context, root cid.Cid, sha256Hex string, size int64) error {
	if err := bs.db.Q.UpsertP2PBlock(ctx, dbgen.UpsertP2PBlockParams{
		Cid:        root.String(),
		Sha256Hash: sha256Hex,
		DataPath:   bs.blockPath(root),
		SizeBytes:  size,
		Pinned:     1,
	}); err != nil {
		return fmt.Errorf("index root block: %w", err)
	}
	return nil
}

// OpenFile reconstructs a file given its root CID, transparently fetching
// any missing blocks from peers via exchange (pass nil for local-only reads,
// e.g. the "do we already have this" check — pass the running Bitswap
// exchange to allow pulling from connected peers, possibly several
// concurrently for different chunks of the same file).
func (bs *SQLiteBlockstore) OpenFile(ctx context.Context, root cid.Cid, exch exchange.Interface) (unixfsio.DagReader, error) {
	if root.Prefix().Codec == cid.Raw {
		node, err := bs.dagService(exch).Get(ctx, root)
		if err != nil {
			return nil, fmt.Errorf("get raw block: %w", err)
		}
		return unixfsio.NewDagReader(ctx, node, nil)
	}

	ds := bs.dagService(exch)
	node, err := ds.Get(ctx, root)
	if err != nil {
		return nil, fmt.Errorf("get root node: %w", err)
	}
	return unixfsio.NewDagReader(ctx, node, ds)
}
