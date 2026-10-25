package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The three tests the ticket names, plus the two the ticket's privacy
// argument depends on: the allowlist drop, and the preflight the browser
// tier sends before its first POST.

func postBatch(t *testing.T, h *ingestHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-ndjson")
	rec := httptest.NewRecorder()
	h.handle(rec, req)
	return rec
}

func readLines(t *testing.T, dir string) []map[string]any {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "events-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("want one day file, got %v", matches)
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("day file holds unparseable JSONL (%v): %q", err, line)
		}
		out = append(out, ev)
	}
	return out
}

func TestIngestAcceptsBatchWritesParseableJSONL(t *testing.T) {
	dir := t.TempDir()
	h := &ingestHandler{maxBatch: 1 << 20, dir: dir}

	body := `{"v":1,"installId":"ab12","kind":"nav","screen":"diagnostics"}` + "\n" +
		`{"v":1,"installId":"ab12","kind":"op","module":"post","op":"getFeed","result":"ok","latencyMs":412}` + "\n"
	rec := postBatch(t, h, body)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	events := readLines(t, dir)
	if len(events) != 2 {
		t.Fatalf("wrote %d lines, want 2", len(events))
	}
	if events[0]["screen"] != "diagnostics" {
		t.Errorf("first line lost its screen: %v", events[0])
	}
	if _, ok := events[1]["receivedAt"].(string); !ok {
		t.Errorf("server did not stamp receivedAt: %v", events[1])
	}
	// The file's name is the UTC day the server stamped, not the client's.
	want := "events-" + time.Now().UTC().Format("2006-01-02") + ".jsonl"
	if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
		t.Errorf("day file: %v", err)
	}
}

func TestIngestDropsUnknownFieldsBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	h := &ingestHandler{maxBatch: 1 << 20, dir: dir}

	// A client that grew a payload field (the bug this ticket's name is
	// about) must not be able to push it into the day file.
	body := `{"v":1,"installId":"ab12","kind":"op","module":"post","result":"ok",` +
		`"payload":{"body":"PRIVATE POST TEXT"},"author":"npub1example"}` + "\n"
	rec := postBatch(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	events := readLines(t, dir)
	if len(events) != 1 {
		t.Fatalf("wrote %d lines, want 1", len(events))
	}
	if _, ok := events[0]["payload"]; ok {
		t.Error("unknown field 'payload' reached the day file")
	}
	if _, ok := events[0]["author"]; ok {
		t.Error("unknown field 'author' reached the day file")
	}
	if events[0]["module"] != "post" {
		t.Errorf("known fields were dropped too: %v", events[0])
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "events-"+time.Now().UTC().Format("2006-01-02")+".jsonl"))
	if strings.Contains(string(raw), "PRIVATE POST TEXT") || strings.Contains(string(raw), "npub1example") {
		t.Error("private text reached the file in some form")
	}
}

func TestIngestRejectsOversizedBatch(t *testing.T) {
	dir := t.TempDir()
	h := &ingestHandler{maxBatch: 64, dir: dir}

	body := strings.Repeat(`{"kind":"nav","screen":"x"}`, 40)
	rec := postBatch(t, h, body)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "events-*.jsonl"))
	if len(matches) != 0 {
		t.Errorf("oversized batch still wrote files: %v", matches)
	}
}

func TestIngestSkipsMalformedLineAndKeepsTheRest(t *testing.T) {
	dir := t.TempDir()
	h := &ingestHandler{maxBatch: 1 << 20, dir: dir}

	body := "this is not json\n" + `{"kind":"diag","diagKind":"renderError","message":"boom"}` + "\n"
	rec := postBatch(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Body.String(); !strings.Contains(got, `"accepted":1`) || !strings.Contains(got, `"rejected":1`) {
		t.Errorf("counts = %s, want accepted 1 rejected 1", got)
	}
	if events := readLines(t, dir); len(events) != 1 || events[0]["diagKind"] != "renderError" {
		t.Errorf("day file = %v", events)
	}
}

func TestPreflightAndMethodGuards(t *testing.T) {
	dir := t.TempDir()
	h := &ingestHandler{maxBatch: 1 << 20, dir: dir}

	pre := httptest.NewRequest(http.MethodOptions, "/ingest", nil)
	rec := httptest.NewRecorder()
	h.handle(rec, pre)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Allow-Origin = %q, want *", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Content-Type") {
		t.Errorf("preflight does not allow the Content-Type header: %q", got)
	}

	get := httptest.NewRequest(http.MethodGet, "/ingest", nil)
	rec = httptest.NewRecorder()
	h.handle(rec, get)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d, want 405", rec.Code)
	}
	// The POST reply carries the CORS header too - without it the browser
	// tier's fetch rejects the response even after a good preflight.
	rec = postBatch(t, h, `{"kind":"boot","op":"firstFeed","latencyMs":900}`)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("POST Allow-Origin = %q, want *", got)
	}
}

func TestSummarizeCountsByKindAndResult(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "events-2026-10-25.jsonl")
	body := `{"kind":"nav","screen":"settings"}` + "\n" +
		`{"kind":"op","module":"post","op":"getFeed","result":"ok"}` + "\n" +
		`{"kind":"op","module":"post","op":"sync","result":"opTimeout"}` + "\n" +
		`{"kind":"diag","diagKind":"renderError","message":"boom"}` + "\n"
	if err := os.WriteFile(day, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	var sb strings.Builder
	if err := summarizeDir(dir, &sb); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, want := range []string{
		"events: 4",
		"nav: 1",
		"post opTimeout: 1",
		"renderError: 1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q; got:\n%s", want, out)
		}
	}
}
