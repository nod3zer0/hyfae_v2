package media_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// seedBlob plants a store row and the file it names — the state a
// completed fetch (or a put) leaves behind — and returns the path.
func seedBlob(t *testing.T, u *user, mod *media.Media, data []byte) (string, string) {
	t.Helper()
	fx := newFixture(t, string(data))
	path := filepath.Join(u.dir, "blob.bin")
	if err := blobfile.WriteFile(path, data); err != nil {
		t.Fatalf("write blob: %v", err)
	}
	if err := u.store.Media().Put(context.Background(), repository.MediaBlob{
		CID: fixtureCID(t, fx), SHA256: fx.SHA256, DataPath: path, Size: int64(len(data)),
	}); err != nil {
		t.Fatalf("store Put: %v", err)
	}
	return fx.SHA256, path
}

func openServeUser(t *testing.T) (*user, *media.Media) {
	t.Helper()
	var mod *media.Media
	u := newUser(t, &enginetest.FakeNetwork{}, func(m *media.Media) { mod = m })
	return u, mod
}

// TestOpenServeServesHeldBytes is the serve half of "share what you
// fetch": a row plus its file, and OpenServe hands back a reader over
// exactly those bytes from the top (the verification read must not
// leave the cursor at EOF) plus the size the OK frame will promise.
func TestOpenServeServesHeldBytes(t *testing.T) {
	u, mod := openServeUser(t)
	data := []byte("a blob served as faithfully as it was fetched")
	sha, _ := seedBlob(t, u, mod, data)

	rc, size, err := mod.OpenServe(context.Background(), sha)
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	defer rc.Close()
	if size != int64(len(data)) {
		t.Fatalf("size %d, want %d", size, len(data))
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read serve: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("served %q, want %q", got, data)
	}
}

// TestOpenServeRotMeansDrop: a file whose bytes no longer match its
// sha256 — the corrupt local-hit rule, pointed at the serve path. A
// node that cannot vouch for the bytes does not stream them under a
// hash that provably does not cover them; the row and the orphan go
// away and the next media.get heals it from another source. Serving
// the rot "just this once" is the corruption story this posture exists
// to make impossible.
func TestOpenServeRotMeansDrop(t *testing.T) {
	u, mod := openServeUser(t)
	_, path := seedBlob(t, u, mod, []byte("honest bytes"))

	// Rot the file under the row: different content under an
	// unchanged row - what a silent disk bit or truncated write looks like.
	if err := blobfile.WriteFile(path, []byte("rotten bytes, tampered in pla")); err != nil {
		t.Fatalf("rot: %v", err)
	}
	fx := newFixture(t, "honest bytes")
	_, _, err := mod.OpenServe(context.Background(), fx.SHA256)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("corrupt serve: %v, want decline", err)
	}
	if _, statErr := blobfile.Stat(path); statErr == nil {
		t.Fatal("orphaned corrupt file survived the drop")
	}
	if _, err := u.store.Media().GetBySHA256(context.Background(), fx.SHA256); err == nil {
		t.Fatal("row for corrupt bytes survived the drop — next who-has would re-claim it")
	}
}

// TestOpenServeMissesAreQuiet: not held, unreadable, or empty-sha all
// answer os.ErrNotExist — the who-has decline that keeps this node from
// ever claiming a blob it will fail to stream mid-session.
func TestOpenServeMissesAreQuiet(t *testing.T) {
	u, mod := openServeUser(t)

	if _, _, err := mod.OpenServe(context.Background(), newFixture(t, "never held").SHA256); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("miss: %v", err)
	}
	if _, _, err := mod.OpenServe(context.Background(), ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty sha: %v", err)
	}

	// Row present, file gone (an evictor race, a manual rm): same
	// decline, and the dangling row goes the way of the corrupt one.
	fx := newFixture(t, "row without a file")
	gone := filepath.Join(u.dir, "gone.bin")
	if err := u.store.Media().Put(context.Background(), repository.MediaBlob{
		CID: fixtureCID(t, fx), SHA256: fx.SHA256, DataPath: gone, Size: 1,
	}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, _, err := mod.OpenServe(context.Background(), fx.SHA256); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := u.store.Media().GetBySHA256(context.Background(), fx.SHA256); err == nil {
		t.Fatal("dangling row survived — the node would keep claiming bytes it cannot open")
	}
}
