package sql

import (
	"context"
	"database/sql"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlMediaRepo struct {
	pool *sql.DB
	q    *db.Queries
}

// Put records a blob. The generated upsert refreshes identity columns
// but never pin state, per the repository interface's own contract.
func (r *sqlMediaRepo) Put(ctx context.Context, b repository.MediaBlob) error {
	pinned := int64(0)
	if b.Pinned {
		pinned = 1
	}
	return r.q.PutMediaBlob(ctx, db.PutMediaBlobParams{
		Cid:       b.CID,
		Sha256:    b.SHA256,
		DataPath:  b.DataPath,
		SizeBytes: b.Size,
		Pinned:    pinned,
	})
}

func (r *sqlMediaRepo) Get(ctx context.Context, cid string) (repository.MediaBlob, error) {
	row, err := r.q.GetMediaBlob(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.MediaBlob{}, repository.ErrNotFound
	}
	if err != nil {
		return repository.MediaBlob{}, err
	}
	return mediaBlobFromRow(row), nil
}

func (r *sqlMediaRepo) GetBySHA256(ctx context.Context, sha256 string) (repository.MediaBlob, error) {
	row, err := r.q.GetMediaBlobBySHA256(ctx, sha256)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.MediaBlob{}, repository.ErrNotFound
	}
	if err != nil {
		return repository.MediaBlob{}, err
	}
	return mediaBlobFromRow(row), nil
}

// SetPinned flips the flag; pinning an unknown CID is a no-op because
// the UPDATE simply matches no row, which is the documented contract.
func (r *sqlMediaRepo) SetPinned(ctx context.Context, cid string, pinned bool) error {
	v := int64(0)
	if pinned {
		v = 1
	}
	return r.q.SetMediaBlobPinned(ctx, db.SetMediaBlobPinnedParams{
		Pinned: v,
		Cid:    cid,
	})
}

func (r *sqlMediaRepo) Touch(ctx context.Context, cid string, at int64) error {
	return r.q.TouchMediaBlob(ctx, db.TouchMediaBlobParams{
		LastAccess: at,
		Cid:        cid,
	})
}

func (r *sqlMediaRepo) ListPinned(ctx context.Context) ([]repository.MediaBlob, error) {
	rows, err := r.q.ListPinnedMediaBlobs(ctx)
	if err != nil {
		return nil, err
	}
	return mediaBlobsFromRows(rows), nil
}

func (r *sqlMediaRepo) ListEvictable(ctx context.Context) ([]repository.MediaBlob, error) {
	rows, err := r.q.ListEvictableMediaBlobs(ctx)
	if err != nil {
		return nil, err
	}
	return mediaBlobsFromRows(rows), nil
}

func (r *sqlMediaRepo) SizeStats(ctx context.Context) (repository.MediaSizeStats, error) {
	row, err := r.q.MediaSizeStats(ctx)
	if err != nil {
		return repository.MediaSizeStats{}, err
	}
	// sqlc types SUM() columns as interface{} on SQLite; both sides are
	// integers by construction (size_bytes is INTEGER, COALESCE backs the
	// empty-table case with 0).
	return repository.MediaSizeStats{
		Total:  toInt64(row.TotalBytes),
		Pinned: toInt64(row.PinnedBytes),
	}, nil
}

// toInt64 normalizes a sqlc SUM() result (any of int64/float64/int
// depending on driver path) into an int64.
func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	case int:
		return int64(n)
	default:
		return 0
	}
}

func (r *sqlMediaRepo) Delete(ctx context.Context, cid string) error {
	return r.q.DeleteMediaBlob(ctx, cid)
}

func mediaBlobFromRow(row db.MediaBlob) repository.MediaBlob {
	return repository.MediaBlob{
		CID:        row.Cid,
		SHA256:     row.Sha256,
		DataPath:   row.DataPath,
		Size:       row.SizeBytes,
		Pinned:     row.Pinned != 0,
		LastAccess: row.LastAccess,
	}
}

func mediaBlobsFromRows(rows []db.MediaBlob) []repository.MediaBlob {
	out := make([]repository.MediaBlob, len(rows))
	for i, row := range rows {
		out[i] = mediaBlobFromRow(row)
	}
	return out
}

// --- Upload outbox (wasm-e2e ticket 02's store->respond reorder) ---

func outboxRowFromRow(row db.MediaOutbox) repository.MediaOutboxRow {
	return repository.MediaOutboxRow{
		CID:       row.Cid,
		SHA256:    row.Sha256,
		State:     repository.MediaUploadState(row.State),
		URL:       row.Url,
		Attempts:  int(row.Attempts),
		LastError: row.LastError,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

// OutboxPut records a pending mirror upload. The WHERE-guarded upsert
// means a canceled row stays canceled — a retry the UI drives goes
// through the module's outbox.retry op, which resets the state
// explicitly, never through a bare re-put.
func (r *sqlMediaRepo) OutboxPut(ctx context.Context, cid, sha256 string, at int64) error {
	return r.q.PutMediaOutbox(ctx, db.PutMediaOutboxParams{
		Cid:       cid,
		Sha256:    sha256,
		CreatedAt: at,
		UpdatedAt: at,
	})
}

func (r *sqlMediaRepo) OutboxSetUploaded(ctx context.Context, cid, url string, at int64) error {
	return r.q.SetMediaOutboxUploaded(ctx, db.SetMediaOutboxUploadedParams{
		Url:       url,
		UpdatedAt: at,
		Cid:       cid,
	})
}

func (r *sqlMediaRepo) OutboxSetFailed(ctx context.Context, cid, lastError string, at int64) error {
	return r.q.SetMediaOutboxFailed(ctx, db.SetMediaOutboxFailedParams{
		LastError: lastError,
		UpdatedAt: at,
		Cid:       cid,
	})
}

func (r *sqlMediaRepo) OutboxSetCanceled(ctx context.Context, cid string, at int64) error {
	return r.q.SetMediaOutboxCanceled(ctx, db.SetMediaOutboxCanceledParams{
		UpdatedAt: at,
		Cid:       cid,
	})
}

func (r *sqlMediaRepo) OutboxGet(ctx context.Context, cid string) (repository.MediaOutboxRow, error) {
	row, err := r.q.GetMediaOutbox(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.MediaOutboxRow{}, repository.ErrNotFound
	}
	if err != nil {
		return repository.MediaOutboxRow{}, err
	}
	return outboxRowFromRow(row), nil
}

func (r *sqlMediaRepo) OutboxList(ctx context.Context, limit int) ([]repository.MediaOutboxRow, error) {
	rows, err := r.q.ListMediaOutbox(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	out := make([]repository.MediaOutboxRow, len(rows))
	for i, row := range rows {
		out[i] = outboxRowFromRow(row)
	}
	return out, nil
}

func (r *sqlMediaRepo) OutboxCountPending(ctx context.Context) (int, error) {
	n, err := r.q.CountPendingMediaOutbox(ctx)
	return int(n), err
}
