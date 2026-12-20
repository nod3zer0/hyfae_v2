package sql

import (
	"context"
	"encoding/json"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlVouchListRepo is the vouch layer's storage (moderation-standing
// tickets 04/05): one replaceable row per author. The pubkeys JSON is
// decoded here so callers never see the storage encoding; an empty
// edition is an empty (non-nil) slice, the retract-all shape.
type sqlVouchListRepo struct {
	q *db.Queries
}

func (r *sqlVouchListRepo) UpsertVouchList(ctx context.Context, author string, pubkeys []string, updatedAt int64) error {
	raw, err := json.Marshal(pubkeys)
	if err != nil {
		return err
	}
	return r.q.UpsertVouchList(ctx, db.UpsertVouchListParams{
		Author:    author,
		Pubkeys:   string(raw),
		UpdatedAt: updatedAt,
	})
}

func (r *sqlVouchListRepo) GetVouchList(ctx context.Context, author string) (repository.VouchList, error) {
	row, err := r.q.GetVouchList(ctx, author)
	if err != nil {
		return repository.VouchList{}, err
	}
	return repository.VouchList{
		Author:    row.Author,
		Pubkeys:   row.Pubkeys,
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func (r *sqlVouchListRepo) ListVouchLists(ctx context.Context) ([]repository.VouchList, error) {
	rows, err := r.q.ListVouchLists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.VouchList, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.VouchList{Author: row.Author, Pubkeys: row.Pubkeys, UpdatedAt: row.UpdatedAt})
	}
	return out, nil
}

// VouchPubkeys decodes the stored JSON array; an unparseable row reads
// empty (fail-open, the settings kv's own rule) — the policy gate must
// never hard-fail a read over a malformed row.
func VouchPubkeys(raw string) []string {
	out := []string{}
	if raw == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

var _ repository.VouchListRepository = (*sqlVouchListRepo)(nil)
