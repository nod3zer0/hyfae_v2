package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlTagActivityRepo is the durable topic-activity atlas
// (network-resilience ticket 02): rows upserted per flushed
// observation, read whole for boot seeding, pruned by age.
type sqlTagActivityRepo struct {
	q *db.Queries
}

var _ repository.TagActivityRepository = (*sqlTagActivityRepo)(nil)

func (r *sqlTagActivityRepo) RecordTagActivity(ctx context.Context, entry network.TagActivityEntry) error {
	return r.q.RecordTagActivity(ctx, db.RecordTagActivityParams{
		Tag:          entry.Tag,
		Subject:      entry.Subject,
		Kind:         entry.Kind,
		Observations: int64(entry.Observations),
		LastSeen:     entry.LastSeen,
	})
}

func (r *sqlTagActivityRepo) ListTagActivity(ctx context.Context, kind string) ([]network.TagActivityEntry, error) {
	rows, err := r.q.ListTagActivity(ctx, kind)
	if err != nil {
		return nil, err
	}
	out := make([]network.TagActivityEntry, len(rows))
	for i, row := range rows {
		out[i] = network.TagActivityEntry{
			Tag:          row.Tag,
			Subject:      row.Subject,
			Kind:         row.Kind,
			Observations: int(row.Observations),
			LastSeen:     row.LastSeen,
		}
	}
	return out, nil
}

func (r *sqlTagActivityRepo) PruneTagActivity(ctx context.Context, olderThan int64) error {
	return r.q.PruneTagActivity(ctx, olderThan)
}
