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

	if err := db.ensureTrustEvaluationAgreementColumn(); err != nil {
		log.Printf("[store] Failed to ensure trust_evaluation.agreement column: %v", err)
	}

	if err := db.ensurePostReplyRootColumn(); err != nil {
		log.Printf("[store] Failed to ensure post_reply.root_event_id column: %v", err)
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

	// New tables for the WoT-gated wiki feature (pkg/wiki) — same reasoning as
	// wantlist_cache above: plain CREATE TABLE IF NOT EXISTS is idempotent for
	// databases already at the current schemaVersion, which never re-run schema.sql.
	if err := db.ensureWikiTables(); err != nil {
		log.Printf("[store] Failed to ensure wiki tables: %v", err)
	}

	// New table (not a column addition), same reasoning as wantlist_cache above —
	// backs pkg/wot's per-post rating, aggregated into trust_evaluation.
	if _, err := db.sql.Exec(`CREATE TABLE IF NOT EXISTS post_rating (
		post_event_id TEXT    PRIMARY KEY REFERENCES post(event_id) ON DELETE CASCADE,
		weight        REAL    NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
		agreement     REAL    CHECK(agreement >= -1.0 AND agreement <= 1.0),
		source        TEXT    NOT NULL DEFAULT 'compass',
		created_at    INTEGER NOT NULL DEFAULT (unixepoch()),
		updated_at    INTEGER NOT NULL DEFAULT (unixepoch())
	)`); err != nil {
		log.Printf("[store] Failed to ensure post_rating table: %v", err)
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

	// Same reasoning as DedupePostMedia above — attaching the same wiki article to
	// the same post twice used to insert a second row instead of updating the first.
	// Must run before creating idx_post_wiki_context_unique below, since that index
	// creation fails outright on a database that still has duplicate rows.
	if rows, err := db.Q.DedupePostWikiContext(ctx); err != nil {
		log.Printf("[store] Failed to dedupe post_wiki_context: %v", err)
	} else if rows > 0 {
		log.Printf("[store] Removed %d duplicate post_wiki_context row(s)", rows)
	}

	// Index (not a column), so CREATE ... IF NOT EXISTS is idempotent on its own —
	// same reasoning as wantlist_cache/wiki tables above.
	if _, err := db.sql.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_post_wiki_context_unique ON post_wiki_context(post_event_id, d_tag)`); err != nil {
		log.Printf("[store] Failed to ensure idx_post_wiki_context_unique: %v", err)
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

// ensureTrustEvaluationAgreementColumn adds trust_evaluation.agreement via ALTER TABLE
// for databases created before the agree/disagree axis existed. Existing rows get NULL,
// which satisfies the column's CHECK constraint (NULL comparisons never violate CHECK).
func (db *DB) ensureTrustEvaluationAgreementColumn() error {
	rows, err := db.sql.Query("PRAGMA table_info(trust_evaluation)")
	if err != nil {
		return fmt.Errorf("table_info(trust_evaluation): %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "agreement" {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = db.sql.Exec("ALTER TABLE trust_evaluation ADD COLUMN agreement REAL CHECK(agreement >= -1.0 AND agreement <= 1.0)")
	return err
}

// ensurePostReplyRootColumn adds post_reply.root_event_id via ALTER TABLE for databases
// created before multi-level reply threading existed, then backfills it from
// parent_event_id — safe because every pre-existing reply was exactly one level deep,
// so its immediate parent was always the thread root too.
func (db *DB) ensurePostReplyRootColumn() error {
	rows, err := db.sql.Query("PRAGMA table_info(post_reply)")
	if err != nil {
		return fmt.Errorf("table_info(post_reply): %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "root_event_id" {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if _, err := db.sql.Exec("ALTER TABLE post_reply ADD COLUMN root_event_id TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	_, err = db.sql.Exec("UPDATE post_reply SET root_event_id = parent_event_id WHERE root_event_id = ''")
	return err
}

// ensureWikiTables creates the pkg/wiki schema for databases that predate it. See
// sql/schema.sql for column comments — kept in sync there for fresh installs.
func (db *DB) ensureWikiTables() error {
	_, err := db.sql.Exec(`
		CREATE TABLE IF NOT EXISTS wiki_article (
			event_id            TEXT    PRIMARY KEY,
			d_tag               TEXT    NOT NULL,
			author_pub          TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
			title               TEXT    NOT NULL DEFAULT '',
			content             TEXT    NOT NULL DEFAULT '',
			fork_of_event_id    TEXT    NOT NULL DEFAULT '',
			fork_of_coordinate  TEXT    NOT NULL DEFAULT '',
			defer_of_event_id   TEXT    NOT NULL DEFAULT '',
			defer_of_coordinate TEXT    NOT NULL DEFAULT '',
			source_post_id      TEXT    NOT NULL DEFAULT '',
			created_at          INTEGER NOT NULL DEFAULT 0,
			raw_event           TEXT    NOT NULL DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS idx_wiki_article_d_tag ON wiki_article(d_tag);
		CREATE INDEX IF NOT EXISTS idx_wiki_article_author ON wiki_article(author_pub);
		CREATE INDEX IF NOT EXISTS idx_wiki_article_fork_of ON wiki_article(fork_of_event_id);

		CREATE TABLE IF NOT EXISTS wiki_article_head (
			d_tag      TEXT    NOT NULL,
			author_pub TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
			event_id   TEXT    NOT NULL REFERENCES wiki_article(event_id) ON DELETE CASCADE,
			created_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (d_tag, author_pub)
		);
		CREATE INDEX IF NOT EXISTS idx_wiki_article_head_d_tag ON wiki_article_head(d_tag);

		CREATE TABLE IF NOT EXISTS wiki_endorsement (
			event_id          TEXT    PRIMARY KEY,
			target_event_id   TEXT    NOT NULL,
			target_coordinate TEXT    NOT NULL DEFAULT '',
			labeler_pub       TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
			label_value       TEXT    NOT NULL CHECK(label_value IN ('endorse', 'debunk')),
			reason            TEXT    NOT NULL DEFAULT '',
			created_at        INTEGER NOT NULL DEFAULT 0
		);
		CREATE INDEX IF NOT EXISTS idx_wiki_endorsement_target ON wiki_endorsement(target_event_id);

		CREATE TABLE IF NOT EXISTS wiki_endorsement_head (
			target_event_id TEXT    NOT NULL,
			labeler_pub     TEXT    NOT NULL,
			label_value     TEXT    NOT NULL CHECK(label_value IN ('endorse', 'debunk')),
			created_at      INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (target_event_id, labeler_pub)
		);

		CREATE TABLE IF NOT EXISTS post_wiki_context (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			post_event_id TEXT    NOT NULL REFERENCES post(event_id) ON DELETE CASCADE,
			d_tag         TEXT    NOT NULL,
			wiki_event_id TEXT    NOT NULL DEFAULT '',
			attached_by   TEXT    NOT NULL,
			wot_rating    INTEGER,
			created_at    INTEGER NOT NULL DEFAULT (unixepoch())
		);
	`)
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
