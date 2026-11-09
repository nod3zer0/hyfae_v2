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
