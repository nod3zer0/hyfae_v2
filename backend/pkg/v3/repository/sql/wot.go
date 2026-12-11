package sql

import (
	"context"
	"database/sql"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

type sqlWoTRepo struct {
	pool  *sql.DB // kept for SavePeerCells when called outside WithTx
	q     *db.Queries
	pools *sqlFeedPoolRepo
}

// ─── Self vector ──────────────────────────────────────────────────────────────

func (r *sqlWoTRepo) SaveSelfRating(ctx context.Context, tag, targetID string, ev wot.Evidence, at time.Time) error {
	// Zero mass is honest absence (ADR 0039): persist it as no row, not
	// as a (0,0) ghost whose P would read the base rate ½ from a
	// "known" position. The engine prunes sub-threshold mass on its
	// own side; the store only honours exact zero.
	var err error
	if ev.Mass() <= 0 {
		err = r.q.DeleteSelfRating(ctx, db.DeleteSelfRatingParams{Tag: tag, TargetID: targetID})
	} else {
		err = r.q.SaveSelfRating(ctx, db.SaveSelfRatingParams{
			Tag: tag, TargetID: targetID, R: ev.R, W: ev.W, MaterializedAt: at.Unix(),
		})
	}
	if err == nil {
		r.bumpTrustEpoch(ctx)
	}
	if err == nil && r.pools != nil {
		r.pools.invalidateTrust()
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

func (r *sqlWoTRepo) DeleteSelfRating(ctx context.Context, tag, targetID string) error {
	err := r.q.DeleteSelfRating(ctx, db.DeleteSelfRatingParams{Tag: tag, TargetID: targetID})
	if err == nil {
		r.bumpTrustEpoch(ctx)
	}
	if err == nil && r.pools != nil {
		r.pools.invalidateTrust()
		r.pools.refreshAfterMutation(ctx)
	}
	return err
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

// SavePeerCells upserts one sender's gossip cells atomically. The
// arbitration lives in the SQL upsert (see queries/wot.sql): last_seen
// always adopted, r/w/stamp only on a newer stamp or an equal stamp with
// more mass — identical to wot.MergePeerCells' in-memory rule.
func (r *sqlWoTRepo) SavePeerCells(ctx context.Context, senderID string, cells []wot.PeerCell) error {
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		for _, cell := range cells {
			err := q.SavePeerCell(ctx, db.SavePeerCellParams{
				Tag:      cell.Tag,
				SenderID: senderID,
				TargetID: cell.Target,
				R:        cell.Ev.R,
				W:        cell.Ev.W,
				Stamp:    cell.Stamp.Unix(),
				LastSeen: cell.LastSeen.Unix(),
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		r.bumpTrustEpoch(ctx)
	}
	if err == nil && r.pools != nil {
		r.pools.invalidateTrust()
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

func (r *sqlWoTRepo) DeletePeerRating(ctx context.Context, senderID, tag, targetID string) error {
	err := r.q.DeletePeerRating(ctx, db.DeletePeerRatingParams{Tag: tag, SenderID: senderID, TargetID: targetID})
	if err == nil {
		r.bumpTrustEpoch(ctx)
	}
	if err == nil && r.pools != nil {
		r.pools.invalidateTrust()
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

func (r *sqlWoTRepo) LoadPeerRoster(ctx context.Context) (map[string]time.Time, error) {
	rows, err := r.q.LoadPeerRoster(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		out[row.SenderID] = time.Unix(row.NewestStamp, 0).UTC()
	}
	return out, nil
}

// TrustEpoch is the shared-trust-cache's staleness probe. The write
// COUNTER, not a derived timestamp: upserts AND deletes AND retractions
// bump wot_epoch.counter inside the repo's mutation methods — the only
// write paths to either trust table — so no mutation can leave the
// epoch unchanged while the graph changed. The earlier MAX(stamp) probe
// missed deletes whose row carried an old stamp (revoke trust → cached
// engine keeps trusting the revoked peer until some unrelated write
// bumped the stamp max).
func (r *sqlWoTRepo) TrustEpoch(ctx context.Context) (int64, error) {
	var counter int64
	if err := r.pool.QueryRowContext(ctx,
		`SELECT COALESCE((SELECT counter FROM wot_epoch WHERE id = 1), 0)`).Scan(&counter); err != nil {
		return 0, err
	}
	return counter, nil
}

// bumpTrustEpoch advances the write counter. Best-effort: a failed bump
// must not fail the underlying mutation (the epoch probe's failure mode
// is a redundant rebuild, never lost trust data). Called after the
// mutation's own transaction committed.
func (r *sqlWoTRepo) bumpTrustEpoch(ctx context.Context) {
	_, _ = r.pool.ExecContext(ctx,
		`INSERT INTO wot_epoch (id, counter) VALUES (1, 1)
		 ON CONFLICT(id) DO UPDATE SET counter = counter + 1`)
}

func (r *sqlWoTRepo) LoadPeerCells(ctx context.Context) ([]wot.PeerCell, error) {
	rows, err := r.q.LoadPeerCells(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]wot.PeerCell, 0, len(rows))
	for _, row := range rows {
		out = append(out, wot.PeerCell{
			Sender:   row.SenderID,
			Tag:      row.Tag,
			Target:   row.TargetID,
			Ev:       wot.Evidence{R: row.R, W: row.W},
			Stamp:    time.Unix(row.Stamp, 0).UTC(),
			LastSeen: time.Unix(row.LastSeen, 0).UTC(),
		})
	}
	return out, nil
}
