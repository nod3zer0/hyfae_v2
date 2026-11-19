package sql

import (
	"context"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlParticipationRepo is the participation ledger (relays-as-trackers
// ticket 05): per-day aggregate buckets per (peer, direction, plane),
// upsert-added on every verified serving or coordination event. The write
// path owns the table's bounds — retention drops buckets older than the
// widest window, and the peer cap evicts the least-recently-active peers
// beyond it — so a Sybil flood grows the table only up to those limits,
// and the recency scan costs stay off the steady-state path (it runs only
// when the cap is actually reached).
type sqlParticipationRepo struct {
	q *db.Queries
}

var _ repository.ParticipationRepository = (*sqlParticipationRepo)(nil)

func (r *sqlParticipationRepo) Record(ctx context.Context, entry repository.ParticipationEntry) error {
	if entry.Peer == "" {
		// A row without a counterparty is nothing to aggregate: the
		// direction words only mean something across an exchange.
		return nil
	}
	if err := r.q.UpsertParticipationBucket(ctx, db.UpsertParticipationBucketParams{
		Peer:      entry.Peer,
		Direction: entry.Direction,
		Plane:     entry.Plane,
		Day:       entry.Day,
		Items:     entry.Items,
		Bytes:     entry.Bytes,
		Requests:  entry.Requests,
		Answered:  entry.Answered,
		Declined:  entry.Declined,
	}); err != nil {
		return err
	}
	// The bounds ride the write. A failed bound write does not fail the
	// recording — the counts stay true even if a prune fails once, and
	// the next write retries it.
	r.prune(ctx)
	return nil
}

// prune applies the table's two bounds: the retention window first (a
// plain DELETE below the cutoff day), then the peer cap — the recency
// scan doubles as the count, and only the rows past the cap get evicted.
func (r *sqlParticipationRepo) prune(ctx context.Context) {
	cutoff := repository.ParticipationDay(time.Now().Add(-repository.ParticipationRetention))
	if err := r.q.PruneParticipationRetention(ctx, cutoff); err != nil {
		return
	}
	recents, err := r.q.ListParticipationPeerRecency(ctx)
	if err != nil {
		return
	}
	excess := int64(len(recents)) - repository.ParticipationPeerCap
	for _, recent := range recents {
		if excess <= 0 {
			return
		}
		if err := r.q.PruneParticipationPeer(ctx, recent.Peer); err != nil {
			return
		}
		excess--
	}
}

func (r *sqlParticipationRepo) Rows(ctx context.Context, since time.Time) ([]repository.ParticipationEntry, error) {
	rows, err := r.q.ListParticipationSince(ctx, repository.ParticipationDay(since))
	if err != nil {
		return nil, err
	}
	out := make([]repository.ParticipationEntry, len(rows))
	for i, row := range rows {
		out[i] = repository.ParticipationEntry{
			Peer:      row.Peer,
			Direction: row.Direction,
			Plane:     row.Plane,
			Day:       row.Day,
			Items:     row.Items,
			Bytes:     row.Bytes,
			Requests:  row.Requests,
			Answered:  row.Answered,
			Declined:  row.Declined,
		}
	}
	return out, nil
}
