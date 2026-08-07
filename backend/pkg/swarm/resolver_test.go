//go:build !nop2p

package swarm

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

func newResolverTestDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestResolveBlock_EmptySHA256ReturnsFallbackImmediately(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	fallback := "https://blossom.example/fallback"
	got := ResolveBlock(ctx, db, "", "author-pub", fallback)
	if got != fallback {
		t.Errorf("ResolveBlock = %q, want %q", got, fallback)
	}
}

func TestResolveBlock_LocalHit(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	const sha256Hex = "local0000000000000000000000000000000000000000000000000000000000"
	if err := db.Q.UpsertP2PBlock(ctx, dbgen.UpsertP2PBlockParams{
		Cid: "bafy-local", Sha256Hash: sha256Hex, DataPath: "/dev/null", SizeBytes: 1, Pinned: 1,
	}); err != nil {
		t.Fatalf("seed local block: %v", err)
	}
	if err := db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "swarm.gateway_url", Value: "http://own-gateway:4002"}); err != nil {
		t.Fatalf("set gateway_url: %v", err)
	}

	got := ResolveBlock(ctx, db, sha256Hex, "author-pub", "https://blossom.example/fallback")
	want := "http://own-gateway:4002/blocks/" + sha256Hex
	if got != want {
		t.Errorf("ResolveBlock = %q, want %q", got, want)
	}
}

func TestResolveBlock_AuthorOnline(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	const authorPub = "author-pub"
	if err := db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub: authorPub, PeerID: "peer-author", Multiaddrs: "[]",
		HttpGateway: srv.URL, YggAddr: "", ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed peer addr: %v", err)
	}

	got := ResolveBlock(ctx, db, "sha-not-local", authorPub, "https://blossom.example/fallback")
	want := srv.URL + "/blocks/sha-not-local"
	if got != want {
		t.Errorf("ResolveBlock = %q, want %q", got, want)
	}
}

func TestResolveBlock_AuthorOfflineFallsBackToBlossom(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	const authorPub = "author-pub"
	// A real-but-closed loopback port: connection is refused immediately
	// rather than hanging until the probe timeout.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	deadURL := "http://" + ln.Addr().String()
	ln.Close()

	if err := db.Q.UpsertPeerAddr(ctx, dbgen.UpsertPeerAddrParams{
		NostrPub: authorPub, PeerID: "peer-author", Multiaddrs: "[]",
		HttpGateway: deadURL, YggAddr: "", ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("seed peer addr: %v", err)
	}

	fallback := "https://blossom.example/fallback"
	got := ResolveBlock(ctx, db, "sha-not-local", authorPub, fallback)
	if got != fallback {
		t.Errorf("ResolveBlock = %q, want fallback %q", got, fallback)
	}
}

func TestResolveBlock_NoAuthorFallsBackToBlossom(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	fallback := "https://blossom.example/fallback"
	got := ResolveBlock(ctx, db, "sha-anything", "", fallback)
	if got != fallback {
		t.Errorf("ResolveBlock = %q, want fallback %q", got, fallback)
	}
}
