//go:build js

package media_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// The browser-tier reload rule, in the only runtime that can pin it
// (the wasmtest suite — under a native build the predicate answers
// false and the test would grade the wrong tier): a store row whose
// bytes were js-twin memory died with the last tab. After a reload
// EVERY row points at a dead key, and the module's reaction is
// tier-split:
//
//   - a PINNED row (an own upload, a pinned feed blob) survives: the
//     row is the durable index of identity-held bytes, and dropping it
//     erased own avatars every restart (live 2026-12-06). The walk
//     still runs (P2P, then HTTP when the imeta carried a mirror); a
//     source that answers re-lands the bytes under the same path via
//     adoptBlob.
//   - a cache row keeps the native corrupt-file posture: drop and let
//     the next fetch heal it.

func volatilePath(cid string) string {
	return "/hyfae-mem/media/" + cid
}

func sha256HexOf(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func putRow(t *testing.T, u *user, cid, sha string, pinned bool) {
	t.Helper()
	if err := u.store.Media().Put(context.Background(), repository.MediaBlob{
		CID: cid, SHA256: sha, DataPath: volatilePath(cid), Size: 4, Pinned: pinned,
	}); err != nil {
		t.Fatalf("put row: %v", err)
	}
}

func getViaEngine(t *testing.T, u *user, sha string) (string, error) {
	t.Helper()
	payload, err := u.engine.Handle(context.Background(), "media", "get",
		[]byte(`{"sha256":"`+sha+`"}`))
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func cidOf(suffix string) string {
	return "bafk" + strings.Repeat(suffix, 55)
}

// TestBrowserReload_PinnedRowSurvivesDeadMemoryPath: the walk fails
// (no sources in this fixture), the user sees the unresolved state —
// but the row (the recovery anchor: pin flag, cid mapping) is intact
// for the next session that DOES reach a holder.
func TestBrowserReload_PinnedRowSurvivesDeadMemoryPath(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{}, nil)
	sha := sha256HexOf("own avatar bytes")
	cid := cidOf("a")
	putRow(t, u, cid, sha, true)

	if _, getErr := getViaEngine(t, u, sha); getErr == nil {
		t.Fatalf("expected the walk to fail (no sources configured), got a response")
	}

	row, err := u.store.Media().GetBySHA256(context.Background(), sha)
	if err != nil {
		t.Fatalf("pinned row was deleted by the dead-path walk: %v", err)
	}
	if !row.Pinned {
		t.Fatalf("pinned row lost its pin flag")
	}
	if row.DataPath != volatilePath(cid) {
		t.Fatalf("row path mutated: %q", row.DataPath)
	}
}

// TestBrowserReload_CacheRowDroppedByDeadMemoryPath: the corrupt
// posture for unpinned rows — the walk deletes it so eviction and
// refetch start from a clean slate.
func TestBrowserReload_CacheRowDroppedByDeadMemoryPath(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{}, nil)
	sha := sha256HexOf("some feed attachment")
	putRow(t, u, cidOf("b"), sha, false)

	if _, getErr := getViaEngine(t, u, sha); getErr == nil {
		t.Fatalf("expected the walk to fail (no sources configured), got a response")
	}
	if _, err := u.store.Media().GetBySHA256(context.Background(), sha); err == nil {
		t.Fatalf("cache row survived the dead-path walk, want dropped")
	}
}

// The shape production actually writes (2026-12-09 live finding): the
// store path is dataDir/media/<cid> — "/opfs/media/..." on the web
// tier — not the temp root the volatilePath helper above names. The
// first IsVolatilePath keyed on that prefix, so every real pinned row
// failed the predicate and was deleted as corrupt after a reload;
// demo seed avatars vanished (the storage.media readout showed the
// pinned row's bytes "missing or unsupported on this platform" while
// the row survived, and the unpinned rows were gone outright). The
// pinned arm must hold for the store-path shape too.
func TestBrowserReload_PinnedRowSurvivesStorePathShape(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{}, nil)
	sha := sha256HexOf("own avatar bytes under the store path")
	cid := cidOf("c")
	storePath := filepath.Join(u.dir, "media", cid)
	if err := u.store.Media().Put(context.Background(), repository.MediaBlob{
		CID: cid, SHA256: sha, DataPath: storePath, Size: 4, Pinned: true,
	}); err != nil {
		t.Fatalf("put row: %v", err)
	}

	if _, getErr := getViaEngine(t, u, sha); getErr == nil {
		t.Fatalf("expected the walk to fail (no sources configured), got a response")
	}

	row, err := u.store.Media().GetBySHA256(context.Background(), sha)
	if err != nil {
		t.Fatalf("pinned store-path row was deleted by the dead-path walk: %v", err)
	}
	if !row.Pinned {
		t.Fatalf("pinned store-path row lost its pin flag")
	}
	if row.DataPath != storePath {
		t.Fatalf("row path mutated: %q", row.DataPath)
	}
}

// And its cache-row counterpart: an unpinned row under the store-path
// shape keeps the native drop rule.
func TestBrowserReload_CacheRowDroppedStorePathShape(t *testing.T) {
	u := newUser(t, &enginetest.FakeNetwork{}, nil)
	sha := sha256HexOf("some feed attachment under the store path")
	putRow(t, u, cidOf("d"), sha, false)

	if _, getErr := getViaEngine(t, u, sha); getErr == nil {
		t.Fatalf("expected the walk to fail (no sources configured), got a response")
	}
	if _, err := u.store.Media().GetBySHA256(context.Background(), sha); err == nil {
		t.Fatalf("cache store-path row survived the dead-path walk, want dropped")
	}
}
