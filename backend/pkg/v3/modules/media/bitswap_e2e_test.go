//go:build !nop2p

package media_test

// The end-to-end claim of lvp-finishing ticket 05, at the layer it
// lives: one node's bytes, fetched by another through the media module's
// BitswapSource over a real (mocknet-virtual) Bitswap exchange. The
// mocknet host wiring below mirrors pkg/swarm's NewSwarmHost exactly
// (same bsnet/bitswap.New/SQLiteBlockstore composition) minus the
// socket-and-yggdrasil layer, which is that package's own covered
// territory — what this proves is the media-side chain: a file seeded into
// this node's blockstore → BitswapSource.Fetch from a fetcher node that started
// with nothing → sha256-verified bytes landing in the fetcher's v3 store through
// the standard media.get.
//
// Two shapes, because they answer different questions. The first seeds by hand
// and asks whether the fetch works. The second runs a real media.put and asks
// whether the CID that put handed back is one a peer can be answered by —
// ticket 04, invisible to the first shape because it never consulted the
// announcement.

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ipfs/boxo/bitswap"
	"github.com/ipfs/boxo/bitswap/network/bsnet"
	"github.com/ipfs/go-cid"
	mocknet "github.com/libp2p/go-libp2p/p2p/net/mock"
	"github.com/libp2p/go-libp2p/core/host"
	routinghelpers "github.com/libp2p/go-libp2p-routing-helpers"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// bitswapPeer is a mocknet host with the exact blockstore+bitswap
// wiring pkg/swarm's NewSwarmHost builds, minus sockets/yggdrasil —
// this test exercises the media chain, not the transport.
type bitswapPeer struct {
	host host.Host
	bs   *swarm.SQLiteBlockstore
	exch *bitswap.Bitswap
}

func newBitswapPeer(t *testing.T, mn mocknet.Mocknet, name string) *bitswapPeer {
	t.Helper()
	h, err := mn.GenPeer()
	if err != nil {
		t.Fatalf("gen peer %s: %v", name, err)
	}
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	bs, err := swarm.NewSQLiteBlockstore(db.P2P(), t.TempDir())
	if err != nil {
		t.Fatalf("blockstore %s: %v", name, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	exch := bitswap.New(ctx, bsnet.NewFromIpfsHost(h), routinghelpers.Null{}, bs)
	t.Cleanup(func() { exch.Close() })
	return &bitswapPeer{host: h, bs: bs, exch: exch}
}

// bitswapFetchClosure is the reconstruct-to-temp-file bridge the FFI
// composition root installs into the source (cmd/hyfae_ffi/wire_swarm.go),
// spelled once so every cross-node test here runs over the same bridge.
func bitswapFetchClosure(peer *bitswapPeer) func(ctx context.Context, rootCID string) (string, error) {
	return func(ctx context.Context, rootCID string) (string, error) {
		c, err := cid.Decode(rootCID)
		if err != nil {
			return "", err
		}
		tmp, err := media.NewTempFilePath()
		if err != nil {
			return "", err
		}
		r, err := peer.bs.OpenFile(ctx, c, peer.exch)
		if err != nil {
			os.Remove(tmp)
			return "", err
		}
		defer r.Close()
		f, err := os.Create(tmp)
		if err != nil {
			os.Remove(tmp)
			return "", err
		}
		if _, err := io.Copy(f, r); err != nil {
			f.Close()
			os.Remove(tmp)
			return "", err
		}
		if err := f.Close(); err != nil {
			os.Remove(tmp)
			return "", err
		}
		return tmp, nil
	}
}

func TestMedia_BitswapSourceFetchesFromAnotherNodeEndToEnd(t *testing.T) {
	ctx := context.Background()
	mn := mocknet.New()

	seeder := newBitswapPeer(t, mn, "seeder")
	fetcher := newBitswapPeer(t, mn, "fetcher")
	if err := mn.LinkAll(); err != nil {
		t.Fatalf("link: %v", err)
	}
	if err := mn.ConnectAllButSelf(); err != nil {
		t.Fatalf("connect: %v", err)
	}

	// The blob: big enough to chunk (> boxo's 256KiB), so the fetch
	// really walks a multi-block DAG through Bitswap, not a single raw
	// leaf that would test nothing about block assembly.
	data := make([]byte, 600*1024)
	if _, err := cryptorand.Read(data); err != nil {
		t.Fatalf("generate data: %v", err)
	}
	sum := sha256.Sum256(data)
	sha256Hex := hex.EncodeToString(sum[:])

	src := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	// The seeder already has the file: PutFileChunked is what the old
	// engine's media upload did, and what the swarm serves.
	root, gotSha, err := seeder.bs.PutFileChunked(ctx, src)
	if err != nil {
		t.Fatalf("PutFileChunked: %v", err)
	}
	if gotSha != sha256Hex {
		t.Fatalf("chunked sha = %s, want %s", gotSha, sha256Hex)
	}

	// The fetcher node: the real media module with the real BitswapSource,
	// over the same bridge the FFI composition root installs.
	bitswapSrc := &media.BitswapSource{}
	bitswapSrc.SetFetch(bitswapFetchClosure(fetcher))

	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net, func(m *media.Media) {
		m.AddSource(bitswapSrc)
		m.AddSource(media.HTTPSource{})
	})

	// The fetcher's v3 store starts empty; the only way media.get can
	// succeed is the Bitswap tier pulling the DAG from the seeder over
	// the (virtual) swarm.
	var got media.GetResponse
	bob.handle(t, "get", media.GetRequest{CID: root.String(), SHA256: sha256Hex}, &got)
	if got.Source != "bitswap" {
		t.Fatalf("source = %q, want bitswap", got.Source)
	}
	if got.SHA256 != sha256Hex {
		t.Fatalf("sha256 = %s, want %s", got.SHA256, sha256Hex)
	}
	fetched, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatalf("read fetched: %v", err)
	}
	if string(fetched) != string(data) {
		t.Fatalf("fetched bytes differ from the original (%d vs %d bytes)", len(fetched), len(data))
	}

	// And the module's own gate already stored it: a second get is
	// served locally, the priority contract holding end to end.
	var second media.GetResponse
	bob.handle(t, "get", media.GetRequest{CID: root.String(), SHA256: sha256Hex}, &second)
	if second.Source != media.SourceLocal {
		t.Fatalf("second source = %q, want local (first fetch caches)", second.Source)
	}
}

// TestMedia_LargePutIsRetrievableByAnotherNode is ticket 04's round trip, run
// through the real put path rather than a hand-seeded blockstore: node A
// attaches a file bigger than one chunk, the fan-out seeds its blocks, and node
// B resolves it by the CID A's post would carry — the imeta tag's contents being
// exactly what media.put returned.
//
// The test above seeds by hand and then fetches, which is why it could stay
// green over the defect: it never asked what a put announces, only whether a
// chunked file can be pulled. Here the announcement is the subject. Before the
// fix, media.put named a 600 KiB attachment by the raw leaf of its sha256 while
// the bytes were seeded under their dag-pb root, so this fetch failed — and
// failed invisibly, since the uploader's own get is served from their disk
// either way.
func TestMedia_LargePutIsRetrievableByAnotherNode(t *testing.T) {
	ctx := context.Background()
	mn := mocknet.New()

	seeder := newBitswapPeer(t, mn, "seeder")
	fetcher := newBitswapPeer(t, mn, "fetcher")
	if err := mn.LinkAll(); err != nil {
		t.Fatalf("link: %v", err)
	}
	if err := mn.ConnectAllButSelf(); err != nil {
		t.Fatalf("connect: %v", err)
	}

	net := &enginetest.FakeNetwork{}

	// Node A: the media module with the production put fan-out, including its
	// refusal to report success when the bytes land under a different CID than
	// the one the module announced (cmd/hyfae_ffi/wire_swarm.go).
	alice := newUser(t, net, func(m *media.Media) {
		m.SetOnPut(func(ctx context.Context, rootCID, sha256Hex, dataPath string) error {
			root, seededSHA, err := seeder.bs.PutFileChunked(ctx, dataPath)
			if err != nil {
				return err
			}
			if root.String() != rootCID {
				return fmt.Errorf("seeded under %s, announced %s", root, rootCID)
			}
			if seededSHA != sha256Hex {
				return fmt.Errorf("seeded bytes hash to %s, announced %s", seededSHA, sha256Hex)
			}
			return nil
		})
	})

	// Node B: the same module, whose only source for this blob is the swarm.
	bob := newUser(t, net, func(m *media.Media) {
		src := &media.BitswapSource{}
		src.SetFetch(bitswapFetchClosure(fetcher))
		m.AddSource(src)
	})

	data := randomBlob(t, 600*1024)
	src := writeSourceFile(t, alice.dir, "photo.jpg.bin", data)

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: src}, &put)

	// The before-figure, stated as a fact about the blockstore rather than as a
	// fetch that would sit out its 45s timeout: the name media.put used to hand
	// back names a block that does not exist on the node holding the file, so no
	// peer could ever have answered a want for it.
	rawLeaf, err := media.SHA256ToCID(put.SHA256)
	if err != nil {
		t.Fatalf("SHA256ToCID: %v", err)
	}
	has, err := seeder.bs.Has(ctx, rawLeaf)
	if err != nil {
		t.Fatalf("blockstore.Has: %v", err)
	}
	if has {
		t.Fatalf("the seeder holds the raw leaf %s — this fixture is no longer the multi-block case the ticket is about", rawLeaf)
	}

	var got media.GetResponse
	bob.handle(t, "get", media.GetRequest{CID: put.CID, SHA256: put.SHA256}, &got)
	if got.Source != "bitswap" {
		t.Fatalf("source = %q, want bitswap (B holds nothing, so the swarm is the only answer)", got.Source)
	}
	if got.SHA256 != put.SHA256 {
		t.Fatalf("sha256 = %s, want %s", got.SHA256, put.SHA256)
	}
	fetched, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatalf("read fetched: %v", err)
	}
	if !bytes.Equal(fetched, data) {
		t.Fatalf("fetched %d bytes differing from the %d uploaded", len(fetched), len(data))
	}

	// And it entered B's store under the same name A announced — so the next
	// read of the same attachment is local, and the blob has one identity on
	// both nodes rather than one each.
	var second media.GetResponse
	bob.handle(t, "get", media.GetRequest{CID: put.CID, SHA256: put.SHA256}, &second)
	if second.Source != media.SourceLocal {
		t.Fatalf("second source = %q, want local (first fetch caches)", second.Source)
	}
	stored, err := bob.store.Media().Get(ctx, put.CID)
	if err != nil {
		t.Fatalf("B did not index the blob under the announced cid %s: %v", put.CID, err)
	}
	if stored.Size != int64(len(data)) {
		t.Fatalf("B recorded size %d for a %d byte blob", stored.Size, len(data))
	}
}
