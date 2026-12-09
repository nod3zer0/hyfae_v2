package media_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"sync/atomic"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// blossom_test.go pins the write fan-out's HTTP leg (media-webrtc
// tickets 06/07, reordered by the wasm-e2e ticket's store->respond
// change): a configured BUD-02 mirror receives the bytes with a NIP-98
// authorization event in the BACKGROUND, the outbox row tracks the
// outcome (uploaded with the descriptor's URL / failed with the
// reason), a failing mirror never fails the local put, and an
// unconfigured node never dials a mirror at all. The put's RESPONSE is
// the identity alone — the composer publishes P2P-first.

func putAttachment(t *testing.T, u *user, name string, data []byte) media.PutResponse {
	t.Helper()
	src := writeSourceFile(t, u.dir, name, data)
	var resp media.PutResponse
	u.handle(t, "put", media.PutRequest{FilePath: src}, &resp)
	return resp
}

func getStored(t *testing.T, u *user, resp media.PutResponse) string {
	t.Helper()
	var get media.GetResponse
	u.handle(t, "get", media.GetRequest{CID: resp.CID, SHA256: resp.SHA256}, &get)
	if get.Path == "" {
		t.Fatal("get returned no path for the stored blob")
	}
	b, err := blobfile.ReadFile(get.Path)
	if err != nil {
		t.Fatalf("read stored blob: %v", err)
	}
	return string(b)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestMedia_PutUploadsToConfiguredBlossomServer(t *testing.T) {
	var body atomic.Value
	var authEvent atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body.Store(data)
		// NIP-98: "Nostr " + base64(JSON event), kind 27235, tags
		// u/method/payload naming exactly this request.
		raw := r.Header.Get("Authorization")
		if len(raw) < 6 || raw[:6] != "Nostr " {
			t.Errorf("authorization %q lacks the Nostr prefix", raw)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var evt nostr.Event
		decoded, err := base64.StdEncoding.DecodeString(raw[6:])
		if err == nil {
			err = json.Unmarshal(decoded, &evt)
		}
		if err != nil {
			t.Errorf("authorization event undecodable: %v", err)
		} else {
			authEvent.Store(evt)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"url":    "https://mirror.example/blobs/" + sha256Hex(data),
			"sha256": sha256Hex(data),
			"size":   len(data),
		})
	}))
	defer srv.Close()

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, func(m *media.Media) {
		m.SetBlossomServer(srv.URL)
	})
	data := []byte("blossom-fan-out-payload")
	resp := putAttachment(t, alice, "photo.bin", data)
	// The store->respond reorder: the put answers the identity the
	// composer needs the moment the store has it; the mirror upload is
	// the outbox's background job. Wait for it to land, then assert the
	// row — and the bytes only the mirror could have received.
	wantURL := "https://mirror.example/blobs/" + sha256Hex(data)
	waitOutboxState(t, alice, resp.CID, repository.MediaUploadUploaded, 5*time.Second)
	row := outboxRow(t, alice, resp.CID)
	if row.URL != wantURL {
		t.Fatalf("outbox URL = %q, want the descriptor's %q", row.URL, wantURL)
	}
	if row.State != repository.MediaUploadUploaded {
		t.Fatalf("outbox state = %s, want uploaded", row.State)
	}
	if got, _ := body.Load().([]byte); string(got) != string(data) {
		t.Fatal("mirror received different bytes than the put stored")
	}
	evt, ok := authEvent.Load().(nostr.Event)
	if !ok {
		t.Fatal("no authorization event reached the mirror")
	}
	if evt.Kind != 27235 || evt.PubKey != alice.pubkey() {
		t.Fatalf("auth event kind=%d pub=%s, want 27235 by the uploader", evt.Kind, evt.PubKey)
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		t.Fatal("auth event signature does not verify")
	}
	uTag, method, payload := evt.Tags.GetFirst([]string{"u"}), evt.Tags.GetFirst([]string{"method"}), evt.Tags.GetFirst([]string{"payload"})
	if method.Value() != "PUT" || payload.Value() != resp.SHA256 {
		t.Fatalf("auth event method=%q payload=%q, want PUT and the blob's sha256", method.Value(), payload.Value())
	}
	if uTag.Value() != srv.URL+"/upload/"+resp.SHA256 {
		t.Fatalf("auth event u=%q, want the exact upload URL", uTag.Value())
	}
}

func TestMedia_PutSucceedsWhenBlossomMirrorFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, func(m *media.Media) {
		m.SetBlossomServer(srv.URL)
	})
	data := []byte("mirror-is-down")
	resp := putAttachment(t, alice, "photo.bin", data)
	if resp.SHA256 != sha256Hex(data) {
		t.Fatal("put identity changed with the mirror down")
	}
	waitOutboxState(t, alice, resp.CID, repository.MediaUploadFailed, 5*time.Second)
	row := outboxRow(t, alice, resp.CID)
	if row.State != repository.MediaUploadFailed {
		t.Fatalf("outbox state = %s, want failed", row.State)
	}
	if row.LastError == "" {
		t.Fatal("failed row carries no lastError — the outbox UI has nothing to show")
	}
	// The local store is the success the tickets promise: P2P-only.
	if stored := getStored(t, alice, resp); stored != string(data) {
		t.Fatal("local bytes missing after mirror failure")
	}
}

func TestMedia_PutWithoutBlossomServerStaysP2POnly(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil) // no SetBlossomServer
	data := []byte("p2p-only")
	resp := putAttachment(t, alice, "photo.bin", data)
	if resp.URL != "" {
		t.Fatalf("unconfigured node produced URL %q", resp.URL)
	}
	if hits.Load() != 0 {
		t.Fatal("unconfigured node dialed a mirror")
	}
	if stored := getStored(t, alice, resp); stored != string(data) {
		t.Fatal("local bytes missing without a mirror")
	}
}


// outboxRow reads one row, failing the test on a store error.
func outboxRow(t *testing.T, u *user, cid string) repository.MediaOutboxRow {
	t.Helper()
	row, err := u.store.Media().OutboxGet(context.Background(), cid)
	if err != nil {
		t.Fatalf("outbox row %s: %v", cid, err)
	}
	return row
}

// waitOutboxState polls until the row reaches want or the budget ends —
// the fan-out is a goroutine now, so the tests synchronize on the row's
// state instead of sleeping.
func waitOutboxState(t *testing.T, u *user, cid string, want repository.MediaUploadState, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		row, err := u.store.Media().OutboxGet(context.Background(), cid)
		if err == nil && row.State == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	row, err := u.store.Media().OutboxGet(context.Background(), cid)
	if err != nil {
		t.Fatalf("outbox row %s never reached %s (row unreadable: %v)", cid, want, err)
	}
	t.Fatalf("outbox row %s still %s after %v, want %s", cid, row.State, within, want)
}
