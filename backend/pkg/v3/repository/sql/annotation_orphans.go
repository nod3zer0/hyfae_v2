package sql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// annotationOrphanDDL preserves legacy rows while removing incidental cascade
// deletion of annotations whose roots disappear from local cache. Missing roots
// are represented by the same bounded orphan inventory on old and new stores.
var annotationOrphanDDL = map[string]string{
	"ratings": `CREATE TABLE ratings_orphan_new (
		post_id TEXT NOT NULL,
		rater_pubkey TEXT NOT NULL,
		author_pubkey TEXT NOT NULL,
		agreement REAL NOT NULL,
		quality REAL NOT NULL,
		created_at INTEGER NOT NULL,
		source TEXT NOT NULL DEFAULT 'compass',
		source_event_id TEXT,
		PRIMARY KEY (post_id, rater_pubkey)
	);
	INSERT INTO ratings_orphan_new SELECT * FROM ratings;
	DROP TABLE ratings;
	ALTER TABLE ratings_orphan_new RENAME TO ratings;`,
	"tag_disputes": `CREATE TABLE tag_disputes_orphan_new (
		post_id TEXT NOT NULL,
		tag TEXT NOT NULL,
		disputer_pubkey TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'valid', 'invalid')),
		created_at INTEGER NOT NULL,
		PRIMARY KEY (post_id, tag, disputer_pubkey)
	);
	INSERT INTO tag_disputes_orphan_new SELECT * FROM tag_disputes;
	DROP TABLE tag_disputes;
	ALTER TABLE tag_disputes_orphan_new RENAME TO tag_disputes;`,
	"wiki_merge_requests": `CREATE TABLE wiki_merge_requests_orphan_new (
		id TEXT PRIMARY KEY,
		target_author_pubkey TEXT NOT NULL,
		target_d_tag TEXT NOT NULL,
		base_revision_id TEXT NOT NULL,
		proposed_revision_id TEXT NOT NULL,
		message TEXT NOT NULL,
		proposer_pubkey TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);
	INSERT INTO wiki_merge_requests_orphan_new SELECT * FROM wiki_merge_requests;
	DROP TABLE wiki_merge_requests;
	ALTER TABLE wiki_merge_requests_orphan_new RENAME TO wiki_merge_requests;`,
}

func ensureAnnotationOrphanPolicy(ctx context.Context, pool *sql.DB) error {
	for _, table := range []string{"ratings", "tag_disputes", "wiki_merge_requests"} {
		var definition string
		err := pool.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&definition)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if !strings.Contains(strings.ToUpper(definition), "ON DELETE CASCADE") {
			continue
		}
		tx, err := pool.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, annotationOrphanDDL[table]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migrate %s orphan policy: %w", table, err)
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
