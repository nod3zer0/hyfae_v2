package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestIngester_TelemetryBatchStored covers the telemetry endpoint (the
// sweep's product-insights ticket 01): a JSON batch lands as rows, the
// empty batch is refused, and malformed JSON is refused.
func TestIngester_TelemetryBatchStored(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t, dir, "")

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/v1/telemetry", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		s.auth(http.HandlerFunc(s.handleTelemetry)).ServeHTTP(rec, req)
		return rec
	}

	// The client's wire shape: NDJSON, one TelemetryEvent JSON object
	// per line (v, ts, installId, kind, module, op, latencyMs...).
	ndjson := strings.Join([]string{
		`{"v":1,"ts":"2026-11-20T12:00:00Z","installId":"abc","kind":"op","module":"post","op":"feed","result":"ok","latencyMs":420}`,
		`{"v":1,"ts":"2026-11-20T12:00:01Z","installId":"abc","kind":"query","module":"post","op":"tagCounts","rows":12}`,
		`{"v":1,"ts":"2026-11-20T12:00:02Z","installId":"abc","kind":"nav","screen":"feed","op":"in"}`,
	}, "\n")
	rec := post(ndjson)
	if rec.Code != http.StatusOK {
		t.Fatalf("batch POST = %d, want 200", rec.Code)
	}
	var out struct {
		Stored int `json:"stored"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Stored != 3 {
		t.Fatalf("stored = %d, want 3", out.Stored)
	}
	if rec := post(""); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty batch = %d, want 400", rec.Code)
	}
	if rec := post("not json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d, want 400", rec.Code)
	}
	// The metric naming: the op event reads kind.module.op.
	row := s.db.QueryRow(
		`SELECT metric, value FROM telemetry_events WHERE metric = 'op.post.feed'`)
	var metric string
	var value float64
	if err := row.Scan(&metric, &value); err != nil {
		t.Fatalf("metric row: %v", err)
	}
	if value != 420 {
		t.Fatalf("latency value = %v, want 420", value)
	}
}

// TestIngester_ReportWithScreenshot covers the report endpoint (the
// sweep's product-insights ticket 02): a multipart report with a
// screenshot stores the row and the bytes; an empty description is
// refused; the auth token gates when configured.
func TestIngester_TelemetryRejectsOversizedBody(t *testing.T) {
	s := newTestServer(t, t.TempDir(), "")
	s.maxUp = 32
	req := httptest.NewRequest(http.MethodPost, "/v1/telemetry", strings.NewReader(`{"kind":"nav","screen":"`+strings.Repeat("x", 64)+`"}`))
	rec := httptest.NewRecorder()
	s.handleTelemetry(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized telemetry = %d, want 413", rec.Code)
	}
}

func TestIngester_ReportWithScreenshot(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t, dir, "sekrit")

	body := &bytes.Buffer{}
	mp := multipart.NewWriter(body)
	_ = mp.WriteField("description", "the tag rail overflows at 280dp")
	_ = mp.WriteField("category", "bug")
	_ = mp.WriteField("context", `{"appVersion":"0.9","screen":"feed"}`)
	png := []byte("\x89PNG-fake-bytes")
	fw, _ := mp.CreateFormFile("screenshot", "shot.png")
	_, _ = fw.Write(png)
	_ = mp.Close()

	req := httptest.NewRequest("POST", "/v1/report", body)
	req.Header.Set("Content-Type", mp.FormDataContentType())
	req.Header.Set("Authorization", "Bearer sekrit")
	rec := httptest.NewRecorder()
	s.auth(http.HandlerFunc(s.handleReport)).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("report POST = %d, want 200", rec.Code)
	}

	// The screenshot landed on disk and the row references it.
	matches, err := filepath.Glob(filepath.Join(dir, "reports", "*shot.png"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("screenshot files = %v err=%v, want exactly one", matches, err)
	}
	stored, err := os.ReadFile(matches[0])
	if err != nil || string(stored) != string(png) {
		t.Fatalf("stored screenshot mismatch: err=%v len=%d", err, len(stored))
	}

	// An empty description is refused.
	empty := &bytes.Buffer{}
	mp2 := multipart.NewWriter(empty)
	_ = mp2.WriteField("category", "bug")
	_ = mp2.Close()
	req2 := httptest.NewRequest("POST", "/v1/report", empty)
	req2.Header.Set("Content-Type", mp2.FormDataContentType())
	req2.Header.Set("Authorization", "Bearer sekrit")
	rec2 := httptest.NewRecorder()
	s.auth(http.HandlerFunc(s.handleReport)).ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("empty description = %d, want 400", rec2.Code)
	}

	// The token gates.
	sNoAuth := newTestServer(t, t.TempDir(), "sekrit")
	req3 := httptest.NewRequest("POST", "/v1/report", body)
	req3.Header.Set("Content-Type", mp.FormDataContentType())
	rec3 := httptest.NewRecorder()
	sNoAuth.auth(http.HandlerFunc(sNoAuth.handleReport)).ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("tokenless POST = %d, want 401", rec3.Code)
	}
}

func TestReportImageRequiresAdminSession(t *testing.T) {
	s, mux := newStudyServer(t)
	req := httptest.NewRequest("GET", "/admin/reports/1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("unauthenticated report image = %d, want redirect", rec.Code)
	}

	cookie := loginAndGetCookie(t, s)
	req = httptest.NewRequest("GET", "/admin/reports/1", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing report image = %d, want 404", rec.Code)
	}
}

func TestReportImageServesOnlyStoredReportFiles(t *testing.T) {
	s := newTestServer(t, t.TempDir(), "")
	s.adminToken = "admintoken"
	s.limiter = newRateLimiter(1000, time.Minute)
	png := []byte("\x89PNG-fake-bytes")
	stored := filepath.Join(s.reports, "1-shot.png")
	if err := os.WriteFile(stored, png, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO reports (received_at, description, category, context, screenshot) VALUES (1, "report", "bug", "{}", ?)`, stored); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(s.reports), "outside.png")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO reports (received_at, description, category, context, screenshot) VALUES (2, "escaped", "bug", "{}", ?)`, outside); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	s.routes(mux)
	cookie := loginAndGetCookie(t, s)
	req := httptest.NewRequest("GET", "/admin/reports/1", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("report image = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec.Body.Bytes() == nil || string(rec.Body.Bytes()) != string(png) {
		t.Fatalf("report image bytes mismatch")
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content type = %q, want image/png", ct)
	}

	// The client-supplied filename must not let a report row escape the
	// collector's reports directory.
	req = httptest.NewRequest("GET", "/admin/reports/2", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("escaped report image = %d, want 404", rec.Code)
	}
}

func newTestServer(t *testing.T, dir, token string) *server {
	t.Helper()
	db, err := openTestDB(filepath.Join(dir, "ingest.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := os.MkdirAll(filepath.Join(dir, "reports"), 0o755); err != nil {
		t.Fatalf("report dir: %v", err)
	}
	return &server{db: db, token: token, reports: filepath.Join(dir, "reports"), maxUp: 8 << 20}
}

// openTestDB runs the schema over a fresh temp database - the same
// statements main() runs, so the tests exercise the deployed shape.
func openTestDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(studySchema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
