//go:build !js

package sql

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// The accounting snapshot's plan contract (the silent-pin fix, ticket 06
// round 2): loadNotes runs 8 correlated EXISTS probes PER NOTE ROW —
// ratings, reposts, labels, thread-owning replies, wiki context, tag
// disputes, check votes, flag votes, reads. Any probe without a
// post_id/note_id-leading index is a full scan of that table per row,
// which at a backfilled account's scale turned interest.set (a pin)
// into a seconds-long single-connection hold and the UI's 4s timeout
// into a silent subscribe rollback. The exact statement shape from
// accounting.go's loadNotes (self inlined); if that query is rewritten
// this literal must move with it — the assertion that every probe is
// indexed is the point.
const loadNotesPlanProbe = `EXPLAIN QUERY PLAN SELECT rowid, id, kind, author_pubkey, timestamp,
COALESCE((SELECT read_at FROM post_reads pr WHERE pr.note_id = notes.id), 0),
CASE WHEN raw_event IS NOT NULL THEN length(raw_event) ELSE length(content) END,
CASE WHEN author_pubkey = 'self' OR discovered != 0
OR EXISTS (SELECT 1 FROM ratings p WHERE p.post_id = notes.id AND p.rater_pubkey = 'self')
OR EXISTS (SELECT 1 FROM post_reposts p WHERE p.post_id = notes.id AND p.reposter_pubkey = 'self')
OR EXISTS (SELECT 1 FROM notes own WHERE own.root_id = notes.id AND own.author_pubkey = 'self')
OR EXISTS (SELECT 1 FROM post_labels p WHERE p.post_id = notes.id AND p.labeler_pubkey = 'self')
OR EXISTS (SELECT 1 FROM post_wiki_context p WHERE p.post_id = notes.id AND p.attacher_pubkey = 'self')
OR EXISTS (SELECT 1 FROM tag_disputes p WHERE p.post_id = notes.id AND p.disputer_pubkey = 'self')
OR EXISTS (SELECT 1 FROM check_votes p WHERE p.post_id = notes.id AND p.voter_pubkey = 'self')
OR EXISTS (SELECT 1 FROM flag_votes p WHERE p.post_id = notes.id AND p.voter_pubkey = 'self')
OR EXISTS (SELECT 1 FROM post_reads p WHERE p.note_id = notes.id) THEN 1 ELSE 0 END
FROM notes`

func TestLoadNotesProbesAreIndexed(t *testing.T) {
	pool, err := sql.Open("sqlite3", "file:"+t.TempDir()+"/idx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	if _, err := pool.Exec(schema); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	rows, err := pool.Query(loadNotesPlanProbe)
	if err != nil {
		t.Fatalf("explain loadNotes: %v", err)
	}
	defer rows.Close()
	var bareScans []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		// A correlated probe plans as "SCAN <table>" when no index
		// leads with its WHERE column — the per-row full scan the
		// indexes exist to remove. The outer notes walk is exempt
		// (the snapshot reads every row by design).
		if strings.HasPrefix(detail, "SCAN notes") {
			continue
		}
		if strings.Contains(detail, "SCAN") && !strings.Contains(detail, "USING") &&
			!strings.Contains(detail, "CORRELATED") {
			bareScans = append(bareScans, detail)
		}
	}
	if len(bareScans) > 0 {
		t.Fatalf("loadNotes probes plan as bare scans (per-row full table reads):\n%s",
			strings.Join(bareScans, "\n"))
	}
}
