package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlContributionRepo is the contribution ledger (main-functions
// ticket 05): rows are appended per observed serving — this node
// serving a peer's fetch (the Fulfiller's delivery path), or a peer
// answering one of this node's wants (the requester side's marker
// attribution) — and read back whole for the module-side exponential
// decay. Serving volume only counts toward wants this node actually
// saw expressed (the answer's anti-gaming rule a): the ledger's rows
// exist only on the fetch path, never on unprompted pushes.
type sqlContributionRepo struct {
	q *db.Queries
}

var _ repository.ContributionRepository = (*sqlContributionRepo)(nil)

func (r *sqlContributionRepo) RecordContribution(ctx context.Context, entry repository.ContributionEntry) error {
	kind := entry.Kind
	if kind == "" {
		kind = repository.ContributionKindEvent // rows written before the column existed read as events
	}
	return r.q.RecordContribution(ctx, db.RecordContributionParams{
		Peer:      entry.Peer,
		NoteIds:   entry.NoteIDs,
		Weight:    entry.Weight,
		ServedAt:  entry.ServedAt,
		Kind:      kind,
		Requester: entry.Requester,
	})
}

func (r *sqlContributionRepo) ListContributions(ctx context.Context) ([]repository.ContributionEntry, error) {
	rows, err := r.q.ListContributions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.ContributionEntry, len(rows))
	for i, row := range rows {
		kind := row.Kind
		if kind == "" {
			kind = repository.ContributionKindEvent
		}
		out[i] = repository.ContributionEntry{
			Peer:      row.Peer,
			NoteIDs:   row.NoteIds,
			Weight:    row.Weight,
			ServedAt:  row.ServedAt,
			Kind:      kind,
			Requester: row.Requester,
		}
	}
	return out, nil
}

func (r *sqlContributionRepo) PruneContributions(ctx context.Context, olderThan int64) error {
	return r.q.PruneContributions(ctx, olderThan)
}
