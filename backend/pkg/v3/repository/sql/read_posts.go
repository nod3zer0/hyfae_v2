package sql

import (
	"context"
	"database/sql"
	"encoding/json"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlPostReadRepo is the SQLite-backed PostReadRepository (ADR 0031):
// one idempotent row per note this user has actually read, written only
// by post.markRead. MarkRead is a loop over the generated
// insert-or-ignore (sqlc cannot bind IN-lists, the MarkNotificationRead
// discipline) and counts newly recorded rows via :execrows, so a
// re-reported impression is an honest no-op, not a second read.
type sqlPostReadRepo struct {
	pool *sql.DB // kept for ReadSet's raw json_each query; nil inside a tx
	q    *db.Queries
}

// MarkRead records impressions, returning how many were new. Unknown
// note ids are accepted without validation — the table deliberately
// carries no FK (attention history outlives the note), and the caller
// is the feed-rendering client, whose id list is by construction the
// ids the feed just served. ADR 0032 amends the timestamp half: an id
// whose insert returned 0 (already read) has its read_at touched, so
// the row records LAST attention, not first — that is what lets a
// resurfaced post stop resurfacing once actually re-seen, while the
// Marked count still counts first impressions only.
func (r *sqlPostReadRepo) MarkRead(ctx context.Context, noteIDs []string) (int, error) {
	marked := 0
	for _, id := range noteIDs {
		if id == "" {
			continue
		}
		n, err := r.q.SavePostRead(ctx, id)
		if err != nil {
			return marked, err
		}
		if n == 0 {
			if err := r.q.TouchPostRead(ctx, id); err != nil {
				return marked, err
			}
		}
		marked += int(n)
	}
	return marked, nil
}

// ActivitySinceRead is the resurfacing signal (ADR 0032): every read
// post that has comments newer than its read_at, with the count and
// the newest one's timestamp. One join query, tx-safe (it runs through
// the generated Queries); post_reads is viewer-local (one user per
// store), which is what makes the join legitimate.
func (r *sqlPostReadRepo) ActivitySinceRead(ctx context.Context) ([]repository.ReadActivity, error) {
	rows, err := r.q.NewCommentsSinceRead(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.ReadActivity, 0, len(rows))
	for _, row := range rows {
		a := repository.ReadActivity{PostID: row.PostID, NewComments: int(row.NewComments)}
		if t, ok := row.LastCommentAt.(int64); ok {
			a.LastCommentAt = t
		}
		out = append(out, a)
	}
	return out, nil
}

// readSetSQL is the batch membership read, run raw rather than through
// sqlc: the analyzer does not resolve a bind parameter inside json_each()
// (the notesReferencingSQL shape; the query text lives here rather than
// queries/ because there is no generated counterpart to document).
// The caller guards the empty-list edge case, so json_each is never
// handed an empty array.
const readSetSQL = `SELECT note_id FROM post_reads WHERE note_id IN (SELECT value FROM json_each(?))`

// ReadSet answers which of the given note ids this user has already
// read, as a set for the feed's pre-cap partition. An empty input is an
// empty answer without touching the database.
func (r *sqlPostReadRepo) ReadSet(ctx context.Context, noteIDs []string) (map[string]bool, error) {
	out := make(map[string]bool, len(noteIDs))
	if len(noteIDs) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(noteIDs))
	for _, id := range noteIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.QueryContext(ctx, readSetSQL, string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

var _ repository.PostReadRepository = (*sqlPostReadRepo)(nil)
