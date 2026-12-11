//go:build !js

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

	// And the new columns must actually work, not just exist — including
	// raw_event (ticket 13), added in the very same migration call even
	// though this legacy table predates both tickets 11 and 13.
	reply := network.Note{
		ID: "new", Content: "reply", Author: social.Contact{Node: social.NewNode("author-new", "")}, Kind: 1111,
		ReplyTo: &network.NoteRef{ID: "old", Root: "old", Author: "author-old"},
		Raw:     []byte(`{"id":"new"}`),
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
	if string(got.Raw) != `{"id":"new"}` {
		t.Fatalf("Get(new).Raw = %q, want the saved bytes", got.Raw)
	}
}

// TestNewStore_AddsRawEventColumnToANotesTableThatAlreadyHasThreadColumns
// simulates opening a database file created after ticket 11 landed
// (thread columns already present) but before ticket 13: raw_event is
// still missing on its own. A single ensureColumns call must add exactly
// the columns actually missing, not assume all-or-nothing.
func TestNewStore_AddsRawEventColumnToANotesTableThatAlreadyHasThreadColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pre-ticket-13.db")

	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE notes (
		id            TEXT    PRIMARY KEY,
		content       TEXT    NOT NULL,
		timestamp     INTEGER NOT NULL,
		author_pubkey TEXT    NOT NULL,
		kind          INTEGER NOT NULL DEFAULT 0,
		root_id       TEXT,
		parent_id     TEXT,
		parent_author TEXT
	)`); err != nil {
		t.Fatalf("create ticket-11-era notes table: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore on a ticket-11-era database: %v", err)
	}
	defer store.Close()

	note := network.Note{
		ID: "n1", Content: "hi", Author: social.Contact{Node: social.NewNode("author-1", "")}, Kind: 1,
		Raw: []byte(`{"id":"n1"}`),
	}
	if err := store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Notes().Get(context.Background(), "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(got.Raw) != `{"id":"n1"}` {
		t.Fatalf("Get.Raw = %q, want the saved bytes", got.Raw)
	}
}
