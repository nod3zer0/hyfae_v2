package media_test

import (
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

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
)

// blossom_test.go pins the write fan-out's HTTP leg (media-webrtc
// tickets 06/07): a configured BUD-02 mirror receives the bytes with a
// NIP-98 authorization event, the descriptor's URL rides the put
// response, a failing mirror never fails the local put, and an
// unconfigured node never dials a mirror at all.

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
	if resp.URL == "" {
		t.Fatal("put returned no URL — the mirror upload did not ride the response")
	}
	wantURL := "https://mirror.example/blobs/" + sha256Hex(data)
	if resp.URL != wantURL {
		t.Fatalf("put URL = %q, want the descriptor's %q", resp.URL, wantURL)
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
	if resp.URL != "" {
		t.Fatalf("failing mirror still produced URL %q", resp.URL)
	}
	if resp.SHA256 != sha256Hex(data) {
		t.Fatal("put identity changed with the mirror down")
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
