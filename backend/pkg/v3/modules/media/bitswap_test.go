package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// The Bitswap source's own contract (lvp-finishing ticket 05): decline
// fast when there is nothing to ask (no CID, no host wired), hand back
// the closure's temp path when there is, and swap cleanly when the
// host goes away again.
func TestBitswapSource_DeclinesWithoutCIDOrHost(t *testing.T) {
	b := &BitswapSource{}

	if _, err := b.Fetch(context.Background(), FetchQuery{SHA256: "abc"}); !os.IsNotExist(err) {
		t.Fatalf("no-cid fetch err = %v, want os.ErrNotExist", err)
	}

	b.SetFetch(func(ctx context.Context, rootCID string) (string, error) {
		t.Fatal("fetch closure must not be called when the query has no CID")
		return "", nil
	})
	if _, err := b.Fetch(context.Background(), FetchQuery{SHA256: "abc"}); !os.IsNotExist(err) {
		t.Fatalf("no-cid fetch err with host wired = %v, want os.ErrNotExist", err)
	}
}

func TestBitswapSource_UsesTheWiredClosure(t *testing.T) {
	b := &BitswapSource{}
	want := filepath.Join(t.TempDir(), "via-swarm")
	if err := blobfile.WriteFile(want, []byte("bytes")); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	var gotCID string
	b.SetFetch(func(_ context.Context, rootCID string) (string, error) {
		gotCID = rootCID
		return want, nil
	})

	path, err := b.Fetch(context.Background(), FetchQuery{CID: "bafyabc", SHA256: "abc"})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	if gotCID != "bafyabc" {
		t.Fatalf("closure saw cid %q, want bafyabc", gotCID)
	}
	if b.Kind() != "bitswap" {
		t.Fatalf("Kind = %q, want bitswap", b.Kind())
	}
}

func TestBitswapSource_ClearingTheClosureDeclinesAgain(t *testing.T) {
	b := &BitswapSource{}
	b.SetFetch(func(ctx context.Context, rootCID string) (string, error) {
		return t.TempDir() + "/x", nil
	})
	b.SetFetch(nil)
	if _, err := b.Fetch(context.Background(), FetchQuery{CID: "bafyabc"}); !os.IsNotExist(err) {
		t.Fatalf("fetch after clear err = %v, want os.ErrNotExist", err)
	}
}
