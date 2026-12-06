package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// TestFetchToTempRejectsNonHTTPScheme pins the scheme gate (the sweep's
// security M3, ticket 04): the imeta url is wire-authored, so the
// fetcher speaks http(s) or nothing.
func TestFetchToTempRejectsNonHTTPScheme(t *testing.T) {
	for _, addr := range []string{"file:///etc/passwd", "gopher://host/x", "ftp://host/x"} {
		if _, err := fetchToTemp(context.Background(), addr, false); err == nil {
			t.Fatalf("fetchToTemp(%q) accepted a non-http scheme", addr)
		}
	}
}

// TestFetchToTempRejectsNonPublicAddresses pins the address gate (the
// sweep's security M3): a URL naming loopback or private space would
// make every fetch a probe of whatever this host can reach. The
// production posture is strict; the sim tier's AllowPrivate opt-out
// must never leak into it.
func TestFetchToTempRejectsNonPublicAddresses(t *testing.T) {
	for _, addr := range []string{
		"http://127.0.0.1/blob",
		"http://10.0.0.1/blob",
		"http://192.168.1.1/blob",
		"http://169.254.169.254/latest/meta-data", // cloud metadata endpoint
	} {
		if _, err := fetchToTemp(context.Background(), addr, false); err == nil {
			t.Fatalf("fetchToTemp(%q) accepted a non-public address", addr)
		}
	}
}

// TestFetchToTempAllowsPrivateUnderOptOut pins the sim-tier opt-out: a
// loopback origin fetches only when the caller explicitly allows it.
func TestFetchToTempAllowsPrivateUnderOptOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("blob bytes"))
	}))
	t.Cleanup(srv.Close)
	path, err := fetchToTemp(context.Background(), srv.URL, true)
	if err != nil {
		t.Fatalf("fetchToTemp(%s) refused a loopback origin under AllowPrivate: %v", srv.URL, err)
	}
	defer os.Remove(path)
	// Through the blobfile seam, not os.ReadFile: the js twin keeps
	// temp blobs in process memory keyed by path (blobfile.go's package
	// doc forbids asserting a blob path through os — under the wasmtest
	// runner Node backs os with the host disk, where a /hyfae-mem key
	// can never exist, and this test failed there exactly so).
	b, err := blobfile.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "blob bytes") {
		t.Fatalf("fetched bytes = %q err=%v, want the served body", b, err)
	}
}

// TestFetchToTempRejectsHostlessURL pins the parse gate: a URL without
// a host has nothing to resolve and nothing to fetch.
func TestFetchToTempRejectsHostlessURL(t *testing.T) {
	if _, err := fetchToTemp(context.Background(), "http:///path-only", false); err == nil {
		t.Fatal("fetchToTemp accepted a hostless URL")
	}
}
