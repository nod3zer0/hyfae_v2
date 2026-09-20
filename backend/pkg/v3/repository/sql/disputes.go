package sql

import (
	"context"
	"database/sql"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlDisputeRepo struct {
	q *db.Queries
}

func (r *sqlDisputeRepo) Save(ctx context.Context, d repository.TagDispute) error {
	return r.q.UpsertDispute(ctx, db.UpsertDisputeParams{
		PostID:         d.PostID,
		Tag:            d.Tag,
		DisputerPubkey: d.DisputerPubkey,
		CreatedAt:      d.CreatedAt,
	})
}

func (r *sqlDisputeRepo) Get(ctx context.Context, postID, tag, disputerPubkey string) (repository.TagDispute, error) {
	row, err := r.q.GetDispute(ctx, db.GetDisputeParams{PostID: postID, Tag: tag, DisputerPubkey: disputerPubkey})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.TagDispute{}, repository.ErrNotFound
		}
		return repository.TagDispute{}, err
	}
	return disputeFromRow(row), nil
}

func (r *sqlDisputeRepo) Resolve(ctx context.Context, postID, tag, disputerPubkey string, valid bool) error {
	status := repository.DisputeInvalid
	if valid {
		status = repository.DisputeValid
	}
	res, err := r.q.ResolveDispute(ctx, db.ResolveDisputeParams{
		Status:         string(status),
		PostID:         postID,
		Tag:            tag,
		DisputerPubkey: disputerPubkey,
	})
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return repository.ErrAlreadyResolved
	}
	return nil
}

func (r *sqlDisputeRepo) List(ctx context.Context) ([]repository.TagDispute, error) {
	rows, err := r.q.ListDisputes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.TagDispute, len(rows))
	for i, row := range rows {
		out[i] = disputeFromRow(row)
	}
	return out, nil
}

func (r *sqlDisputeRepo) ListForPost(ctx context.Context, postID string) ([]repository.TagDispute, error) {
	rows, err := r.q.ListDisputesForPost(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]repository.TagDispute, len(rows))
	for i, row := range rows {
		out[i] = disputeFromRow(row)
	}
	return out, nil
}

func disputeFromRow(row db.TagDispute) repository.TagDispute {
	return repository.TagDispute{
		PostID:         row.PostID,
		Tag:            row.Tag,
		DisputerPubkey: row.DisputerPubkey,
		Status:         repository.DisputeStatus(row.Status),
		CreatedAt:      row.CreatedAt,
	}
}
