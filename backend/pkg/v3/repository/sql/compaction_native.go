//go:build !js

package sql

import (
	"context"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func reportCompaction(progress func(repository.CompactionProgress), stage string) {
	if progress != nil {
		progress(repository.CompactionProgress{Stage: stage})
	}
}

func checkpointWAL(ctx context.Context, r *sqlCompactionRepo) error {
	var busy, logFrames, checkpointed int
	if err := r.pool.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &checkpointed); err != nil {
		return fmt.Errorf("WAL checkpoint: %w", err)
	}
	if busy != 0 {
		return fmt.Errorf("WAL checkpoint is busy")
	}
	return nil
}

func (r *sqlCompactionRepo) Compact(ctx context.Context, progress func(repository.CompactionProgress)) error {
	if r.pool == nil || !platformFileMeasurementsSupported() {
		reportCompaction(progress, "unsupported")
		return repository.ErrCompactionUnsupported
	}
	var sequence int
	var name, path string
	if err := r.pool.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&sequence, &name, &path); err != nil {
		return err
	}
	if name != "main" || path == "" {
		reportCompaction(progress, "unsupported")
		return repository.ErrCompactionUnsupported
	}
	reportCompaction(progress, "support-check")
	if err := checkpointWAL(ctx, r); err != nil {
		return err
	}
	reportCompaction(progress, "checkpoint-wal")
	if _, err := r.pool.ExecContext(ctx, `VACUUM main`); err != nil {
		return fmt.Errorf("VACUUM: %w", err)
	}
	reportCompaction(progress, "vacuum")
	if err := checkpointWAL(ctx, r); err != nil {
		return err
	}
	reportCompaction(progress, "checkpoint-wal-after")
	rows, err := r.pool.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	checked := false
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			return err
		}
		if row != "ok" {
			return fmt.Errorf("SQLite integrity check failed")
		}
		checked = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !checked {
		return fmt.Errorf("SQLite integrity check returned no result")
	}
	reportCompaction(progress, "verify-integrity")
	return nil
}
