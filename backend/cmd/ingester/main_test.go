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
	"testing"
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

	rec := post(`{"events":[{"ts":1700000000,"metric":"feed_load_ms","value":420,"attrs":{"slice":"home"}},{"ts":1700000001,"metric":"bytes_in","value":9000}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("batch POST = %d, want 200", rec.Code)
	}
	var out struct {
		Stored int `json:"stored"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Stored != 2 {
		t.Fatalf("stored = %d, want 2", out.Stored)
	}
	if rec := post(`{"events":[]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty batch = %d, want 400", rec.Code)
	}
	if rec := post(`not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d, want 400", rec.Code)
	}
}

// TestIngester_ReportWithScreenshot covers the report endpoint (the
// sweep's product-insights ticket 02): a multipart report with a
// screenshot stores the row and the bytes; an empty description is
// refused; the auth token gates when configured.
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
	return db, nil
}
