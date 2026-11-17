package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlFlaggerExclusionRepo is the flagger-influence gate's storage
// (moderation-ux ticket 05): the local-authoritative, per-scope
// "this labeler's labels weigh zero here" set. Local-only by decision —
// nothing is published about an exclusion (the mute publication
// reversal's sibling), so there is no wire mirror and no version
// anchor: the table is the whole truth, and Exclude/Unexclude are the
// whole write surface. Mirrors sqlMuteRepo's shape deliberately — the
// two verdicts are siblings, not one mechanism.
type sqlFlaggerExclusionRepo struct {
	q *db.Queries
}

func (r *sqlFlaggerExclusionRepo) Exclude(ctx context.Context, labeler, tag string) error {
	return r.q.UpsertFlaggerExclusion(ctx, db.UpsertFlaggerExclusionParams{
		LabelerPubkey: labeler,
		Tag:           tag,
	})
}

func (r *sqlFlaggerExclusionRepo) Unexclude(ctx context.Context, labeler, tag string) error {
	return r.q.DeleteFlaggerExclusion(ctx, db.DeleteFlaggerExclusionParams{
		LabelerPubkey: labeler,
		Tag:           tag,
	})
}

func (r *sqlFlaggerExclusionRepo) ListExclusions(ctx context.Context) ([]repository.FlaggerExclusion, error) {
	rows, err := r.q.ListFlaggerExclusions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.FlaggerExclusion, len(rows))
	for i, row := range rows {
		out[i] = repository.FlaggerExclusion{
			LabelerPubkey: row.LabelerPubkey,
			Tag:           row.Tag,
			ExcludedAt:    row.ExcludedAt,
		}
	}
	return out, nil
}

func (r *sqlFlaggerExclusionRepo) ListExclusionsForLabeler(ctx context.Context, labeler string) ([]repository.FlaggerExclusion, error) {
	rows, err := r.q.ListFlaggerExclusionsForLabeler(ctx, labeler)
	if err != nil {
		return nil, err
	}
	out := make([]repository.FlaggerExclusion, len(rows))
	for i, row := range rows {
		out[i] = repository.FlaggerExclusion{
			LabelerPubkey: row.LabelerPubkey,
			Tag:           row.Tag,
			ExcludedAt:    row.ExcludedAt,
		}
	}
	return out, nil
}

var _ repository.FlaggerExclusionRepository = (*sqlFlaggerExclusionRepo)(nil)
