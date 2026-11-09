package sql

import (
	"context"
	"database/sql"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type sqlCachePurgeRepo struct {
	pool *sql.DB
}

func freelistPages(ctx context.Context, tx *sql.Tx) (int64, error) {
	var pages int64
	if err := tx.QueryRowContext(ctx, `PRAGMA freelist_count`).Scan(&pages); err != nil {
		return 0, err
	}
	return pages, nil
}

// deletePurgeObject shares retention's live protected-dependency predicates
// while adding a write-time recheck for viewer-local alias choices. No blocked
// tag tombstone, moderation verdict, interest or network control row is touched.
func deletePurgeObject(ctx context.Context, tx *sql.Tx, object repository.LogicalObject, self string) (bool, error) {
	authorColumn, ok := retentionAuthorColumns[object.SourceTable]
	if !ok || object.RowID <= 0 || object.Protected {
		return false, nil
	}
	return execRetentionDelete(ctx, tx, object.SourceTable, authorColumn, self, object.RowID)
}

func (r *sqlCachePurgeRepo) DeleteLogicalObjects(ctx context.Context, self string, objects []repository.LogicalObject, includeRebuildableArtifacts bool) (repository.LogicalPurgeExecution, error) {
	var result repository.LogicalPurgeExecution
	if r.pool == nil {
		return result, fmt.Errorf("cache purge: no database connection")
	}
	if self == "" {
		return result, fmt.Errorf("cache purge: active account required")
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if result.ReusablePagesBefore, err = freelistPages(ctx, tx); err != nil {
		return result, err
	}
	seen := map[string]bool{}
	for _, object := range objects {
		identity := object.SourceTable + "\x00" + fmt.Sprint(object.RowID)
		if seen[identity] {
			continue
		}
		seen[identity] = true
		var ratingPostID, ratingAuthor string
		if object.SourceTable == "ratings" {
			if err := tx.QueryRowContext(ctx, `SELECT post_id, rater_pubkey FROM ratings WHERE rowid = ?`, object.RowID).Scan(&ratingPostID, &ratingAuthor); err != nil && err != sql.ErrNoRows {
				return result, err
			}
		}
		removed, deleteErr := deletePurgeObject(ctx, tx, object, self)
		if deleteErr != nil {
			return result, fmt.Errorf("cache purge row: %w", deleteErr)
		}
		if !removed {
			result.ProtectedObjectsSkipped++
			continue
		}
		result.UniqueObjectsRemoved++
		result.LogicalContentBytesRemoved += object.ContentBytes
		if object.SourceTable == "ratings" && ratingPostID != "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM co_ratings WHERE post_id = ? AND (rater_a = ? OR rater_b = ?)`, ratingPostID, ratingAuthor, ratingAuthor); err != nil {
				return result, fmt.Errorf("cache purge co-rating artifact: %w", err)
			}
		}
	}
	if includeRebuildableArtifacts {
		for _, table := range []string{"note_embeddings", "co_ratings", "notes_fts", "wiki_revisions_fts"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
				return result, fmt.Errorf("cache purge rebuildable artifact: %w", err)
			}
		}
	}
	if result.ReusablePagesAfter, err = freelistPages(ctx, tx); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return repository.LogicalPurgeExecution{}, err
	}
	return result, nil
}
