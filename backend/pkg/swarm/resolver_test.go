//go:build !nop2p

package swarm

import (
	"context"
	"testing"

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
	got := ResolveBlock(ctx, db, "", fallback)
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

	got := ResolveBlock(ctx, db, sha256Hex, "https://blossom.example/fallback")
	want := "http://own-gateway:4002/blocks/" + sha256Hex
	if got != want {
		t.Errorf("ResolveBlock = %q, want %q", got, want)
	}
}

// TestResolveBlock_NotLocalFallsBackToBlossom covers what used to be a
// two-step chain (try the author's HTTP gateway, then Blossom) before
// cross-peer transfer became Bitswap-only — anything not already cached
// locally now goes straight to Blossom; the background prefetcher's
// tryBitswap (pkg/swarm/prefetch.go) is what fills the local cache for next
// time, out of band from this synchronous path.
func TestResolveBlock_NotLocalFallsBackToBlossom(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	fallback := "https://blossom.example/fallback"
	got := ResolveBlock(ctx, db, "sha-not-local", fallback)
	if got != fallback {
		t.Errorf("ResolveBlock = %q, want fallback %q", got, fallback)
	}
}

func TestResolveBlock_BlossomDisabledReturnsEmpty(t *testing.T) {
	ctx := context.Background()
	db := newResolverTestDB(t)

	if err := db.Q.SetConfig(ctx, dbgen.SetConfigParams{Key: "blossom.enabled", Value: "false"}); err != nil {
		t.Fatalf("disable blossom: %v", err)
	}

	got := ResolveBlock(ctx, db, "sha-not-local", "https://blossom.example/fallback")
	if got != "" {
		t.Errorf("ResolveBlock = %q, want empty (blossom disabled, nothing else resolves it)", got)
	}
}
