package sql_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// TestNewStore_AddsThreadColumnsToAPreExistingDatabase simulates opening a
// database file created before ticket 11: a notes table without
// root_id/parent_id/parent_author. NewStore's schema applies
// CREATE TABLE IF NOT EXISTS, a no-op against a table that already exists,
// so without a data-preserving column migration the CREATE INDEX on
// root_id that follows it in schema.sql would fail outright.
func TestNewStore_AddsThreadColumnsToAPreExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pre-ticket-11.db")

	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE notes (
		id            TEXT    PRIMARY KEY,
		content       TEXT    NOT NULL,
		timestamp     INTEGER NOT NULL,
		author_pubkey TEXT    NOT NULL,
		kind          INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		t.Fatalf("create legacy notes table: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO notes (id, content, timestamp, author_pubkey, kind) VALUES ('old', 'hi', 100, 'author-old', 1)`); err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore on a pre-ticket-11 database: %v", err)
	}
	defer store.Close()

	// The pre-existing row must survive with the new columns simply unset.
	old, err := store.Notes().Get(context.Background(), "old")
	if err != nil {
		t.Fatalf("Get(old): %v", err)
	}
	if old.ReplyTo != nil {
		t.Fatalf("Get(old).ReplyTo = %+v, want nil for a note that predates thread linkage", old.ReplyTo)
	}

	// And the new columns must actually work, not just exist.
	reply := network.Note{
		ID: "new", Content: "reply", Author: social.Contact{Node: social.NewNode("author-new", "")}, Kind: 1111,
		ReplyTo: &network.NoteRef{ID: "old", Root: "old", Author: "author-old"},
	}
	if err := store.Notes().Save(context.Background(), reply); err != nil {
		t.Fatalf("Save (reply): %v", err)
	}
	got, err := store.Notes().Get(context.Background(), "new")
	if err != nil {
		t.Fatalf("Get(new): %v", err)
	}
	if got.ReplyTo == nil || got.ReplyTo.Root != "old" {
		t.Fatalf("Get(new).ReplyTo = %+v, want Root=old", got.ReplyTo)
	}
}
