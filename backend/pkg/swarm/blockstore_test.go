//go:build !nop2p

package swarm

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"

	chunker "github.com/ipfs/boxo/chunker"
	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func newBlockstoreTest(t *testing.T) *SQLiteBlockstore {
	t.Helper()
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	bs, err := NewSQLiteBlockstore(db.P2P(), t.TempDir())
	if err != nil {
		t.Fatalf("new blockstore: %v", err)
	}
	return bs
}

func writeRandomFile(t *testing.T, size int) (path string, data []byte, sha256Hex string) {
	t.Helper()
	data = make([]byte, size)
	if _, err := cryptorand.Read(data); err != nil {
		t.Fatalf("generate random data: %v", err)
	}
	sum := sha256.Sum256(data)

	path = filepath.Join(t.TempDir(), "upload.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	return path, data, hex.EncodeToString(sum[:])
}

func countBlocks(t *testing.T, ctx context.Context, bs *SQLiteBlockstore) int {
	t.Helper()
	ch, err := bs.AllKeysChan(ctx)
	if err != nil {
		t.Fatalf("AllKeysChan: %v", err)
	}
	n := 0
	for range ch {
		n++
	}
	return n
}

func TestPutFileChunked_LargeFileSplitsIntoMultipleBlocks(t *testing.T) {
	ctx := context.Background()
	bs := newBlockstoreTest(t)

	// Bigger than boxo's default 256KiB chunk size, so this must produce a
	// root (dag-pb) node plus more than one raw leaf block.
	path, _, wantSha256 := writeRandomFile(t, 600*1024)

	root, gotSha256, err := bs.PutFileChunked(ctx, path)
	if err != nil {
		t.Fatalf("PutFileChunked: %v", err)
	}
	if gotSha256 != wantSha256 {
		t.Fatalf("sha256 = %s, want %s", gotSha256, wantSha256)
	}
	if root.Prefix().Codec == cid.Raw {
		t.Fatalf("expected a multi-block (non-raw) root for a >256KiB file")
	}

	if n := countBlocks(t, ctx, bs); n < 2 {
		t.Fatalf("expected multiple blocks for a >256KiB file, got %d", n)
	}

	r, err := bs.OpenFile(ctx, root, nil)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer r.Close()

	gotData, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read reconstructed file: %v", err)
	}
	sum := sha256.Sum256(gotData)
	if hex.EncodeToString(sum[:]) != wantSha256 {
		t.Fatalf("reconstructed file hash mismatch: got %x, want %s", sum, wantSha256)
	}
}

// TestPutFileChunked_MultiBlockRootIndexedByFileSHA256 guards against a
// regression where UpsertP2PBlock's ON CONFLICT clause didn't update
// sha256_hash: the root's generic Put() during DAG construction indexes it
// under the hash of its own dag-pb bytes, and SetFileMetadata's later
// correction to the real file hash silently no-op'd on that column. That
// broke every sha256-keyed lookup for multi-block files — GetP2PBlockBySHA256
// (imeta "x" tag resolution) and GetPendingP2PMedia's LEFT JOIN (the Bitswap
// prefetcher's "do we already have this" check, which without this fix kept
// re-fetching an already-fully-cached file forever) alike.
func TestPutFileChunked_MultiBlockRootIndexedByFileSHA256(t *testing.T) {
	ctx := context.Background()
	bs := newBlockstoreTest(t)

	path, _, wantSha256 := writeRandomFile(t, 600*1024)

	root, _, err := bs.PutFileChunked(ctx, path)
	if err != nil {
		t.Fatalf("PutFileChunked: %v", err)
	}
	if root.Prefix().Codec == cid.Raw {
		t.Fatalf("expected a multi-block (non-raw) root for a >256KiB file")
	}

	rec, err := bs.p2p.GetBlockBySHA256(ctx, wantSha256)
	if err != nil {
		t.Fatalf("GetBlockBySHA256(%s): %v (root block never became findable by the file's real sha256)", wantSha256, err)
	}
	if rec.CID != root.String() {
		t.Fatalf("GetBlockBySHA256 returned cid %s, want root %s", rec.CID, root.String())
	}
}

func TestPutFileChunked_SmallFileIsSingleRawBlock(t *testing.T) {
	ctx := context.Background()
	bs := newBlockstoreTest(t)

	path, _, wantSha256 := writeRandomFile(t, 1024)

	root, gotSha256, err := bs.PutFileChunked(ctx, path)
	if err != nil {
		t.Fatalf("PutFileChunked: %v", err)
	}
	if gotSha256 != wantSha256 {
		t.Fatalf("sha256 = %s, want %s", gotSha256, wantSha256)
	}
	if root.Prefix().Codec != cid.Raw {
		t.Fatalf("expected a raw-codec CID for a small single-block file, got codec %d", root.Prefix().Codec)
	}

	if n := countBlocks(t, ctx, bs); n != 1 {
		t.Fatalf("expected exactly one block for a small file, got %d", n)
	}
}

// TestPutFileChunked_RootIsWhatTheMediaModuleAnnounces is media ticket 04's
// structural half. The v3 media module derives the CID a post's imeta tag will
// carry by running the same bytes through pkg/chunking over a DAG service that
// discards the blocks; this node seeds the same bytes through PutFileChunked
// over a real one. Peers ask for blocks by CID, so those two strings have to be
// equal — asserted at the three sizes where a second, hand-written recipe would
// most plausibly have drifted: one partial chunk, one exactly full chunk, and a
// multi-block tree.
func TestPutFileChunked_RootIsWhatTheMediaModuleAnnounces(t *testing.T) {
	ctx := context.Background()
	bs := newBlockstoreTest(t)

	for _, size := range []int{1024, int(chunker.DefaultBlockSize), 600 * 1024} {
		path, data, _ := writeRandomFile(t, size)

		seeded, _, err := bs.PutFileChunked(ctx, path)
		if err != nil {
			t.Fatalf("PutFileChunked(%d bytes): %v", size, err)
		}
		announced, _, _, err := chunking.Layout(chunking.DiscardDAGService(), bytes.NewReader(data))
		if err != nil {
			t.Fatalf("chunking.Layout(%d bytes): %v", size, err)
		}
		if announced != seeded {
			t.Fatalf("size %d: media would announce %s, the swarm seeded the bytes under %s", size, announced, seeded)
		}
	}
}

// TestOpenFile_LegacyRawBlockStillReadsBack proves backward compatibility:
// a file stored the old way (PutFile, given a pre-computed sha256, always a
// single raw block) reads back correctly through the new OpenFile — no
// migration needed for anything already stored before this change.
func TestOpenFile_LegacyRawBlockStillReadsBack(t *testing.T) {
	ctx := context.Background()
	bs := newBlockstoreTest(t)

	path, wantData, sha256Hex := writeRandomFile(t, 4096)

	root, err := bs.PutFile(ctx, path, sha256Hex)
	if err != nil {
		t.Fatalf("PutFile (legacy): %v", err)
	}

	r, err := bs.OpenFile(ctx, root, nil)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer r.Close()

	gotData, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read via OpenFile: %v", err)
	}
	if !bytes.Equal(gotData, wantData) {
		t.Fatalf("OpenFile returned different bytes than the legacy-stored file")
	}
}
