package chunking_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"testing"

	chunker "github.com/ipfs/boxo/chunker"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
)

// rawLeaf is the CIDv1 raw-codec form of a sha256 hex digest — the identity a
// one-block file is addressable by, spelled here rather than imported so this
// test states the expectation independently of any caller's own helper.
func rawLeaf(t *testing.T, sha256Hex string) cid.Cid {
	t.Helper()
	hashBytes, err := hex.DecodeString(sha256Hex)
	if err != nil {
		t.Fatalf("decode sha256: %v", err)
	}
	mh, err := multihash.Encode(hashBytes, multihash.SHA2_256)
	if err != nil {
		t.Fatalf("multihash: %v", err)
	}
	return cid.NewCidV1(cid.Raw, mh)
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	data := make([]byte, n)
	if _, err := rand.Read(data); err != nil {
		t.Fatalf("generate data: %v", err)
	}
	return data
}

func layoutOf(t *testing.T, data []byte) (cid.Cid, string, int64) {
	t.Helper()
	root, sha256Hex, size, err := chunking.Layout(chunking.DiscardDAGService(), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}
	return root, sha256Hex, size
}

// TestLayout_SingleBlockFileCollapsesToTheRawLeaf pins the property that makes
// the threshold safe at all: below one chunk, the chunked root *is* the
// sha256-derived raw leaf, so a caller that skips the DAG build for small files
// is not announcing a different address — it is announcing the same one faster.
func TestLayout_SingleBlockFileCollapsesToTheRawLeaf(t *testing.T) {
	for _, size := range []int{1, 1024, int(chunker.DefaultBlockSize) - 1} {
		data := randomBytes(t, size)
		sum := sha256.Sum256(data)
		wantSHA := hex.EncodeToString(sum[:])

		root, gotSHA, gotSize := layoutOf(t, data)

		if gotSHA != wantSHA {
			t.Fatalf("size %d: sha256 = %s, want %s", size, gotSHA, wantSHA)
		}
		if gotSize != int64(size) {
			t.Fatalf("size %d: reported %d bytes", size, gotSize)
		}
		if root.Prefix().Codec != cid.Raw {
			t.Fatalf("size %d: expected a raw-codec root, got codec %d", size, root.Prefix().Codec)
		}
		if got, want := root.String(), rawLeaf(t, wantSHA).String(); got != want {
			t.Fatalf("size %d: root = %s, want the raw leaf %s", size, got, want)
		}
	}
}

// TestLayout_OneExactlyFullChunkStillCollapses is the boundary case Chunked's
// comparison rests on: a file whose size is exactly the block size is one chunk,
// so it is still a raw leaf — which is why Chunked switches above the size
// rather than at it, and why either choice could only ever cost a wasted DAG
// build rather than a mismatched CID.
func TestLayout_OneExactlyFullChunkStillCollapses(t *testing.T) {
	data := randomBytes(t, int(chunker.DefaultBlockSize))
	sum := sha256.Sum256(data)
	wantSHA := hex.EncodeToString(sum[:])

	root, gotSHA, gotSize := layoutOf(t, data)

	if gotSHA != wantSHA || gotSize != int64(len(data)) {
		t.Fatalf("sha256 = %s (want %s), size = %d (want %d)", gotSHA, wantSHA, gotSize, len(data))
	}
	if root.String() != rawLeaf(t, wantSHA).String() {
		t.Fatalf("root = %s, want the raw leaf %s", root, rawLeaf(t, wantSHA))
	}
}

// TestLayout_AboveTheBlockSizeIsAMultiBlockDag is the case media ticket 04 was
// about: past one chunk the root is a dag-pb node that no hash of the file
// itself produces. This is the CID a peer has to be given, because it is the
// only one the blocks are stored under.
func TestLayout_AboveTheBlockSizeIsAMultiBlockDag(t *testing.T) {
	for _, size := range []int{int(chunker.DefaultBlockSize) + 1, 600 * 1024, 2*1024*1024 + 7} {
		data := randomBytes(t, size)
		sum := sha256.Sum256(data)
		wantSHA := hex.EncodeToString(sum[:])

		root, gotSHA, gotSize := layoutOf(t, data)

		if gotSHA != wantSHA {
			t.Fatalf("size %d: sha256 = %s, want %s", size, gotSHA, wantSHA)
		}
		if gotSize != int64(size) {
			t.Fatalf("size %d: reported %d bytes", size, gotSize)
		}
		if root.Prefix().Codec == cid.Raw {
			t.Fatalf("size %d: expected a multi-block root, got a raw leaf %s", size, root)
		}
		if root.String() == rawLeaf(t, wantSHA).String() {
			t.Fatalf("size %d: multi-block root must not equal the raw leaf", size)
		}
	}
}

// TestChunkedTracksTheChunkerBlockSize guards the one thing the threshold
// cannot afford: drifting from the splitter that decides the shape.
func TestChunkedTracksTheChunkerBlockSize(t *testing.T) {
	if chunking.Chunked(chunker.DefaultBlockSize) {
		t.Fatalf("a file of exactly one chunk (%d bytes) must not be called chunked", chunker.DefaultBlockSize)
	}
	if !chunking.Chunked(chunker.DefaultBlockSize + 1) {
		t.Fatalf("a file of one chunk plus a byte must be called chunked")
	}
}

// TestLayout_ReadsTheStreamOnceWithoutBufferingIt is the reason the media put
// path could stop reading whole attachments into memory: Layout reports the
// whole-file hash and the byte count from the same pass that produced the
// chunks, so nothing has to hold the file to know what it is called.
func TestLayout_ReadsTheStreamOnceWithoutBufferingIt(t *testing.T) {
	data := randomBytes(t, 600*1024)
	sum := sha256.Sum256(data)
	wantSHA := hex.EncodeToString(sum[:])

	counter := &countingReader{r: bytes.NewReader(data)}
	root, gotSHA, gotSize, err := chunking.Layout(chunking.DiscardDAGService(), counter)
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}
	if gotSHA != wantSHA || gotSize != int64(len(data)) {
		t.Fatalf("sha256 = %s (want %s), size = %d (want %d)", gotSHA, wantSHA, gotSize, len(data))
	}
	if root.Prefix().Codec == cid.Raw {
		t.Fatalf("expected a multi-block root")
	}
	// Exactly the file's bytes crossed the boundary: no double read, no
	// lookahead past EOF.
	if counter.n != int64(len(data)) {
		t.Fatalf("reader supplied %d bytes, want exactly %d", counter.n, len(data))
	}
}

// countingReader counts what Layout asks for — the test's only way to see how
// much of the caller's stream the layout consumed.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
