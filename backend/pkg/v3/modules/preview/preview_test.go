package preview

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// The preview module's contract (objects spec, grilling Q11/Q12): one
// cache row per normalized URL, fetch-on-miss under a budget, the
// negative cache absorbing failures, and private addresses refused.

func TestPreview_FetchOnceThenCache(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><html><head>
<meta property="og:title" content="A good page">
<meta property="og:description" content="All about it">
<meta property="og:image" content="https://cdn.example/img.png">
<title>fallback title</title>
</head><body>rest does not matter</body></html>`)
	}))
	defer srv.Close()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	// The test origin is loopback: the sim tier's own exception.
	mod := &Preview{store: store.Previews(), AllowPrivate: true}
	mod.fetch = mod.defaultFetch

	target := srv.URL + "/page"
	res, err := mod.handleGet(context.Background(), GetRequest{URLs: []string{target}})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0].Title != "A good page" || res.Rows[0].Description != "All about it" {
		t.Fatalf("rows = %+v, want fetched OG fields", res.Rows)
	}
	if res.Rows[0].ImageURL != "https://cdn.example/img.png" {
		t.Fatalf("image url = %q", res.Rows[0].ImageURL)
	}
	if hits != 1 {
		t.Fatalf("origin hits = %d, want 1", hits)
	}

	// Second call: the cache answers, the origin is untouched.
	res, err = mod.handleGet(context.Background(), GetRequest{URLs: []string{target}})
	if err != nil {
		t.Fatalf("get again: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0].Title != "A good page" || hits != 1 {
		t.Fatalf("cached rows = %+v hits = %d, want cache hit", res.Rows, hits)
	}
}

func (p *Preview) fetchAdapterForTest(t *testing.T, _ string) Fetcher {
	t.Helper()
	return func(ctx context.Context, target string) ([]byte, error) {
		return p.defaultFetch(ctx, target)
	}
}

func TestPreview_FailureIsNegativeCached(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	mod := &Preview{store: store.Previews(), AllowPrivate: true}
	mod.fetch = func(ctx context.Context, target string) ([]byte, error) {
		return mod.defaultFetch(ctx, target)
	}

	target := srv.URL + "/gone"
	res, err := mod.handleGet(context.Background(), GetRequest{URLs: []string{target}})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(res.Rows) != 1 || !res.Rows[0].Failed {
		t.Fatalf("rows = %+v, want one failed row", res.Rows)
	}
	// The negative cache absorbs the retry: no second fetch attempt
	// within the window.
	res, err = mod.handleGet(context.Background(), GetRequest{URLs: []string{target}})
	if err != nil {
		t.Fatalf("get again: %v", err)
	}
	if len(res.Rows) != 1 || !res.Rows[0].Failed || res.Rows[0].Title != "" {
		t.Fatalf("rows = %+v, want cached failure", res.Rows)
	}
}

func TestPreview_BudgetReportsPending(t *testing.T) {
	originalBudget := fetchBudget
	fetchBudget = 120 * time.Millisecond
	t.Cleanup(func() { fetchBudget = originalBudget })
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	slow := &Preview{store: store.Previews()}
	slow.fetch = func(ctx context.Context, _ string) ([]byte, error) {
		time.Sleep(50 * time.Millisecond)
		return []byte("<html><head><meta property=\"og:title\" content=\"slow\"></head></html>"), nil
	}
	urls := make([]string, 0, 8)
	for i := range 8 {
		urls = append(urls, fmt.Sprintf("https://example.com/page-%d", i))
	}
	res, err := slow.handleGet(context.Background(), GetRequest{URLs: urls})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	// The budget closes before eight 50ms fetches finish: everything
	// not fetched is pending, never silently absent.
	if len(res.Rows)+len(res.Pending) != len(urls) {
		t.Fatalf("rows=%d pending=%d urls=%d, want full accounting", len(res.Rows), len(res.Pending), len(urls))
	}
	if len(res.Pending) == 0 {
		t.Fatalf("pending empty — budget never engaged")
	}
}

// The address gate (the media plane's posture, applied to metadata): a
// production fetch refuses loopback/private origins outright.
func TestPreview_PrivateAddressRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<html></html>")
	}))
	defer srv.Close()
	mod := &Preview{} // AllowPrivate unset: the production posture
	_, err := mod.defaultFetch(context.Background(), srv.URL+"/page")
	if err == nil || !strings.Contains(err.Error(), "non-public") {
		t.Fatalf("defaultFetch on loopback = %v, want non-public refusal", err)
	}
}

func TestPreview_ParseShapes(t *testing.T) {
	row := parseOpenGraph("https://example.com", []byte(strings.Repeat("x", 10)+
		`<html><head><title>Fallback</title><meta name="description" content="meta description"></head></html>`))
	if row.Title != "Fallback" || row.Description != "meta description" {
		t.Fatalf("parse = %+v, want title fallback and name=description", row)
	}
	empty := parseOpenGraph("https://example.com", []byte("<html><body>no metadata</body></html>"))
	if empty.Title != "" || empty.Failed {
		t.Fatalf("parse of bare page = %+v, want empty non-failed row", empty)
	}
}
