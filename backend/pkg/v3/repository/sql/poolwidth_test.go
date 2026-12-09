package sql

import "testing"

// TestSharedMemoryDSNKeepsMemoryBare pins the :memory: decision: the
// store's own tests run on a bare :memory: DSN, and the shared-cache
// rewrite this once attempted is a documented dead end on the native
// driver (no URI parsing — the string became a literal file path).
// A memory-derived store stays single-connection (multiConnDsn).
func TestSharedMemoryDSNKeepsMemoryBare(t *testing.T) {
	if got := sharedMemoryDSN(":memory:"); got != ":memory:" {
		t.Fatalf("sharedMemoryDSN(:memory:) = %q, want it untouched", got)
	}
}

// TestMultiConnDsnByShape pins the tier split: real files run the
// WAL multi-connection pool (the narrow-pipe fix), every memory
// shape stays single-connection (per-connection privacy on bare
// :memory:; delete-mode locking and no WAL on shared-cache memory).
// js's tier decision is flatter — the OPFS VFS is single-connection
// regardless of shape, and the OPFS DSN never reaches multiConnDsn
// because the mirrored arm takes it first — so its twin expectation
// lives in mirror_js_test.go.
func TestMultiConnDsnByShape(t *testing.T) {
	cases := map[string]bool{
		":memory:":                    false,
		"file::memory:?cache=shared":  false, // memory: no WAL, delete-mode locks
		"file:hyfae_v3.db":            !jsTierSingleConn,
		"file:app.db?_busy_timeout=5": !jsTierSingleConn,
	}
	for dsn, want := range cases {
		if got := multiConnDsn(dsn); got != want {
			t.Errorf("multiConnDsn(%q) = %v, want %v", dsn, got, want)
		}
	}
}
