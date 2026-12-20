package sql

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func (r *sqlMediaRepo) RecordMediaAttachments(ctx context.Context, evidence []repository.MediaAttachmentEvidence) error {
	if r.pool == nil {
		return fmt.Errorf("media attribution: no database connection")
	}
	if len(evidence) == 0 {
		return nil
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("media attribution: begin: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO media_attachments
(reference_id, sha256, cid, author_pubkey, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(reference_id, sha256) DO UPDATE SET
cid = excluded.cid, author_pubkey = excluded.author_pubkey,
tags_json = excluded.tags_json, created_at = excluded.created_at`)
	if err != nil {
		return fmt.Errorf("media attribution: prepare: %w", err)
	}
	defer stmt.Close()
	for _, item := range evidence {
		if item.ReferenceID == "" || (item.SHA256 == "" && item.CID == "") {
			return fmt.Errorf("media attribution: reference id and sha256 or cid required")
		}
		tags, err := json.Marshal(item.Tags)
		if err != nil {
			return fmt.Errorf("media attribution: tags: %w", err)
		}
		if _, err := stmt.ExecContext(ctx, item.ReferenceID, item.SHA256, item.CID, item.Author, tags, item.CreatedAt); err != nil {
			return fmt.Errorf("media attribution: save: %w", err)
		}
	}
	if err := stmt.Close(); err != nil {
		return fmt.Errorf("media attribution: close: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("media attribution: commit: %w", err)
	}
	return nil
}

// MediaAttributions returns every retained post reference for one hash. It is
// deliberately a small indexed lookup: serving policy may call it per blob,
// unlike the whole-store accounting snapshot used by storage screens.
func (r *sqlMediaRepo) MediaAttributions(ctx context.Context, sha256 string) ([]repository.MediaAttachmentEvidence, error) {
	if r.pool == nil {
		return nil, fmt.Errorf("media attribution: no database connection")
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT reference_id, cid, author_pubkey, tags_json, created_at
FROM media_attachments WHERE sha256 = ? ORDER BY reference_id`, sha256)
	if err != nil {
		return nil, fmt.Errorf("media attribution: read: %w", err)
	}
	defer rows.Close()
	var out []repository.MediaAttachmentEvidence
	for rows.Next() {
		var item repository.MediaAttachmentEvidence
		var tags string
		if err := rows.Scan(&item.ReferenceID, &item.CID, &item.Author, &tags, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("media attribution: scan: %w", err)
		}
		item.SHA256 = sha256
		if err := json.Unmarshal([]byte(tags), &item.Tags); err != nil {
			return nil, fmt.Errorf("media attribution: tags: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *sqlMediaRepo) RecordChunkReferences(ctx context.Context, rootCID string, chunkCIDs []string) error {
	if r.pool == nil {
		return fmt.Errorf("media chunks: no database connection")
	}
	if rootCID == "" {
		return fmt.Errorf("media chunks: root required")
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("media chunks: begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_chunk_references WHERE root_cid = ?`, rootCID); err != nil {
		return fmt.Errorf("media chunks: replace: %w", err)
	}
	for _, chunkCID := range chunkCIDs {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_chunk_references(root_cid, chunk_cid) VALUES (?, ?)`, rootCID, chunkCID); err != nil {
			return fmt.Errorf("media chunks: save: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("media chunks: commit: %w", err)
	}
	return nil
}

func (r *sqlMediaRepo) ChunkReferencedElsewhere(ctx context.Context, rootCID, chunkCID string) (bool, error) {
	if r.pool == nil {
		return false, fmt.Errorf("media chunks: no database connection")
	}
	var referenced bool
	if err := r.pool.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_chunk_references WHERE chunk_cid = ? AND root_cid <> ?)`, chunkCID, rootCID).Scan(&referenced); err != nil {
		return false, err
	}
	return referenced, nil
}

func (r *sqlMediaRepo) ReleaseChunkReferences(ctx context.Context, rootCID string) error {
	if r.pool == nil {
		return fmt.Errorf("media chunks: no database connection")
	}
	_, err := r.pool.ExecContext(ctx, `DELETE FROM media_chunk_references WHERE root_cid = ?`, rootCID)
	return err
}
