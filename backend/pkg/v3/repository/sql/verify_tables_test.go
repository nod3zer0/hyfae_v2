package sql

import (
	"database/sql"
	"strings"
	"testing"
)

// The core-tables verification's contract (the 16:17 live run: a fresh
// wasm account's search died with "no such table: nodes"/"note_tags"
// while feeds on the SAME store read fine — a partial schema state a
// plain exec cannot explain, and a reload healed). The verifier must
// catch a missing core table, and the retry sequence (schema exec +
// FTS init) must heal the caught state.
func TestVerifyCoreTablesCatchesMissingAliasDeclarations(t *testing.T) {
	pool, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(schema); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := ensureFullTextSearch(pool); err != nil {
		t.Fatalf("fts: %v", err)
	}
	if _, err := pool.Exec(`DROP TABLE tag_alias_declarations`); err != nil {
		t.Fatalf("drop alias declarations: %v", err)
	}
	if err := verifyCoreTables(pool); err == nil || !strings.Contains(err.Error(), "tag_alias_declarations") {
		t.Fatalf("verifyCoreTables = %v, want an alias declarations failure", err)
	}
}

func TestVerifyCoreTablesCatchesMissing(t *testing.T) {
	pool, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pool.Close()
	// Full schema first, then drop one core table: the partial-schema
	// state the live run produced.
	if _, err := pool.Exec(schema); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := ensureFullTextSearch(pool); err != nil {
		t.Fatalf("fts: %v", err)
	}
	if _, err := pool.Exec(`DROP TABLE note_tags`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	err = verifyCoreTables(pool)
	if err == nil || !strings.Contains(err.Error(), "note_tags") {
		t.Fatalf("verifyCoreTables = %v, want a note_tags failure", err)
	}
	// The retry's sequence heals it (both halves idempotent against
	// the surviving tables).
	if _, err := pool.Exec(schema); err != nil {
		t.Fatalf("schema retry: %v", err)
	}
	if err := ensureFullTextSearch(pool); err != nil {
		t.Fatalf("fts retry: %v", err)
	}
	if err := verifyCoreTables(pool); err != nil {
		t.Fatalf("after retry sequence: %v", err)
	}
}
