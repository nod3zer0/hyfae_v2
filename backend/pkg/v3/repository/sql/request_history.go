package sql

import (
	"context"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlRequestHistoryRepo is the durable half of the standing-requests screen's
// History tab. It records successful satisfactions only; the network layer owns
// that decision. Count-based retention happens on every write and each read is
// bounded independently, so neither maintenance nor a screen poll scans without
// a limit.
type sqlRequestHistoryRepo struct {
	q *db.Queries
}

var _ repository.RequestHistoryRepository = (*sqlRequestHistoryRepo)(nil)

func (r *sqlRequestHistoryRepo) RecordRequestSatisfaction(
	ctx context.Context,
	entry network.CompletedRequest,
	retention int,
) error {
	if retention < 0 {
		retention = 0
	}
	if err := r.q.RecordRequestSatisfaction(ctx, db.RecordRequestSatisfactionParams{
		TargetID:    entry.ID,
		Kind:        entry.Kind,
		RequestedAt: entry.RequestedAt.Unix(),
		SatisfiedAt: entry.SatisfiedAt.Unix(),
	}); err != nil {
		return err
	}
	return r.q.TrimRequestHistory(ctx, int64(retention))
}

func (r *sqlRequestHistoryRepo) ListRequestHistory(
	ctx context.Context,
	limit int,
) ([]network.CompletedRequest, error) {
	if limit < 0 {
		limit = 0
	}
	rows, err := r.q.ListRequestHistory(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	out := make([]network.CompletedRequest, len(rows))
	for i, row := range rows {
		out[i] = network.CompletedRequest{
			ID:          row.TargetID,
			Kind:        row.Kind,
			RequestedAt: time.Unix(row.RequestedAt, 0).UTC(),
			SatisfiedAt: time.Unix(row.SatisfiedAt, 0).UTC(),
		}
	}
	return out, nil
}
