//go:build js

package media_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

// TestBrowserTierFetchThenServe is the wasmtest expression of ticket
// 02's leech→peer flip, and it can only run under the browser runtime:
// it drives the exact call sequence the WASM tier performs when a blob
// arrives over a WebRTC data channel and is later served back out to a
// peer — the sequence that, before the blobfile seam, died at the first
// CreateTemp because Go's js/wasm syscalls refuse every fs op.
//
// The fetch closure obeys rtc.Manager's contract rather than mocking
// it: a blobfile.CreateTemp path, bytes written, Close before return —
// Close is what publishes bytes under a name in the js twin, exactly as
// it is on disk natively. Everything after is the module's own path:
// hash gate, storeBlob, store row, OpenServe.
func TestBrowserTierFetchThenServe(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx := newFixture(t, "bytes that crossed a data channel")
	var mod *media.Media

	src := &media.WebRTCSource{}
	src.SetFetch(
		func(ctx context.Context, sha256, cid string, candidates []string) (string, error) {
			if len(candidates) == 0 {
				return "", os.ErrNotExist
			}
			f, err := blobfile.CreateTemp("", "hyfae-rtc-*")
			if err != nil {
				return "", err
			}
			if _, err := f.Write(fx.Bytes); err != nil {
				f.Close()
				return "", err
			}
			if err := f.Close(); err != nil {
				return "", err
			}
			return f.Name(), nil
		},
		func(ctx context.Context, sha256 string) []string {
			return []string{"peer-known-by-rank"}
		},
	)

	alice := newUser(t, net, func(m *media.Media) {
		mod = m
		m.AddSource(src)
	})

	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{SHA256: fx.SHA256, CID: fixtureCID(t, fx)}, &got)
	if got.Source != "webrtc" {
		t.Fatalf("source = %q, want webrtc", got.Source)
	}

	// The second get resolves local: the blob survived the walk inside
	// the tab-session store — which is precisely what the js twin
	// claims (in-tab persistence; surviving a reload is OPFS's story,
	// and its honest answer after one is a miss that self-heals).
	var again media.GetResponse
	alice.handle(t, "get", media.GetRequest{CID: fixtureCID(t, fx)}, &again)
	if again.Source != media.SourceLocal {
		t.Fatalf("second get source = %q, want local", again.Source)
	}

	// "Share what you fetch", browser half: a who-has for these bytes
	// now answers from OpenServe with exactly what was fetched. This is
	// the serve leg a browser node could never complete before — under
	// ENOSYS it could not reopen even its own fresh fetch.
	rc, size, err := mod.OpenServe(context.Background(), fx.SHA256)
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	defer rc.Close()
	if size != int64(len(fx.Bytes)) {
		t.Fatalf("serve size %d, want %d", size, len(fx.Bytes))
	}
	served, err := io.ReadAll(rc)
	if err != nil || string(served) != string(fx.Bytes) {
		t.Fatalf("served %q (%v), want the fetched bytes", served, err)
	}

	// The decline posture holds on this runtime too: an unwired rung
	// costs the walk nothing, an unheld blob stays a loud miss on both
	// doors — never a phantom hit from the in-memory twin.
	src.SetFetch(nil, nil)
	never := newFixture(t, "held by nobody")
	if _, _, err := mod.OpenServe(context.Background(), never.SHA256); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unheld OpenServe = %v, want decline", err)
	}
	payload, err := json.Marshal(media.GetRequest{SHA256: never.SHA256})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, err := alice.engine.Handle(context.Background(), "media", "get", payload); err == nil {
		t.Fatal("unwired webrtc rung must fall through to a get error, not a phantom hit")
	}
}
