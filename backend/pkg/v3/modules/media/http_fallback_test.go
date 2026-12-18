package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

func TestHTTPSourceTriesMirrorsInOrderAndSkipsPoisonedBytes(t *testing.T) {
	good := []byte("the exact attachment bytes")
	hash := sha256.Sum256(good)
	var mu sync.Mutex
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/poisoned":
			_, _ = w.Write([]byte("not the attachment"))
		case "/good":
			_, _ = w.Write(good)
		case "/primary":
			_, _ = w.Write([]byte("primary must not be needed"))
		}
	}))
	t.Cleanup(srv.Close)

	path, err := (HTTPSource{AllowPrivate: true}).Fetch(context.Background(), FetchQuery{
		SHA256:    hex.EncodeToString(hash[:]),
		Fallbacks: []string{srv.URL + "/missing", srv.URL + "/poisoned", srv.URL + "/good"},
		URL:       srv.URL + "/primary",
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer blobfile.Remove(path)
	bytes, err := blobfile.ReadFile(path)
	if err != nil || string(bytes) != string(good) {
		t.Fatalf("bytes = %q, err=%v", bytes, err)
	}
	if want := []string{"/missing", "/poisoned", "/good"}; !reflect.DeepEqual(hits, want) {
		t.Fatalf("request order = %v, want %v", hits, want)
	}
}

func TestHTTPSourceUsesPrimaryAfterFallbacksAndDeduplicatesIt(t *testing.T) {
	good := []byte("primary bytes")
	hash := sha256.Sum256(good)
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		if r.URL.Path != "/primary" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(good)
	}))
	t.Cleanup(srv.Close)
	path, err := (HTTPSource{AllowPrivate: true}).Fetch(context.Background(), FetchQuery{
		SHA256:    hex.EncodeToString(hash[:]),
		Fallbacks: []string{srv.URL + "/missing", srv.URL + "/primary"},
		URL:       srv.URL + "/primary",
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer blobfile.Remove(path)
	if want := []string{"/missing", "/primary"}; !reflect.DeepEqual(hits, want) {
		t.Fatalf("request order = %v, want %v", hits, want)
	}
}

func TestHTTPSourceRejectsEveryPoisonedCandidate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("wrong"))
	}))
	t.Cleanup(srv.Close)
	_, err := (HTTPSource{AllowPrivate: true}).Fetch(context.Background(), FetchQuery{
		SHA256:    strings.Repeat("ab", 32),
		Fallbacks: []string{srv.URL + "/one", srv.URL + "/two"},
	})
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("Fetch error = %v, want sha256 mismatch", err)
	}
}
