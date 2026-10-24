// Package chunking is the app's one answer to "which CID are these bytes
// addressable by".
//
// It exists because two components put the same bytes into two different
// stores and peers resolve them by CID. pkg/swarm's blockstore chunks a file
// into a UnixFS DAG and serves those blocks over Bitswap; the v3 media module
// keeps whole files in its own content-addressed store and names each one by
// the CID that goes into a post's imeta tag. When those two CIDs differ, the
// peer is handed an address the bytes were never stored under: the uploader's
// own view works (it reads its disk, not the CID) and every other node gets a
// miss. That was media ticket 04, and the disagreement was only possible
// because the two sides each held their own copy of the layout recipe.
//
// So the recipe lives here, once, and both callers reach the same root by
// calling the same function: same splitter, same link cap, same raw leaves,
// same balanced layout. Nothing in this package touches the network — it is
// hashing and protobuf, which is what lets the v3 media module use it on the
// browser tier, where there is no swarm to seed into and the CID still has to
// mean what it means everywhere else.
package chunking

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/ipfs/boxo/blockservice"
	chunker "github.com/ipfs/boxo/chunker"
	dag "github.com/ipfs/boxo/ipld/merkledag"
	"github.com/ipfs/boxo/ipld/unixfs/importer/balanced"
	unixfsHelpers "github.com/ipfs/boxo/ipld/unixfs/importer/helpers"
	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	ipld "github.com/ipfs/go-ipld-format"
)

// Chunked reports whether a file of this size stops being a single block.
//
// The comparison is deliberately not the interesting part: boxo's balanced
// layout collapses a one-chunk file to a lone raw leaf, whose CID is exactly
// the CIDv1 raw form of the file's own sha256 — the identity
// media.SHA256ToCID derives. So for anything at or below one block, "chunk it"
// and "don't chunk it" are the same CID, and a caller may use the cheap
// single-pass path without risking a different answer. Below-threshold files
// keep the cheap path because building a DAG to rediscover a hash you could
// have read directly is pure cost, not because the two paths disagree.
//
// The threshold is read from the chunker rather than restated as a literal so
// it cannot drift from the splitter that decides it in practice
// (chunker.DefaultBlockSize is a var precisely so it can be configured).
func Chunked(size int64) bool {
	return size > chunker.DefaultBlockSize
}

// Layout streams r through the layout every caller in this app agrees on,
// storing each block through dagserv, and returns the root CID, the sha256 of
// the whole stream, and how many bytes it read.
//
// The hash and the size are computed in the same pass as the chunks (the
// splitter reads through a tee), so a caller that only needed the identity
// never has to buffer the file — the property media ticket 04 exists to buy:
// a phone attaching a screen recording should not have to hold it in RAM to
// find out what it is called.
//
// dagserv decides where the blocks go and nothing else: the root CID follows
// from the bytes, so a caller may hand it a store that keeps the blocks
// (pkg/swarm, which seeds them) or one that discards them (the media module,
// which keeps the whole file instead). Layout does not read from dagserv, only
// writes to it.
func Layout(dagserv ipld.DAGService, r io.Reader) (root cid.Cid, sha256Hex string, size int64, err error) {
	hasher := sha256.New()
	// Two reads of the same stream, one pass of the bytes: the tee feeds every
	// byte the splitter consumes into the hash, and the counter sits in front of
	// the tee to count the same bytes.
	counter := &countingReader{r: io.TeeReader(r, hasher)}
	spl := chunker.DefaultSplitter(counter)

	dbp := unixfsHelpers.DagBuilderParams{
		Dagserv:   dagserv,
		Maxlinks:  unixfsHelpers.DefaultLinksPerBlock,
		RawLeaves: true,
	}
	db, err := dbp.New(spl)
	if err != nil {
		return cid.Undef, "", 0, fmt.Errorf("chunking: dag builder: %w", err)
	}
	node, err := balanced.Layout(db)
	if err != nil {
		return cid.Undef, "", 0, fmt.Errorf("chunking: build dag: %w", err)
	}

	// balanced.Layout fully drains the splitter (and so r, through the tee)
	// before returning, so the hash and the count are complete here.
	return node.Cid(), hex.EncodeToString(hasher.Sum(nil)), counter.n, nil
}

// DiscardDAGService builds the DAG service a caller uses when it wants a file's
// root CID and has no use for its blocks. The v3 media store keeps whole files
// at <cid> paths — the chunks exist only to derive the address — and the
// service is built the same way pkg/swarm builds its own (a blockservice over a
// blockstore, no exchange) so the two sides cannot diverge on anything but where
// the bytes land.
func DiscardDAGService() ipld.DAGService {
	return dag.NewDAGService(blockservice.New(discardBlockstore{}, nil))
}

// discardBlockstore is a blockstore that stores nothing. Every read answers
// "not here", which is what blockservice's checkFirst pass already treats as a
// cache miss, and every write succeeds quietly. It is not concurrency-hostile
// because it holds no state, and it is not a correctness hazard either: the only
// caller is Layout, whose output is the root CID, which no block returned from
// here can influence.
type discardBlockstore struct{}

func (discardBlockstore) DeleteBlock(context.Context, cid.Cid) error { return nil }

func (discardBlockstore) Has(context.Context, cid.Cid) (bool, error) { return false, nil }

func (discardBlockstore) Get(_ context.Context, c cid.Cid) (blocks.Block, error) {
	return nil, ipld.ErrNotFound{Cid: c}
}

func (discardBlockstore) GetSize(context.Context, cid.Cid) (int, error) {
	return 0, ipld.ErrNotFound{Cid: cid.Undef}
}

func (discardBlockstore) Put(context.Context, blocks.Block) error { return nil }

func (discardBlockstore) PutMany(context.Context, []blocks.Block) error { return nil }

func (discardBlockstore) AllKeysChan(ctx context.Context) (<-chan cid.Cid, error) {
	ch := make(chan cid.Cid)
	close(ch)
	return ch, nil
}

// countingReader accumulates the bytes that pass through it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
