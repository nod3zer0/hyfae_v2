package retention_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

type mediaUser struct {
	*user
	media   *media.Media
	store   *sqlstore.SQLStore
	calls   *atomic.Int64
	dataDir string
}

func newMediaUser(t *testing.T, payload []byte) *mediaUser {
	t.Helper()
	u := newUser(t, false)
	// Build a second, file-backed store/engine so media files and accounting
	// share one real temporary directory rather than an in-memory estimate.
	u.engine.Shutdown(context.Background())
	u.store.Close()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := sqlstore.NewStore(filepath.Join(dir, "media.db"), sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "source.bin")
	if err := os.WriteFile(source, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := &atomic.Int64{}
	mediaModule := &media.Media{}
	mediaModule.AddSource(media.NewSourceFunc("fixture", func(context.Context, media.FetchQuery) (string, error) {
		calls.Add(1)
		copy := filepath.Join(dir, "download.bin")
		if err := os.WriteFile(copy, payload, 0o600); err != nil {
			return "", err
		}
		return copy, nil
	}))
	now := time.Unix(2_000_000_000, 0).UTC()
	mediaInfo := mediaModule.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaModule }
	e, err := engine.New(map[string]module.ModuleInfo{
		"retention": (&retention.Retention{}).HyfaeModule(), "media": mediaInfo,
	}, engine.WithSigner(id.Signer), engine.WithPublisher(&enginetest.FakeNetwork{}), engine.WithStore(store), engine.WithDataDir(dir),
		engine.WithNow(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()); _ = store.Close() })
	base := &user{id: id, store: store, engine: e, now: &now}
	return &mediaUser{user: base, media: mediaModule, store: store, calls: calls, dataDir: dir}
}

func mediaHandle(t *testing.T, u *mediaUser, op string, req, resp any) error {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := u.engine.Handle(context.Background(), "media", op, payload)
	if err != nil {
		return err
	}
	if resp != nil {
		return json.Unmarshal(out, resp)
	}
	return nil
}

func TestMedia_OversizedExplicitReadIsBoundedTransientWithoutRefetchLoop(t *testing.T) {
	u := newMediaUser(t, []byte("explicit bytes larger than a zero-byte cap"))
	setConfig(t, u.user, func(c *retention.RetentionConfig) { c.Global.MaxEvictableMediaBytes = new(int64(0)) })
	digest := sha256.Sum256([]byte("explicit bytes larger than a zero-byte cap"))
	request := media.GetRequest{SHA256: hex.EncodeToString(digest[:])}
	var first media.GetResponse
	if err := mediaHandle(t, u, "get", request, &first); err != nil {
		t.Fatal(err)
	}
	if first.Kept || !first.Transient || first.NotKeptReason == "" {
		t.Fatalf("oversized read was not honestly transient: %+v", first)
	}
	if _, err := u.store.Media().GetBySHA256(context.Background(), request.SHA256); err == nil {
		t.Fatal("transient payload entered durable media catalog")
	}
	var second media.GetResponse
	if err := mediaHandle(t, u, "get", request, &second); err != nil {
		t.Fatal(err)
	}
	if got := u.calls.Load(); got != 1 {
		t.Fatalf("redraw/refetch loop fetched %d times", got)
	}
	*u.now = u.now.Add(3 * time.Minute)
	if err := mediaHandle(t, u, "get", request, &second); err != nil {
		t.Fatal(err)
	}
	if got := u.calls.Load(); got != 2 {
		t.Fatalf("fixed expiry did not permit a new explicit read: %d", got)
	}
	request.Background = true
	if err := mediaHandle(t, u, "get", request, &media.GetResponse{}); !repository.IsRetainSkip(err) {
		t.Fatalf("background fetch was not a retain skip: %v", err)
	}
	_ = mediaHandle(t, u, "get", request, &media.GetResponse{})
	if got := u.calls.Load(); got != 3 {
		t.Fatalf("background denial loop fetched unexpectedly: %d", got)
	}
}

func TestMedia_PreAdmissionMakeRoomUsesActualFilesAndLRU(t *testing.T) {
	incoming := []byte("xy")
	u := newMediaUser(t, incoming)
	root := u.dataDir
	for _, item := range []struct {
		cid, sha string
		at       int64
	}{{"cid-a", "aaa", 1}, {"cid-b", "bbb", 2}} {
		path := filepath.Join(root, item.cid)
		if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := u.store.Media().Put(context.Background(), repository.MediaBlob{CID: item.cid, SHA256: item.sha, DataPath: path, Size: 3}); err != nil {
			t.Fatal(err)
		}
		if err := u.store.Media().Touch(context.Background(), item.cid, item.at); err != nil {
			t.Fatal(err)
		}
	}
	setConfig(t, u.user, func(c *retention.RetentionConfig) { c.Global.MaxEvictableMediaBytes = new(int64(6)) })
	if !fileExists(filepath.Join(root, "cid-a")) || !fileExists(filepath.Join(root, "cid-b")) {
		t.Fatal("at-cap cleanup deleted visible media")
	}
	digest := sha256.Sum256(incoming)
	var got media.GetResponse
	if err := mediaHandle(t, u, "get", media.GetRequest{SHA256: hex.EncodeToString(digest[:])}, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Kept || got.Transient {
		t.Fatalf("fitting incoming media not kept: %+v", got)
	}
	if fileExists(filepath.Join(root, "cid-a")) {
		t.Fatal("pre-admission make-room did not delete least-recently-used file")
	}
	if !fileExists(filepath.Join(root, "cid-b")) {
		t.Fatal("make-room deleted more unique payloads than required")
	}
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }
