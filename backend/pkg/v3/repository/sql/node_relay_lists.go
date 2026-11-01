package sql

import (
	"context"
	"database/sql"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlNodeRelayListRepo persists peers' advertised NIP-65 relay lists.
// The ReplaceAll shape is the follow repo's verbatim: stale-edition
// rejection up front, then delete-and-insert in one transaction, then
// the version anchor bumped last so it vouches for rows already in.
type sqlNodeRelayListRepo struct {
	pool *sql.DB
	q    *db.Queries
}

func (r *sqlNodeRelayListRepo) ReplaceAll(ctx context.Context, pubkey string, relays []repository.AdvertisedRelay, updatedAt int64) error {
	stored, err := r.q.GetRelayListVersion(ctx, pubkey)
	if err != nil {
		return err
	}
	if updatedAt < toInt64(stored) {
		return nil // a stale replay; the newer edition already won
	}
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		if err := q.DeleteRelayListRows(ctx, db.DeleteRelayListRowsParams{
			Pubkey:    pubkey,
			UpdatedAt: updatedAt,
		}); err != nil {
			return err
		}
		for _, relay := range relays {
			if err := q.AddRelayListRow(ctx, db.AddRelayListRowParams{
				Pubkey:    pubkey,
				RelayID:   relay.RelayID,
				Role:      string(relay.Role),
				UpdatedAt: updatedAt,
			}); err != nil {
				return err
			}
		}
		// The version anchor is bumped last, after the rows it vouches
		// for are in: an emptied list still leaves its high-water mark
		// behind, so a stale replay of a pre-emptying edition cannot
		// resurrect what the emptying removed (the follow_lists rule).
		return q.BumpRelayListVersion(ctx, db.BumpRelayListVersionParams{
			Pubkey:    pubkey,
			UpdatedAt: updatedAt,
		})
	})
}

func (r *sqlNodeRelayListRepo) List(ctx context.Context, pubkey string) ([]repository.AdvertisedRelay, error) {
	rows, err := r.q.ListRelayListFor(ctx, pubkey)
	if err != nil {
		return nil, err
	}
	out := make([]repository.AdvertisedRelay, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.AdvertisedRelay{
			RelayID: row.RelayID,
			Role:    repository.RelayListRole(row.Role),
		})
	}
	return out, nil
}

func (r *sqlNodeRelayListRepo) ListAll(ctx context.Context) ([]struct {
	Pubkey string
	Relay  repository.AdvertisedRelay
}, error) {
	rows, err := r.q.ListAllRelayLists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]struct {
		Pubkey string
		Relay  repository.AdvertisedRelay
	}, 0, len(rows))
	for _, row := range rows {
		out = append(out, struct {
			Pubkey string
			Relay  repository.AdvertisedRelay
		}{
			Pubkey: row.Pubkey,
			Relay: repository.AdvertisedRelay{
				RelayID: row.RelayID,
				Role:    repository.RelayListRole(row.Role),
			},
		})
	}
	return out, nil
}

// ListVersion reads the version anchor rather than MAX(updated_at) over
// the rows: the anchor outlives an emptied list, so "this author told us
// on Tuesday that they publish nowhere" keeps its date instead of
// degrading to "never heard of them". sqlc types the COALESCE result as
// interface{} (no column to infer from), hence the same toInt64 the
// stale-edition guard in ReplaceAll uses.
func (r *sqlNodeRelayListRepo) ListVersion(ctx context.Context, pubkey string) (int64, error) {
	stored, err := r.q.GetRelayListVersion(ctx, pubkey)
	if err != nil {
		return 0, err
	}
	return toInt64(stored), nil
}

func (r *sqlNodeRelayListRepo) Holders(ctx context.Context, relayID string) ([]repository.RelayListHoldersRow, error) {
	rows, err := r.q.RelayListHolders(ctx, relayID)
	if err != nil {
		return nil, err
	}
	out := make([]repository.RelayListHoldersRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.RelayListHoldersRow{
			Pubkey: row.Pubkey,
			Role:   repository.RelayListRole(row.Role),
		})
	}
	return out, nil
}
