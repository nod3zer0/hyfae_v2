package media_test

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

func TestMedia_EphemeralGetDoesNotPersistBlob(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx := newFixture(t, "review without retention")
	var fetches atomic.Int32
	source := media.NewSourceFunc("mirror", func(ctx context.Context, q media.FetchQuery) (string, error) {
		fetches.Add(1)
		path := filepath.Join(t.TempDir(), "review")
		if err := blobfile.WriteFile(path, fx.Bytes); err != nil {
			return "", err
		}
		return path, nil
	})
	alice := newUser(t, net, func(m *media.Media) { m.AddSource(source) })

	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{SHA256: fx.SHA256, CID: fixtureCID(t, fx), Ephemeral: true}, &got)
	if got.Kept || !got.Transient || got.NotKeptReason != "explicit-review" {
		t.Fatalf("ephemeral response = %+v", got)
	}
	if _, err := alice.store.Media().GetBySHA256(context.Background(), fx.SHA256); err == nil {
		t.Fatal("ephemeral review created a durable media row")
	}
	data, err := blobfile.ReadFile(got.Path)
	if err != nil || string(data) != string(fx.Bytes) {
		t.Fatalf("review bytes = %q (%v)", data, err)
	}

	// The transient render path remains reusable without another network fetch.
	alice.handle(t, "get", media.GetRequest{SHA256: fx.SHA256, CID: fixtureCID(t, fx), Ephemeral: true}, &got)
	if fetches.Load() != 1 {
		t.Fatalf("source fetches = %d, want one", fetches.Load())
	}
}
