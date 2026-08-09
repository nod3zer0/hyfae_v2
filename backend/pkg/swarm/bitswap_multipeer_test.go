//go:build !nop2p

package swarm

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ipfs/go-cid"
)

// allBlockCIDsExcept returns every CID in bs's blockstore other than skip
// (used to get a file's leaf blocks without its DAG root).
func allBlockCIDsExcept(t *testing.T, ctx context.Context, bs *SQLiteBlockstore, skip cid.Cid) []cid.Cid {
	t.Helper()
	ch, err := bs.AllKeysChan(ctx)
	if err != nil {
		t.Fatalf("AllKeysChan: %v", err)
	}
	var out []cid.Cid
	for c := range ch {
		if c != skip {
			out = append(out, c)
		}
	}
	return out
}

// testPeerCandidate builds the same (PeerID, Multiaddrs) shape
// Prefetcher.bitswapCandidates reads from p2p_peer_addr rows in production,
// directly from a real testPeer's own libp2p host — this test exercises the
// connect+fetch mechanism itself, not the SQL discovery query (already
// exercised, for the HTTP tier, by discoverPeers' existing tests).
func testPeerCandidate(t *testing.T, p *testPeer) bitswapCandidate {
	t.Helper()
	addrs := p.host.Host.Addrs()
	if len(addrs) == 0 {
		t.Fatalf("peer %s has no listen addresses", p.nostrPub)
	}
	full := addrs[0].String() + "/p2p/" + p.host.PeerID.String()
	b, err := json.Marshal([]string{full})
	if err != nil {
		t.Fatalf("marshal multiaddrs: %v", err)
	}
	return bitswapCandidate{peerID: p.host.PeerID.String(), multiaddrs: string(b)}
}

// TestPrefetcher_BitswapFetchesChunksFromMultiplePeers proves the core claim
// of the Bitswap redesign: a file whose blocks are split across two peers,
// with neither holding the complete set, can still be reconstructed by a
// third peer that connects to both and lets Bitswap pull whatever each has
// — i.e. it really does download different chunks from different people.
func TestPrefetcher_BitswapFetchesChunksFromMultiplePeers(t *testing.T) {
	ctx := context.Background()

	peerA := newTestPeer(t, "pub-a", []string{})
	peerB := newTestPeer(t, "pub-b", []string{yggPeerURI(peerA)})
	peerC := newTestPeer(t, "pub-c", []string{yggPeerURI(peerA)})
	waitForYggMesh(t, []*testPeer{peerA, peerB, peerC}, 30*time.Second)

	// Build the same file on both A and B independently — deterministic
	// content-addressing means identical input produces identical CIDs, so
	// this simulates "two peers who both fetched/uploaded this file" without
	// needing a real transfer between them first.
	data := make([]byte, 600*1024) // > boxo's default 256KiB chunk size
	if _, err := cryptorand.Read(data); err != nil {
		t.Fatalf("generate random data: %v", err)
	}
	sum := sha256.Sum256(data)
	sha256Hex := hex.EncodeToString(sum[:])

	path := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write source file: %v", err)
	}

	rootA, gotA, err := peerA.host.BS.PutFileChunked(ctx, path)
	if err != nil {
		t.Fatalf("PutFileChunked on A: %v", err)
	}
	rootB, gotB, err := peerB.host.BS.PutFileChunked(ctx, path)
	if err != nil {
		t.Fatalf("PutFileChunked on B: %v", err)
	}
	if rootA != rootB {
		t.Fatalf("expected identical deterministic root CID on both peers, got %s vs %s", rootA, rootB)
	}
	if gotA != sha256Hex || gotB != sha256Hex {
		t.Fatalf("sha256 mismatch: A=%s B=%s want %s", gotA, gotB, sha256Hex)
	}

	// Split the leaf blocks between A and B so neither alone has the full file.
	leaves := allBlockCIDsExcept(t, ctx, peerA.host.BS, rootA)
	if len(leaves) < 2 {
		t.Fatalf("test file didn't chunk into enough blocks to split (%d)", len(leaves))
	}
	half := len(leaves) / 2
	for i, c := range leaves {
		if i < half {
			if err := peerB.host.BS.DeleteBlock(ctx, c); err != nil {
				t.Fatalf("delete block from B: %v", err)
			}
		} else {
			if err := peerA.host.BS.DeleteBlock(ctx, c); err != nil {
				t.Fatalf("delete block from A: %v", err)
			}
		}
	}

	// Sanity check the split actually happened.
	totalBlocks := len(leaves) + 1 // + root
	if n := countBlocks(t, ctx, peerA.host.BS); n >= totalBlocks {
		t.Fatalf("peer A unexpectedly still has all %d blocks (has %d)", totalBlocks, n)
	}
	if n := countBlocks(t, ctx, peerB.host.BS); n >= totalBlocks {
		t.Fatalf("peer B unexpectedly still has all %d blocks (has %d)", totalBlocks, n)
	}

	// Peer C starts with none of the blocks and no existing connection to
	// A or B — connect to both, then fetch. If Bitswap can only reach one
	// of them, or can't combine partial sets, this fails.
	candidates := []bitswapCandidate{testPeerCandidate(t, peerA), testPeerCandidate(t, peerB)}
	if !peerC.prefetcher.connectCandidates(ctx, candidates) {
		t.Fatalf("connectCandidates: failed to connect to either peer")
	}

	fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := peerC.prefetcher.fetchViaBitswap(fetchCtx, rootA, sha256Hex); err != nil {
		t.Fatalf("fetchViaBitswap: %v", err)
	}

	// Confirm C now has the complete, correct file — purely locally (nil
	// exchange), proving the fetch actually persisted every block, not just
	// streamed bytes through without saving them.
	r, err := peerC.host.BS.OpenFile(ctx, rootA, nil)
	if err != nil {
		t.Fatalf("OpenFile on C after fetch: %v", err)
	}
	defer r.Close()

	gotData, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read reconstructed file on C: %v", err)
	}
	gotSum := sha256.Sum256(gotData)
	if hex.EncodeToString(gotSum[:]) != sha256Hex {
		t.Fatalf("reconstructed file on C has wrong hash: got %x, want %s", gotSum, sha256Hex)
	}
}
