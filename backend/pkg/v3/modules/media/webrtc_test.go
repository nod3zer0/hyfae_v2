package media_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

// The webrtc source is the ladder's thinnest rung: all its judgment
// lives in the closures the composition root installs, so the tests here
// are exactly the two contracts the ladder relies on — decline loudly
// enough to be fast, pass through faithfully enough to be trusted.

func TestWebRTCSourceDeclinesQuietly(t *testing.T) {
	src := &media.WebRTCSource{}

	// Unwired: the manager never came up (feature off, or still
	// booting). ErrNotExist, not an error the user would ever see.
	if _, err := src.Fetch(context.Background(), media.FetchQuery{SHA256: "ab"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unwired fetch: %v", err)
	}

	// Wired but nobody to ask — the candidate list is the ranking
	// policy's answer, and "nobody" must cost the ladder nothing.
	called := false
	src.SetFetch(func(context.Context, string, string, []string) (string, error) {
		called = true
		return "", errors.New("must not be reached")
	}, func(context.Context, string) []string { return nil })
	if _, err := src.Fetch(context.Background(), media.FetchQuery{SHA256: "ab"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no-candidates fetch: %v", err)
	}
	if called {
		t.Fatal("fetch closure ran with zero candidates")
	}

	// No sha256: nothing to x-tag, nothing to verify. Decline before
	// even consulting the peer view.
	src.SetFetch(func(context.Context, string, string, []string) (string, error) {
		called = true
		return "", errors.New("must not be reached")
	}, func(context.Context, string) []string { return []string{"peer"} })
	if _, err := src.Fetch(context.Background(), media.FetchQuery{CID: "bafy"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("sha256-less fetch: %v", err)
	}
	if called {
		t.Fatal("fetch closure ran without a sha256 to verify against")
	}
	if got := src.Kind(); got != "webrtc" {
		t.Fatalf("Kind() = %q", got)
	}
}

func TestWebRTCSourcePrependsAuthorCandidate(t *testing.T) {
	src := &media.WebRTCSource{}
	var gotPeers []string
	src.SetFetch(func(_ context.Context, _, _ string, peers []string) (string, error) {
		gotPeers = peers
		return "/tmp/hyfae-rtc-author", nil
	}, func(context.Context, string) []string { return []string{"capabilityPeer"} })

	path, err := src.Fetch(context.Background(), media.FetchQuery{
		SHA256: "cafe", CID: "bafyZ", Author: "author",
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if path != "/tmp/hyfae-rtc-author" {
		t.Fatalf("path = %q", path)
	}
	if len(gotPeers) != 2 || gotPeers[0] != "author" || gotPeers[1] != "capabilityPeer" {
		t.Fatalf("peers = %v, want author first then capability peers", gotPeers)
	}

	// An author already returned by capability discovery is not asked
	// twice: the candidate list stays one peer per identity.
	_, err = src.Fetch(context.Background(), media.FetchQuery{
		SHA256: "cafe", Author: "capabilityPeer",
	})
	if err != nil {
		t.Fatalf("Fetch with known author: %v", err)
	}
	if len(gotPeers) != 1 || gotPeers[0] != "capabilityPeer" {
		t.Fatalf("peers = %v, want one deduplicated candidate", gotPeers)
	}
}

func TestWebRTCSourcePassesThrough(t *testing.T) {
	src := &media.WebRTCSource{}
	var gotSha, gotCid string
	var gotPeers []string
	var gotDeadline time.Duration
	src.SetFetch(func(ctx context.Context, sha, cid string, peers []string) (string, error) {
		gotSha, gotCid, gotPeers = sha, cid, peers
		if dl, ok := ctx.Deadline(); ok {
			gotDeadline = time.Until(dl)
		}
		return "/tmp/hyfae-rtc-hit", nil
	}, func(_ context.Context, sha string) []string {
		if sha != "cafe" {
			t.Errorf("candidates asked for %q", sha)
		}
		return []string{"browserPeer", "yggPeer"}
	})

	path, err := src.Fetch(context.Background(), media.FetchQuery{SHA256: "cafe", CID: "bafyZ"})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if path != "/tmp/hyfae-rtc-hit" {
		t.Fatalf("path: %q", path)
	}
	if gotSha != "cafe" || gotCid != "bafyZ" || len(gotPeers) != 2 || gotPeers[0] != "browserPeer" {
		t.Fatalf("hand-through sha=%q cid=%q peers=%v", gotSha, gotCid, gotPeers)
	}
	// The source applies its own FETCH_CAP on top of whatever the
	// caller's ctx carries — a closure that ignores deadlines still
	// cannot stall the walk past the ladder's patience.
	if gotDeadline <= 0 || gotDeadline > 25*time.Second+time.Second {
		t.Fatalf("fetch ctx deadline %v, want ≤ the 25s FETCH_CAP", gotDeadline)
	}

	// A closed parent reaches the closure as an already-dead ctx, and a
	// closure that watches it (every real one does — the manager's Fetch
	// selects on ctx everywhere) surfaces the error: the ladder learns
	// "stop asking", not a phantom temp path from a transfer that died.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	src.SetFetch(func(ctx context.Context, _, _ string, _ []string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}, func(context.Context, string) []string { return []string{"peer"} })
	if _, err := src.Fetch(cctx, media.FetchQuery{SHA256: "cafe"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled parent fetch: %v, want context.Canceled", err)
	}
}
