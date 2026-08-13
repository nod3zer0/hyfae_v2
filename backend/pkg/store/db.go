package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"log"
	"os"

	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"

	_ "github.com/mattn/go-sqlite3"
)

//go:generate sqlc generate

const schemaVersion = 22

//go:embed sql/schema.sql
var schemaSQL string

type DB struct {
	sql *sql.DB
	Q   *dbgen.Queries
}

func Open(path string) (*DB, error) {
	if path != ":memory:" {
		if needsReset(path) {
			log.Printf("[store] Schema version mismatch — deleting %s and recreating", path)
			os.Remove(path)
			os.Remove(path + "-wal")
			os.Remove(path + "-shm")
		}
	}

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

	if err := db.initSchema(); err != nil {
		sqldb.Close()
		return nil, err
	}

	// Data-preserving column addition for existing databases — bumping schemaVersion
	// would trigger needsReset's full wipe-and-recreate, which is not acceptable here
	// since this database also holds the user's Yggdrasil identity/peer_id (see the
	// DedupePostMedia comment below for the same reasoning).
	if err := db.ensureRawEventColumn(); err != nil {
		log.Printf("[store] Failed to ensure post.raw_event column: %v", err)
	}

	// New table (not a column addition), so plain CREATE TABLE IF NOT EXISTS is
	// idempotent on its own — no PRAGMA table_info dance needed like above.
	if _, err := db.sql.Exec(`CREATE TABLE IF NOT EXISTS wantlist_cache (
		want_key     TEXT PRIMARY KEY,
		fulfilled_at INTEGER NOT NULL DEFAULT (unixepoch()),
		fulfilled_by TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		log.Printf("[store] Failed to ensure wantlist_cache table: %v", err)
	}

	// Cheap and idempotent once caught up (finds nothing to delete after the
	// first pass) — cleans up post_media rows stacked up by a since-fixed
	// duplication bug in pkg/twitter/sync.go's storePost. A full schema
	// reset (see needsReset above) isn't appropriate here: this app's
	// Yggdrasil identity/peer_id is stored in this same database, so wiping
	// it would churn the swarm identity, not just re-sync posts.
	ctx := context.Background()
	if rows, err := db.Q.DedupePostMedia(ctx); err != nil {
		log.Printf("[store] Failed to dedupe post_media: %v", err)
	} else if rows > 0 {
		log.Printf("[store] Removed %d duplicate post_media row(s)", rows)
	}

	return db, nil
}

func (db *DB) Close() error {
	return db.sql.Close()
}

func (db *DB) SQL() *sql.DB {
	return db.sql
}

func needsReset(path string) bool {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return false
	}
	tmpDB, err := sql.Open("sqlite3", path+"?_journal_mode=WAL")
	if err != nil {
		return true
	}
	defer tmpDB.Close()
	var version int
	if err := tmpDB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return true
	}
	return version != schemaVersion
}

// ensureRawEventColumn adds post.raw_event via ALTER TABLE if it's missing — for
// databases created before this column existed in schema.sql. Idempotent: checks
// PRAGMA table_info first rather than attempting the ALTER unconditionally, since
// SQLite errors on a duplicate column name.
func (db *DB) ensureRawEventColumn() error {
	rows, err := db.sql.Query("PRAGMA table_info(post)")
	if err != nil {
		return fmt.Errorf("table_info(post): %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "raw_event" {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = db.sql.Exec("ALTER TABLE post ADD COLUMN raw_event TEXT NOT NULL DEFAULT ''")
	return err
}

func (db *DB) initSchema() error {
	var version int
	_ = db.sql.QueryRow("PRAGMA user_version").Scan(&version)
	if version == schemaVersion {
		return nil
	}

	log.Printf("[store] Initializing database schema (version %d)", schemaVersion)

	tx, err := db.sql.Begin()
	if err != nil {
		return fmt.Errorf("store: begin init: %w", err)
	}

	if _, err := tx.Exec(schemaSQL); err != nil {
		tx.Rollback()
		return fmt.Errorf("store: schema init failed: %w", err)
	}

	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		tx.Rollback()
		return fmt.Errorf("store: set user_version: %w", err)
	}
	return tx.Commit()
}
