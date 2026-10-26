package media_test

// The identity half of ticket 04: what a put announces, and what the same
// bytes are retrievable by everywhere else. No swarm here — these are the
// cases that hold (and had been wrong) with no network at all. The
// cross-node consequence of the same rule is in bitswap_e2e_test.go.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	chunker "github.com/ipfs/boxo/chunker"
	"github.com/ipfs/go-cid"

		"nod3zer0/hyfae-v2/backend/pkg/blobfile"
"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
)

func randomBlob(t *testing.T, size int) []byte {
	t.Helper()
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		t.Fatalf("generate blob: %v", err)
	}
	return data
}

// expectedRoot is the ticket's claim spelled independently of the module: the
// CID these bytes are addressable by is the one the shared chunking recipe
// produces for them, whatever the size.
func expectedRoot(t *testing.T, data []byte) string {
	t.Helper()
	root, _, _, err := chunking.Layout(chunking.DiscardDAGService(), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("chunking.Layout: %v", err)
	}
	return root.String()
}

func rawLeafCID(t *testing.T, sha256Hex string) string {
	t.Helper()
	root, err := media.SHA256ToCID(sha256Hex)
	if err != nil {
		t.Fatalf("SHA256ToCID: %v", err)
	}
	return root.String()
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	data, err := blobfile.ReadFile(path)
	if err != nil {
		t.Fatalf("read stored blob: %v", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// TestMedia_PutOfALargeFileAnnouncesTheChunkedRoot is the ticket's defect at
// the layer it was created: a camera-sized attachment was announced by the raw
// leaf of its own sha256, a CID that names a block nobody ever stored, because
// past one chunk those bytes live under a UnixFS DAG root instead. The uploader
// never saw it — their own view reads their disk, not the name.
func TestMedia_PutOfALargeFileAnnouncesTheChunkedRoot(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)

	data := randomBlob(t, 600*1024) // > boxo's 256KiB chunk: a multi-block DAG
	src := writeSourceFile(t, alice.dir, "clip.bin", data)

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: src}, &put)

	sum := sha256.Sum256(data)
	if put.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256 = %s, want the whole-file digest", put.SHA256)
	}
	if put.Size != int64(len(data)) {
		t.Fatalf("size = %d, want %d", put.Size, len(data))
	}
	if want := expectedRoot(t, data); put.CID != want {
		t.Fatalf("announced cid = %s, want the chunked root %s", put.CID, want)
	}
	if put.CID == rawLeafCID(t, put.SHA256) {
		t.Fatalf("a multi-chunk file must not be announced by the raw leaf of its sha256 — that block does not exist")
	}
	decoded, err := cid.Decode(put.CID)
	if err != nil {
		t.Fatalf("the announced cid must be a cid: %v", err)
	}
	if decoded.Prefix().Codec == cid.Raw {
		t.Fatalf("announced cid %s is a raw leaf; a >256KiB file is retrievable under its dag root", put.CID)
	}

	// The store agrees with the announcement — one name, one row, one file.
	// This is the "store, imeta announcement and fan-out agree on one root"
	// demand, checked at the two parts a unit test can reach.
	blob, err := alice.store.Media().Get(context.Background(), put.CID)
	if err != nil {
		t.Fatalf("store.Get(%s): %v — the row is not keyed by the announced cid", put.CID, err)
	}
	if blob.Size != int64(len(data)) {
		t.Fatalf("stored size = %d, want %d (the eviction budget is summed from this)", blob.Size, len(data))
	}
	if blob.SHA256 != put.SHA256 {
		t.Fatalf("stored sha256 = %s, put said %s", blob.SHA256, put.SHA256)
	}
	if got := fileSHA256(t, blob.DataPath); got != put.SHA256 {
		t.Fatalf("the bytes at %s hash to %s, want %s", blob.DataPath, got, put.SHA256)
	}

	// And the owner's own view still works, which is precisely why the old
	// behaviour was invisible: this passes whether or not the name is any good.
	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{CID: put.CID, SHA256: put.SHA256}, &got)
	if got.Source != media.SourceLocal {
		t.Fatalf("get source = %q, want local", got.Source)
	}
}

// TestMedia_PutOfASubThresholdFileKeepsTheRawLeafCID is the ticket's stated
// regression case: ordinary attachments keep the identity they have always had,
// so nothing already stored — or already announced in somebody's post — changes
// meaning. The sizes are the ones that matter: an ordinary text-sized
// attachment, a typical inline image, and a file of exactly one chunk (which
// still collapses to a raw leaf, so it belongs on this side of the line).
func TestMedia_PutOfASubThresholdFileKeepsTheRawLeafCID(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)

	for _, size := range []int{32, 64 * 1024, int(chunker.DefaultBlockSize)} {
		data := randomBlob(t, size)
		src := writeSourceFile(t, alice.dir, "small.bin", data)

		var put media.PutResponse
		alice.handle(t, "put", media.PutRequest{FilePath: src}, &put)

		if want := rawLeafCID(t, put.SHA256); put.CID != want {
			t.Fatalf("size %d: announced cid = %s, want the raw leaf %s it has always used", size, put.CID, want)
		}
		if put.Size != int64(size) {
			t.Fatalf("size %d: put reported %d", size, put.Size)
		}
		blob, err := alice.store.Media().Get(context.Background(), put.CID)
		if err != nil {
			t.Fatalf("size %d: store.Get(%s): %v", size, put.CID, err)
		}
		if got := fileSHA256(t, blob.DataPath); got != put.SHA256 {
			t.Fatalf("size %d: stored bytes hash to %s, want %s", size, got, put.SHA256)
		}
	}
}

// TestMedia_PutJustOverOneChunkIsAlreadyChunked pins the boundary itself: the
// switch happens where the chunker's one-block collapse stops applying, so
// there is no size at which the module announces a name the bytes are not
// stored under.
func TestMedia_PutJustOverOneChunkIsAlreadyChunked(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)

	data := randomBlob(t, int(chunker.DefaultBlockSize)+1)
	src := writeSourceFile(t, alice.dir, "edge.bin", data)

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: src}, &put)

	if want := expectedRoot(t, data); put.CID != want {
		t.Fatalf("announced cid = %s, want the chunked root %s", put.CID, want)
	}
	if put.CID == rawLeafCID(t, put.SHA256) {
		t.Fatalf("one byte past a chunk must not be announced by the raw leaf")
	}
}

// TestMedia_PutStoresTheWholeFileWithoutTheOldReadAll is the streaming half of
// the ticket, checked where it is observable: the blob on disk is the whole
// attachment, byte for byte, at a path named by the announced CID — the copy is
// made from the source rather than from a buffer the module no longer holds.
func TestMedia_PutStoresTheWholeFileWithoutTheOldReadAll(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)

	data := randomBlob(t, 900*1024)
	src := writeSourceFile(t, alice.dir, "photo.bin", data)

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: src}, &put)

	stored, err := blobfile.ReadFile(filepath.Join(alice.dir, "media", put.CID))
	if err != nil {
		t.Fatalf("stored blob: %v", err)
	}
	if !bytes.Equal(stored, data) {
		t.Fatalf("stored %d bytes, source was %d", len(stored), len(data))
	}
}

// TestMedia_GetByNamelessAttachmentIndexesItByTheChunkedRoot covers the same
// one-name rule on the fetch side. NIP-92 permits an attachment carried by url
// and sha256 with no cid, and a blob fetched that way used to be indexed under
// the raw leaf no matter how big it was — so the reader's own later lookup by
// the CID another post announced would miss and fetch the blob a second time,
// into a second row, under a second name.
func TestMedia_GetByNamelessAttachmentIndexesItByTheChunkedRoot(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	data := randomBlob(t, 600*1024)
	sum := sha256.Sum256(data)
	sha256Hex := hex.EncodeToString(sum[:])
	wantRoot := expectedRoot(t, data)

	// A source that always hands over the same file, standing in for the
	// hinted mirror a tag's url points at.
	served := 0
	fake := media.NewSourceFunc("mirror", func(ctx context.Context, q media.FetchQuery) (string, error) {
		served++
		dir, err := os.MkdirTemp("", "media-source-*")
		if err != nil {
			return "", err
		}
		path := filepath.Join(dir, "blob")
		if err := blobfile.WriteFile(path, data); err != nil {
			return "", err
		}
		return path, nil
	})
	alice := newUser(t, net, func(m *media.Media) { m.AddSource(fake) })

	// First read names the blob by sha256 only, the way a foreign client's
	// tag would.
	var first media.GetResponse
	alice.handle(t, "get", media.GetRequest{SHA256: sha256Hex}, &first)
	if first.Source != "mirror" {
		t.Fatalf("source = %q, want the injected mirror", first.Source)
	}
	if first.CID != wantRoot {
		t.Fatalf("fetched blob was indexed under %s, want the chunked root %s", first.CID, wantRoot)
	}
	if served != 1 {
		t.Fatalf("source was asked %d times, want once", served)
	}

	// A later read carrying the CID the author announced — the string this
	// node derived a moment ago, and the one a peer's post would carry — must
	// hit the local store rather than re-fetch what it already holds.
	var second media.GetResponse
	alice.handle(t, "get", media.GetRequest{CID: wantRoot, SHA256: sha256Hex}, &second)
	if second.Source != media.SourceLocal {
		t.Fatalf("second get source = %q, want local (the first fetch is already the right blob)", second.Source)
	}
	if served != 1 {
		t.Fatalf("source was asked %d times, want once — a mis-keyed first fetch re-downloads the same bytes", served)
	}
}
