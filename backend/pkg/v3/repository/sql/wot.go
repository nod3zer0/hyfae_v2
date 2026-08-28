package sql

import (
	"context"
	"database/sql"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlWoTRepo struct {
	pool *sql.DB    // kept for BatchSavePeerRatings when called outside WithTx
	q    *db.Queries
}

// ─── Self vector ──────────────────────────────────────────────────────────────

func (r *sqlWoTRepo) SaveSelfRating(ctx context.Context, tag, targetID string, score float64) error {
	return r.q.SaveSelfRating(ctx, db.SaveSelfRatingParams{
		Tag:      tag,
		TargetID: targetID,
		Score:    score,
	})
}

func (r *sqlWoTRepo) DeleteSelfRating(ctx context.Context, tag, targetID string) error {
	return r.q.DeleteSelfRating(ctx, db.DeleteSelfRatingParams{
		Tag:      tag,
		TargetID: targetID,
	})
}

func (r *sqlWoTRepo) LoadSelfVector(ctx context.Context) (map[string]map[string]float64, error) {
	rows, err := r.q.LoadSelfVector(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]float64)
	for _, row := range rows {
		if out[row.Tag] == nil {
			out[row.Tag] = make(map[string]float64)
		}
		out[row.Tag][row.TargetID] = row.Score
	}
	return out, nil
}

// ─── Peer matrix ──────────────────────────────────────────────────────────────

func (r *sqlWoTRepo) SavePeerRating(ctx context.Context, senderID, tag, targetID string, score float64) error {
	return r.q.SavePeerRating(ctx, db.SavePeerRatingParams{
		Tag:      tag,
		SenderID: senderID,
		TargetID: targetID,
		Score:    score,
	})
}

// BatchSavePeerRatings persists all ratings from senderID atomically.
// When called inside a WithTx scope the existing transaction is reused via q.
// When called standalone a new transaction is started against pool.
func (r *sqlWoTRepo) BatchSavePeerRatings(ctx context.Context, senderID string, updates map[string]map[string]float64) error {
	write := func(q *db.Queries) error {
		for tag, targets := range updates {
			for targetID, score := range targets {
				err := q.SavePeerRating(ctx, db.SavePeerRatingParams{
					Tag:      tag,
					SenderID: senderID,
					TargetID: targetID,
					Score:    score,
				})
				if err != nil {
					return err
				}
			}
		}
		return nil
	}

	// If q was created from a *sql.Tx (via WithTx), reuse it directly.
	// Detect this by checking if pool is nil — txStore sets pool but txStore's
	// q already wraps the tx, so we simply call write(r.q) and let the caller's
	// tx handle atomicity.
	//
	// Heuristic: if r.q and r.pool both exist, we may or may not be in a tx.
	// We always wrap in a fresh tx when pool is available to guarantee atomicity
	// for the standalone case. The WithTx case passes a nil-pool txStore.
	if r.pool == nil {
		return write(r.q)
	}

	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin batch tx: %w", err)
	}
	if err := write(db.New(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (r *sqlWoTRepo) DeletePeerRating(ctx context.Context, senderID, tag, targetID string) error {
	return r.q.DeletePeerRating(ctx, db.DeletePeerRatingParams{
		Tag:      tag,
		SenderID: senderID,
		TargetID: targetID,
	})
}

func (r *sqlWoTRepo) LoadPeerMatrix(ctx context.Context) (map[string]map[string]map[string]float64, error) {
	rows, err := r.q.LoadPeerMatrix(ctx)
	if err != nil {
		return nil, err
	}
	// out[tag][senderID][targetID] = score
	out := make(map[string]map[string]map[string]float64)
	for _, row := range rows {
		if out[row.Tag] == nil {
			out[row.Tag] = make(map[string]map[string]float64)
		}
		if out[row.Tag][row.SenderID] == nil {
			out[row.Tag][row.SenderID] = make(map[string]float64)
		}
		out[row.Tag][row.SenderID][row.TargetID] = row.Score
	}
	return out, nil
}
