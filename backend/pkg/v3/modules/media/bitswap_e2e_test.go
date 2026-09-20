//go:build !nop2p

package media_test

// The end-to-end claim of lvp-finishing ticket 05, at the layer it
// lives: one node's bytes, fetched by another through the media module's
// BitswapSource over a real (mocknet-virtual) Bitswap exchange. The
// mocknet host wiring below mirrors pkg/swarm's NewSwarmHost exactly
// (same bsnet/bitswap.New/SQLiteBlockstore composition) minus the
// socket-and-yggdrasil layer, which is that package's own covered
// territory — what this proves is the media-side chain: put on the
// seeder → PutFileChunked into its blockstore → BitswapSource.Fetch from
// a fetcher node that started with nothing → sha256-verified bytes
// landing in the fetcher's v3 store through the standard media.get.

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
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
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	bs, err := swarm.NewSQLiteBlockstore(db, t.TempDir())
	if err != nil {
		t.Fatalf("blockstore %s: %v", name, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	exch := bitswap.New(ctx, bsnet.NewFromIpfsHost(h), routinghelpers.Null{}, bs)
	t.Cleanup(func() { exch.Close() })
	return &bitswapPeer{host: h, bs: bs, exch: exch}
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

	// The fetcher node: the real media module with the real
	// BitswapSource, whose closure is the same reconstruct-to-temp-file
	// bridge the FFI composition root installs (cmd/hyfae_ffi/engine.go).
	bitswapSrc := &media.BitswapSource{}
	bitswapSrc.SetFetch(func(ctx context.Context, rootCID string) (string, error) {
		c, err := cid.Decode(rootCID)
		if err != nil {
			return "", err
		}
		tmp, err := media.NewTempFilePath()
		if err != nil {
			return "", err
		}
		r, err := fetcher.bs.OpenFile(ctx, c, fetcher.exch)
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
	})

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
