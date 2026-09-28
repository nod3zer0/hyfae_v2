package sql

import (
	"context"
	"database/sql"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type sqlNodeRepo struct {
	q *db.Queries
}

// Save is the timestamp-guarded upsert the kind-0 ingest path rides
// (kind-0-profiles ticket 03): a Node whose UpdatedAt is older than
// the stored one is silently dropped by the SQL guard, so a replayed
// or late-arriving profile event can never roll a newer one back.
// The caller cannot observe which side won -- a stale write reports
// success either way, exactly what the ingest path wants.
func (r *sqlNodeRepo) Save(ctx context.Context, node social.Node) error {
	return r.q.SaveNode(ctx, db.SaveNodeParams{
		Pubkey:      node.Pubkey,
		Description: node.Description,
		Name:        node.Name,
		AvatarUrl:   node.AvatarURL,
		UpdatedAt:   node.UpdatedAt,
	})
}

func (r *sqlNodeRepo) Get(ctx context.Context, pubkey string) (social.Node, error) {
	row, err := r.q.GetNode(ctx, pubkey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return social.Node{}, repository.ErrNotFound
		}
		return social.Node{}, err
	}
	return social.Node{
		Pubkey:      row.Pubkey,
		Description: row.Description,
		Name:        row.Name,
		AvatarURL:    row.AvatarUrl,
	}, nil
}

func (r *sqlNodeRepo) Delete(ctx context.Context, pubkey string) error {
	return r.q.DeleteNode(ctx, pubkey)
}

func (r *sqlNodeRepo) List(ctx context.Context) ([]social.Node, error) {
	rows, err := r.q.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	nodes := make([]social.Node, len(rows))
	for i, row := range rows {
		nodes[i] = social.Node{
			Pubkey:      row.Pubkey,
			Description: row.Description,
			Name:        row.Name,
			AvatarURL:   row.AvatarUrl,
		}
	}
	return nodes, nil
}
