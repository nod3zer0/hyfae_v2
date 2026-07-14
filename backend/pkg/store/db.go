package store

import (
	"database/sql"
	"fmt"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"

	_ "github.com/mattn/go-sqlite3"
)

//go:generate sqlc generate

const schemaVersion = 10

type DB struct {
	sql *sql.DB
	Q   *dbgen.Queries
}

func Open(path string) (*DB, error) {
	sqldb, err := sql.Open("sqlite3", path+"?_journal_mode=WAL")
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

	// Version 2 -> 3: add trust_evaluation table for tag-specific WoT.
	if version < 3 {
		if _, err := tx.Exec(migrationV3SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v3 failed: %w", err)
		}
	}

	// Version 3 -> 4: add post_reply table for Twitter-style threads.
	if version < 4 {
		if _, err := tx.Exec(migrationV4SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v4 failed: %w", err)
		}
	}

	// Version 4 -> 5: add avatar_url to node, add engagement tables
	if version < 5 {
		if _, err := tx.Exec(migrationV5SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v5 failed: %w", err)
		}
	}

	// Version 5 -> 6: remove foreign key constraint on post_reply.parent_event_id
	// This allows tracking replies even when the parent post isn't in our database
	if version < 6 {
		if _, err := tx.Exec(migrationV6SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v6 failed: %w", err)
		}
	}

	// Version 6 -> 7: add user_relay table (NIP-65) and relay_type column
	if version < 7 {
		if _, err := tx.Exec(migrationV7SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v7 failed: %w", err)
		}
	}

	// Version 7 -> 8: rename 'friend' to 'follow', add friend_request + friend_trust tables
	if version < 8 {
		if _, err := tx.Exec(migrationV8SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v8 failed: %w", err)
		}
	}

	// Version 8 -> 9: add intent columns to post table
	if version < 9 {
		if _, err := tx.Exec(migrationV9SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v9 failed: %w", err)
		}
	}

	// Version 9 -> 10: align relationship and trust_evaluation with ERD
	if version < 10 {
		if _, err := tx.Exec(migrationV10SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: schema migration v10 failed: %w", err)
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
    kind       TEXT    NOT NULL CHECK(kind IN ('follow', 'extended', 'relay')),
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

// migrationV3SQL adds the trust_evaluation table for tag-specific WoT scores.
const migrationV3SQL = `
CREATE TABLE IF NOT EXISTS trust_evaluation (
    id          TEXT PRIMARY KEY,
    subject_pub TEXT NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    tag         TEXT NOT NULL,
    weight      REAL NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
    source      TEXT NOT NULL CHECK(source IN ('manual', 'compass')),
    note        TEXT,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE(subject_pub, tag)
);

CREATE INDEX IF NOT EXISTS idx_trust_eval_subject ON trust_evaluation(subject_pub);
CREATE INDEX IF NOT EXISTS idx_trust_eval_tag ON trust_evaluation(tag);
`

// migrationV4SQL adds the post_reply table for Twitter-style thread replies.
const migrationV4SQL = `
CREATE TABLE IF NOT EXISTS post_reply (
    id              TEXT PRIMARY KEY,
    reply_event_id  TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    parent_event_id TEXT NOT NULL REFERENCES post(event_id),
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_post_reply_parent ON post_reply(parent_event_id);
`

// migrationV5SQL adds avatar_url to node table and engagement tracking tables.
const migrationV5SQL = `
-- Add avatar_url column to node table
ALTER TABLE node ADD COLUMN avatar_url TEXT NOT NULL DEFAULT '';

-- Engagement tables for post interactions
CREATE TABLE IF NOT EXISTS post_repost (
    id                TEXT PRIMARY KEY,
    repost_event_id   TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    original_event_id TEXT NOT NULL REFERENCES post(event_id),
    reposter_pub      TEXT NOT NULL REFERENCES node(nostr_pub),
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS post_like (
    id                TEXT PRIMARY KEY,
    reaction_event_id TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    target_event_id   TEXT NOT NULL REFERENCES post(event_id),
    liker_pub         TEXT NOT NULL REFERENCES node(nostr_pub),
    content           TEXT NOT NULL,
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS context_note (
    id          TEXT PRIMARY KEY,
    post_id     TEXT NOT NULL REFERENCES post(event_id),
    author_pub  TEXT NOT NULL REFERENCES node(nostr_pub),
    note        TEXT NOT NULL,
    x_coord     REAL NOT NULL,
    y_coord     REAL NOT NULL,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Performance indices
CREATE INDEX IF NOT EXISTS idx_post_created_at ON post(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_relationship_from_to ON relationship(from_pub, to_pub);
CREATE INDEX IF NOT EXISTS idx_repost_original ON post_repost(original_event_id);
CREATE INDEX IF NOT EXISTS idx_like_target ON post_like(target_event_id);
CREATE INDEX IF NOT EXISTS idx_context_post ON context_note(post_id);
CREATE INDEX IF NOT EXISTS idx_post_author ON post(author_pub);
`

// migrationV7SQL adds NIP-65 relay list metadata table and relay_type column.
const migrationV7SQL = `
CREATE TABLE IF NOT EXISTS user_relay (
    pubkey     TEXT    NOT NULL,
    relay_url  TEXT    NOT NULL,
    role       TEXT    NOT NULL CHECK(role IN ('inbox', 'outbox', 'both')),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (pubkey, relay_url)
);

CREATE INDEX IF NOT EXISTS idx_user_relay_pubkey ON user_relay(pubkey);
CREATE INDEX IF NOT EXISTS idx_user_relay_url ON user_relay(relay_url);

ALTER TABLE relay ADD COLUMN relay_type TEXT NOT NULL DEFAULT 'general';
`

// migrationV8SQL renames 'friend' to 'follow' in relationships and adds friendship tables.
const migrationV8SQL = `
UPDATE relationship SET kind = 'follow' WHERE kind = 'friend';

CREATE TABLE IF NOT EXISTS friend_request (
    counterpart_pub TEXT PRIMARY KEY,
    direction       TEXT NOT NULL CHECK(direction IN ('sent', 'received')),
    status          TEXT NOT NULL CHECK(status IN ('pending', 'accepted')),
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS friend_trust (
    friend_pub  TEXT NOT NULL,
    subject_pub TEXT NOT NULL,
    tag         TEXT NOT NULL,
    weight      REAL NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
    updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (friend_pub, subject_pub, tag)
);
`

// migrationV9SQL adds intent compass coordinates to the post table.
const migrationV9SQL = `
ALTER TABLE post ADD COLUMN intent_x REAL;
ALTER TABLE post ADD COLUMN intent_y REAL;
`

// migrationV10SQL aligns relationship and trust_evaluation tables with the ERD.
// - relationship: CHECK updated to ('follow','friend','blocked','know'), 'extended'->'know', add updated_at
// - trust_evaluation: source CHECK removed (was 'manual'|'compass', now any string with default 'slider')
const migrationV10SQL = `
-- 1. Recreate relationship with correct CHECK and updated_at column
CREATE TABLE relationship_new (
    from_pub   TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    to_pub     TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK(kind IN ('follow', 'friend', 'blocked', 'know')),
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (from_pub, to_pub)
);

INSERT INTO relationship_new (from_pub, to_pub, kind, created_at, updated_at)
SELECT from_pub, to_pub,
    CASE WHEN kind = 'extended' THEN 'know' ELSE kind END,
    created_at, created_at
FROM relationship
WHERE kind IN ('follow', 'extended');

DROP TABLE relationship;
ALTER TABLE relationship_new RENAME TO relationship;
CREATE INDEX IF NOT EXISTS idx_relationship_from_to ON relationship(from_pub, to_pub);

-- 2. Recreate trust_evaluation without source CHECK constraint
CREATE TABLE trust_evaluation_new (
    id          TEXT PRIMARY KEY,
    subject_pub TEXT NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    tag         TEXT NOT NULL,
    weight      REAL NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
    source      TEXT NOT NULL DEFAULT 'slider',
    note        TEXT,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE(subject_pub, tag)
);

INSERT INTO trust_evaluation_new SELECT * FROM trust_evaluation;
DROP TABLE trust_evaluation;
ALTER TABLE trust_evaluation_new RENAME TO trust_evaluation;
CREATE INDEX IF NOT EXISTS idx_trust_eval_subject ON trust_evaluation(subject_pub);
CREATE INDEX IF NOT EXISTS idx_trust_eval_tag ON trust_evaluation(tag);
`

// migrationV6SQL removes the foreign key constraint on post_reply.parent_event_id
// to allow tracking replies even when the parent post isn't in our local database.
const migrationV6SQL = `
-- SQLite doesn't support ALTER TABLE DROP CONSTRAINT, so we recreate the table
-- 1. Create new table without the foreign key constraint on parent_event_id
CREATE TABLE post_reply_new (
    id              TEXT PRIMARY KEY,
    reply_event_id  TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    parent_event_id TEXT NOT NULL,  -- No REFERENCES constraint
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

-- 2. Copy existing data
INSERT INTO post_reply_new SELECT * FROM post_reply;

-- 3. Drop old table
DROP TABLE post_reply;

-- 4. Rename new table
ALTER TABLE post_reply_new RENAME TO post_reply;

-- 5. Recreate index
CREATE INDEX IF NOT EXISTS idx_post_reply_parent ON post_reply(parent_event_id);
`
