package sql

import (
	"context"
	"database/sql"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

type sqlWoTRepo struct {
	pool *sql.DB // kept for BatchSavePeerRatings when called outside WithTx
	q    *db.Queries
}

// ─── Self vector ──────────────────────────────────────────────────────────────

func (r *sqlWoTRepo) SaveSelfRating(ctx context.Context, tag, targetID string, ev wot.Evidence, at time.Time) error {
	// Zero mass is honest absence (ADR 0038): persist it as no row, not
	// as a (0,0) ghost whose P would read the base rate ½ from a
	// "known" position. The engine prunes sub-threshold mass on its
	// own side; the store only honours exact zero.
	if ev.Mass() <= 0 {
		return r.q.DeleteSelfRating(ctx, db.DeleteSelfRatingParams{
			Tag:      tag,
			TargetID: targetID,
		})
	}
	return r.q.SaveSelfRating(ctx, db.SaveSelfRatingParams{
		Tag:            tag,
		TargetID:       targetID,
		R:              ev.R,
		W:              ev.W,
		MaterializedAt: at.Unix(),
	})
}

func (r *sqlWoTRepo) DeleteSelfRating(ctx context.Context, tag, targetID string) error {
	return r.q.DeleteSelfRating(ctx, db.DeleteSelfRatingParams{
		Tag:      tag,
		TargetID: targetID,
	})
}

func (r *sqlWoTRepo) LoadSelfVector(ctx context.Context) (map[string]map[string]wot.Evidence, error) {
	rows, err := r.q.LoadSelfVector(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]wot.Evidence)
	for _, row := range rows {
		if out[row.Tag] == nil {
			out[row.Tag] = make(map[string]wot.Evidence)
		}
		out[row.Tag][row.TargetID] = wot.Evidence{R: row.R, W: row.W}
	}
	return out, nil
}

func (r *sqlWoTRepo) LoadSelfVectorStamped(ctx context.Context) ([]wot.StampedEvidence, error) {
	rows, err := r.q.LoadSelfVectorStamped(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]wot.StampedEvidence, len(rows))
	for i, row := range rows {
		out[i] = wot.StampedEvidence{
			Tag:            row.Tag,
			Target:         row.TargetID,
			Ev:             wot.Evidence{R: row.R, W: row.W},
			MaterializedAt: time.Unix(row.MaterializedAt, 0).UTC(),
		}
	}
	return out, nil
}

// ─── Peer matrix ──────────────────────────────────────────────────────────────

func (r *sqlWoTRepo) SavePeerRating(ctx context.Context, senderID, tag, targetID string, ev wot.Evidence) error {
	return r.q.SavePeerRating(ctx, db.SavePeerRatingParams{
		Tag:      tag,
		SenderID: senderID,
		TargetID: targetID,
		R:        ev.R,
		W:        ev.W,
	})
}

// BatchSavePeerRatings persists all ratings from senderID atomically.
// When called inside a WithTx scope the existing transaction is reused;
// when called standalone a new transaction is started (see withTx).
func (r *sqlWoTRepo) BatchSavePeerRatings(ctx context.Context, senderID string, updates map[string]map[string]wot.Evidence) error {
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		for tag, targets := range updates {
			for targetID, ev := range targets {
				err := q.SavePeerRating(ctx, db.SavePeerRatingParams{
					Tag:      tag,
					SenderID: senderID,
					TargetID: targetID,
					R:        ev.R,
					W:        ev.W,
				})
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *sqlWoTRepo) DeletePeerRating(ctx context.Context, senderID, tag, targetID string) error {
	return r.q.DeletePeerRating(ctx, db.DeletePeerRatingParams{
		Tag:      tag,
		SenderID: senderID,
		TargetID: targetID,
	})
}

func (r *sqlWoTRepo) LoadPeerMatrix(ctx context.Context) (map[string]map[string]map[string]wot.Evidence, error) {
	rows, err := r.q.LoadPeerMatrix(ctx)
	if err != nil {
		return nil, err
	}
	// out[tag][senderID][targetID] = reported evidence
	out := make(map[string]map[string]map[string]wot.Evidence)
	for _, row := range rows {
		if out[row.Tag] == nil {
			out[row.Tag] = make(map[string]map[string]wot.Evidence)
		}
		if out[row.Tag][row.SenderID] == nil {
			out[row.Tag][row.SenderID] = make(map[string]wot.Evidence)
		}
		out[row.Tag][row.SenderID][row.TargetID] = wot.Evidence{R: row.R, W: row.W}
	}
	return out, nil
}
