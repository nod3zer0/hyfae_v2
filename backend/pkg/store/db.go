package store

import (
	"database/sql"
	"fmt"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"

	_ "modernc.org/sqlite"
)

//go:generate sqlc generate

const schemaVersion = 2

type DB struct {
	sql *sql.DB
	Q   *dbgen.Queries
}

func Open(path string) (*DB, error) {
	sqldb, err := sql.Open("sqlite", path+"?_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", path, err)
	}
	sqldb.SetMaxOpenConns(1)

	if _, err := sqldb.Exec("PRAGMA foreign_keys = ON"); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("store: foreign_keys pragma: %w", err)
	}

	db := &DB{
		sql: sqldb,
		Q:   dbgen.New(sqldb),
	}

	if err := db.migrate(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return db, nil
}

func (db *DB) Close() error {
	return db.sql.Close()
}

func (db *DB) SQL() *sql.DB {
	return db.sql
}

func (db *DB) migrate() error {
	var version int
	_ = db.sql.QueryRow("PRAGMA user_version").Scan(&version)

	if version >= schemaVersion {
		return nil
	}

	tx, err := db.sql.Begin()
	if err != nil {
		return fmt.Errorf("store: begin migration: %w", err)
	}

	log.Printf("Applying database migration from version %d to %d\n", version, schemaVersion)

	// Version 0 -> 1: create all base tables
	if version < 1 {
		if _, err := tx.Exec(schemaSQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v1 failed: %w", err)
		}
	}

	// Version 1 -> 2: add relay and direct_message tables.
	// Uses CREATE TABLE IF NOT EXISTS so safe to run on fresh databases too.
	if version < 2 {
		if _, err := tx.Exec(migrationV2SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v2 failed: %w", err)
		}
	}

	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		tx.Rollback()
		return fmt.Errorf("store: set user_version: %w", err)
	}
	return tx.Commit()
}

// schemaSQL is the base schema applied to brand-new databases (version 0 -> 1).
const schemaSQL = `
CREATE TABLE IF NOT EXISTS config (
    key        TEXT PRIMARY KEY,
    value      TEXT    NOT NULL,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS user (
    nostr_pub            TEXT PRIMARY KEY,
    encrypted_nostr_priv TEXT NOT NULL DEFAULT '',
    nickname             TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS node (
    nostr_pub TEXT    PRIMARY KEY,
    nickname  TEXT    NOT NULL DEFAULT '',
    last_seen INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS relationship (
    from_pub   TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    to_pub     TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK(kind IN ('friend', 'extended', 'relay')),
    created_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (from_pub, to_pub)
);

CREATE TABLE IF NOT EXISTS post (
    event_id   TEXT    PRIMARY KEY,
    author_pub TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    content    TEXT    NOT NULL DEFAULT '',
    signature  TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0
);
`

// migrationV2SQL adds the relay and direct_message tables introduced after v1.
// CREATE TABLE IF NOT EXISTS is idempotent — safe on both new and existing DBs.
const migrationV2SQL = `
CREATE TABLE IF NOT EXISTS relay (
    url       TEXT    PRIMARY KEY,
    is_custom INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS direct_message (
    id                TEXT    PRIMARY KEY,
    sender_pub        TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    receiver_pub      TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    encrypted_content TEXT    NOT NULL,
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);
`
