package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ipfs/boxo/blockservice"
	"github.com/ipfs/boxo/ipld/merkledag"
	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	ipld "github.com/ipfs/go-ipld-format"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// chunkTestRepository exercises SQLite natively. JS uses the blobfile-only
// cache paths: Node's wasm runtime deliberately does not emulate OPFS SQLite.
func chunkTestRepository(t *testing.T) repository.MediaRepository {
	t.Helper()
	if runtime.GOOS == "js" {
		return nil
	}
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db.Media()
}

// memoryChunks implements both the local blockstore needed to build a UnixFS
// layout and the composition root's NativeChunks view. It is deliberately
// local-only: no exchange hides a missing block behind a network retrieval.
type memoryChunks struct{ data map[string][]byte }

func newMemoryChunks() *memoryChunks { return &memoryChunks{data: map[string][]byte{}} }
func (n *memoryChunks) Plan(ctx context.Context, root cid.Cid) ([]chunking.Piece, error) {
	return chunking.Plan(ctx, n, root)
}
func (n *memoryChunks) Read(ctx context.Context, c cid.Cid) ([]byte, error) {
	b, err := n.Get(ctx, c)
	if err != nil {
		return nil, err
	}
	return b.RawData(), nil
}
func (n *memoryChunks) Get(_ context.Context, c cid.Cid) (blocks.Block, error) {
	body, ok := n.data[c.String()]
	if !ok {
		return nil, ipld.ErrNotFound{Cid: c}
	}
	return blocks.NewBlockWithCid(body, c)
}
func (n *memoryChunks) Put(_ context.Context, c cid.Cid, body []byte) error {
	if _, err := blocks.NewBlockWithCid(body, c); err != nil {
		return err
	}
	n.data[c.String()] = append([]byte(nil), body...)
	return nil
}
func (n *memoryChunks) PutMany(ctx context.Context, list []blocks.Block) error {
	for _, b := range list {
		if err := n.Put(ctx, b.Cid(), b.RawData()); err != nil {
			return err
		}
	}
	return nil
}
func (n *memoryChunks) GetSize(ctx context.Context, c cid.Cid) (int, error) {
	b, err := n.Get(ctx, c)
	if err != nil {
		return 0, err
	}
	return len(b.RawData()), nil
}
func (n *memoryChunks) Has(_ context.Context, c cid.Cid) (bool, error) {
	_, ok := n.data[c.String()]
	return ok, nil
}
func (n *memoryChunks) Delete(_ context.Context, c cid.Cid) error {
	delete(n.data, c.String())
	return nil
}
func (n *memoryChunks) DeleteBlock(ctx context.Context, c cid.Cid) error {
	return n.Delete(ctx, c)
}
func (n *memoryChunks) AllKeysChan(context.Context) (<-chan cid.Cid, error) {
	ch := make(chan cid.Cid)
	close(ch)
	return ch, nil
}
func (n *memoryChunks) HashOnRead(bool) {}

// blockSink adapts the NativeChunks signature to the standard blockstore's
// block-valued Put; the two interfaces cannot share a Go method name.
type blockSink struct{ *memoryChunks }

func (b blockSink) Put(ctx context.Context, block blocks.Block) error {
	return b.memoryChunks.Put(ctx, block.Cid(), block.RawData())
}

func chunkFixture(t *testing.T, native *memoryChunks) (chunking.Manifest, []byte) {
	t.Helper()
	data := make([]byte, 600<<10)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	root, sha, size, err := chunking.Layout(
		merkledag.NewDAGService(blockservice.New(blockSink{native}, nil)), bytes.NewReader(data),
	)
	if err != nil {
		t.Fatal(err)
	}
	pieces, err := chunking.Plan(context.Background(), native, root)
	if err != nil || len(pieces) < 3 {
		t.Fatalf("multi-leaf fixture: %d pieces, %v", len(pieces), err)
	}
	return chunking.Manifest{Root: root.String(), SHA256: sha, Size: size, Pieces: pieces}, data
}

func TestChunkStore_NativeOnlyHolderAndReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	repo := chunkTestRepository(t)
	native := newMemoryChunks()
	want, data := chunkFixture(t, native)
	m := &Media{dataDir: dir, store: repo}
	store := newChunkStore(m)
	store.SetNative(native)

	if repo != nil {
		if _, err := repo.GetBySHA256(ctx, want.SHA256); err == nil {
			t.Fatal("native-only fixture unexpectedly has a whole-file media row")
		}
	}
	got, err := store.Manifest(ctx, want.SHA256, want.Root)
	if err != nil {
		t.Fatalf("native-only holder cannot plan: %v", err)
	}
	if got.Size != want.Size || len(got.Pieces) != len(want.Pieces) {
		t.Fatalf("plan differs: got %+v want %+v", got, want)
	}
	for _, piece := range want.Pieces {
		rc, err := store.ReadChunk(ctx, piece)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(body, data[piece.Offset:piece.Offset+piece.Size]) {
			t.Fatalf("piece %d differs from its file offset: %v", piece.Index, err)
		}
	}

	// A new module has no old object state. The native inventory supplies the
	// blocks, and its retained root marker makes the partial cache explicit.
	reopened := newChunkStore(&Media{dataDir: dir, store: repo})
	reopened.SetNative(native)
	if _, err := blobfile.Stat(reopened.manifestPath(want.Root)); err != nil {
		t.Fatalf("root marker did not persist: %v", err)
	}
	if _, err := reopened.manifestFromLocal(ctx, want.Root); err != nil {
		t.Fatalf("reopened module cannot read the local plan: %v", err)
	}
	rc, err := reopened.ReadChunk(ctx, want.Pieces[1])
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rc)
	rc.Close()
	if err := chunking.VerifyPiece(want.Pieces[1], body); err != nil {
		t.Fatal(err)
	}
}

func TestChunkStore_ReleaseKeepsLeafUsedByAnotherManifest(t *testing.T) {
	ctx := context.Background()
	repo := chunkTestRepository(t)
	native := newMemoryChunks()
	first, data := chunkFixture(t, native)
	store := newChunkStore(&Media{dataDir: t.TempDir(), store: repo})
	piece := first.Pieces[0]
	body, err := native.Read(ctx, cid.MustParse(piece.CID))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutChunk(ctx, piece, body); err != nil {
		t.Fatal(err)
	}
	later := append([]byte(nil), data...)
	later[len(later)-1] ^= 0xff
	root, sha, size, err := chunking.Layout(
		merkledag.NewDAGService(blockservice.New(blockSink{native}, nil)), bytes.NewReader(later),
	)
	if err != nil {
		t.Fatal(err)
	}
	pieces, err := chunking.Plan(ctx, native, root)
	if err != nil || pieces[0].CID != piece.CID {
		t.Fatalf("fixtures do not share their first leaf: %v", err)
	}
	second := chunking.Manifest{Root: root.String(), SHA256: sha, Size: size, Pieces: pieces}
	if err := store.SaveManifest(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveManifest(ctx, second); err != nil {
		t.Fatal(err)
	}
	store.Release(ctx, first.Root)
	if _, err := store.ReadChunk(ctx, second.Pieces[0]); err != nil {
		t.Fatalf("evicting one root deleted another root's shared leaf: %v", err)
	}
	if _, err := blobfile.Stat(store.blockPath(first.Pieces[1].CID)); err == nil {
		t.Fatal("unshared leaf survived its own root's eviction")
	}
	store.Release(ctx, second.Root)
	if _, err := blobfile.Stat(store.blockPath(second.Pieces[0].CID)); err == nil {
		t.Fatal("last manifest's eviction did not remove the shared leaf")
	}
}

func TestChunkStore_MediaEvictionReleasesCache(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("media cache accounting is backed by native SQLite")
	}
	ctx := context.Background()
	dir := t.TempDir()
	repo := chunkTestRepository(t)
	manifest, data := chunkFixture(t, newMemoryChunks())
	m := &Media{dataDir: dir, store: repo}
	store := newChunkStore(m)
	m.chunks = store
	if err := blobfile.MkdirAll(filepath.Join(dir, "media")); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveManifest(ctx, manifest); err != nil {
		t.Fatal(err)
	}
	piece := manifest.Pieces[0]
	body := data[piece.Offset : piece.Offset+piece.Size]
	if err := store.PutChunk(ctx, piece, body); err != nil {
		t.Fatal(err)
	}
	wholePath := filepath.Join(dir, "media", manifest.Root)
	if err := blobfile.WriteFile(wholePath, data); err != nil {
		t.Fatal(err)
	}
	if err := repo.Put(ctx, repository.MediaBlob{
		CID: manifest.Root, SHA256: manifest.SHA256, DataPath: wholePath, Size: manifest.Size,
	}); err != nil {
		t.Fatal(err)
	}
	m.SetCacheBudget(1)
	m.evictOverBudget(ctx)
	if _, err := repo.GetBySHA256(ctx, manifest.SHA256); err == nil {
		t.Fatal("eviction fixture kept its whole-file repository row")
	}
	for _, path := range []string{wholePath, store.manifestPath(manifest.Root), store.blockPath(piece.CID), store.dir(manifest.Root)} {
		if _, err := blobfile.Stat(path); err == nil {
			t.Fatalf("media eviction left retained chunk path %s", path)
		}
	}
}

func TestChunkStore_PartialVerifiedBlocksAndLocalFallback(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	repo := chunkTestRepository(t)
	native := newMemoryChunks()
	manifest, _ := chunkFixture(t, native)
	store := newChunkStore(&Media{dataDir: dir, store: repo})
	if err := store.SaveManifest(ctx, manifest); err != nil {
		t.Fatal(err)
	}
	piece := manifest.Pieces[0]
	body, err := native.Read(ctx, cid.MustParse(piece.CID))
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), body...)
	bad[0] ^= 0xff
	if err := store.PutChunk(ctx, piece, bad); err == nil {
		t.Fatal("corrupt inbound chunk entered the persistent inventory")
	}
	if _, err := store.ReadChunk(ctx, piece); err == nil {
		t.Fatal("unwritten block became a possession claim")
	}
	if err := store.PutChunk(ctx, piece, body); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		rc, err := store.ReadChunk(ctx, piece)
		if err != nil {
			t.Fatalf("persistent read %d: %v", i, err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if !bytes.Equal(got, body) {
			t.Fatal("retained block changed after reopening")
		}
	}
	store.SetNative(native) // native is the fallback after the file copy goes away
	if err := blobfile.Remove(store.blockPath(piece.CID)); err != nil {
		t.Fatal(err)
	}
	rc, err := store.ReadChunk(ctx, piece)
	if err != nil {
		t.Fatalf("native fallback: %v", err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, body) {
		t.Fatal("native fallback changed the retained block")
	}
}
