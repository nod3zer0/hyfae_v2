//go:build !js

package sql

// live-app-fixes ticket 02: "Discovery ring ingest: begin tx: context
// deadline exceeded". The store pool is deliberately one connection, the
// trim rides every ingest, and without an index on notes(discovered,
// timestamp) that trim is a full scan + sort over rows carrying multi-KB
// raw_event blobs — measured 100-150 ms per trim at 200k realistic rows,
// which serializes a post-connect catchup burst into seconds of continuous
// pool hold; every ingest queued deeper than its 5s context dies at begin
// tx. This test pins the index and the trim's query plan so the regression
// cannot come back quietly.
//
// !js: the test blank-imports mattn/go-sqlite3, and under GOOS=js mattn
// registers as static_mock.go beside ncruces's driver — a duplicate
// "sqlite3" registration that panics the whole test binary before any
// test runs (the same trap driver_js.go documents for production
// builds). The EXPLAIN-query-plan contract it pins is driver-neutral;
// a js twin can assert the same shape once a browser runner exists.

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// The exact statement shape from queries/notes.sql's TrimDiscoveryRing,
// keep=150 inlined. If the query is rewritten this literal must move with
// it — the assertion that the plan is indexed is the point.
const trimRingPlanProbe = `EXPLAIN QUERY PLAN DELETE FROM notes
WHERE discovered = 1 AND id NOT IN (
    SELECT id FROM notes WHERE discovered = 1
    ORDER BY timestamp DESC
    LIMIT 150);`

func TestTrimDiscoveryRingIsIndexed(t *testing.T) {
	pool, err := sql.Open("sqlite3", "file:"+t.TempDir()+"/idx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	if _, err := pool.Exec(schema); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	var name string
	err = pool.QueryRow(`SELECT name FROM sqlite_master
		WHERE type = 'index' AND tbl_name = 'notes'
		AND name = 'idx_notes_discovered_ts'`).Scan(&name)
	if err != nil {
		t.Fatalf("idx_notes_discovered_ts missing on notes: %v", err)
	}

	rows, err := pool.Query(trimRingPlanProbe)
	if err != nil {
		t.Fatalf("explain trim: %v", err)
	}
	defer rows.Close()
	var usesIndex bool
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		// "SCAN notes USING [COVERING] INDEX ..." is an ordered walk over
		// the index — the cheap shape the schema comment documents — while
		// a bare "SCAN notes" is the full table scan the index exists to
		// remove. The partial form (WHERE discovered = 1) plans the outer
		// DELETE as the indexed scan, so the check keys on USING.
		if strings.Contains(detail, "SCAN notes") && !strings.Contains(detail, "USING") {
			t.Fatalf("trim plan contains a full table scan: %s", detail)
		}
		if strings.Contains(detail, "idx_notes_discovered_ts") {
			usesIndex = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !usesIndex {
		t.Fatal("trim plan does not use idx_notes_discovered_ts")
	}
}
