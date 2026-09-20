package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlDMRepo is the SQLite-backed DMRepository. The thinnest repo in the
// tree by design: dm_messages is append-only with a content-derived
// primary key, so Save is INSERT OR IGNORE and there is nothing to
// validate, reconcile, or version — every other repository's
// last-write-wins and stale-replay guards exist because their rows are
// mutable; these never are (ADR 0025's append-only rule).
type sqlDMRepo struct {
	q *db.Queries
}

func (r *sqlDMRepo) Save(ctx context.Context, m repository.DM) error {
	return r.q.SaveDM(ctx, db.SaveDMParams{
		ID:        m.ID,
		Author:    m.Author,
		Peer:      m.Peer,
		Content:   m.Content,
		CreatedAt: m.CreatedAt,
	})
}

func (r *sqlDMRepo) History(ctx context.Context, peer string) ([]repository.DM, error) {
	rows, err := r.q.ListDMsByPeer(ctx, peer)
	if err != nil {
		return nil, err
	}
	out := make([]repository.DM, len(rows))
	for i, row := range rows {
		out[i] = dmFromRow(row)
	}
	return out, nil
}

func (r *sqlDMRepo) Conversations(ctx context.Context) ([]repository.DM, error) {
	rows, err := r.q.ListDMConversations(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.DM, len(rows))
	for i, row := range rows {
		out[i] = dmFromRow(row)
	}
	return out, nil
}

func dmFromRow(row db.DmMessage) repository.DM {
	return repository.DM{
		ID:        row.ID,
		Author:    row.Author,
		Peer:      row.Peer,
		Content:   row.Content,
		CreatedAt: row.CreatedAt,
	}
}
