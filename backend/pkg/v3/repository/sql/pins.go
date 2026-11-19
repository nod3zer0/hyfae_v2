package sql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlPinRepo is the pinned-notes custodianship store (pins-and-saves
// ticket 01). Pins are local custody rows over the notes store's ids;
// nothing here touches note content — the deletion-ask flow's "delete"
// leg deletes through the notes store, sequenced by the post module's
// op, never inside this file.
type sqlPinRepo struct {
	q    *db.Queries
	pool *sql.DB
}

func (r *sqlPinRepo) Pin(ctx context.Context, noteID, scope, owner, value string, at int64) error {
	if noteID == "" || scope == "" {
		return fmt.Errorf("pins: note id and scope are required")
	}
	return r.q.UpsertPinnedNote(ctx, db.UpsertPinnedNoteParams{
		NoteID:   noteID,
		PinnedAt: at,
		Scope:    scope,
		Owner:    owner,
		Value:    value,
	})
}

func (r *sqlPinRepo) Unpin(ctx context.Context, noteID, scope, owner string) error {
	return r.q.DeletePinnedNote(ctx, db.DeletePinnedNoteParams{
		NoteID: noteID,
		Scope:  scope,
		Owner:  owner,
	})
}

func (r *sqlPinRepo) UnpinEvidence(ctx context.Context, owner, value string) error {
	return r.q.DeleteEvidencePins(ctx, db.DeleteEvidencePinsParams{
		Owner: owner,
		Value: value,
	})
}

// PinnedAmong is hand-written over the pool (sqlc's parser drops the
// json_each parameter - the co_flags.sql lesson): which of these ids
// carry an ACTIVE pin, one batched read for the kind:5 handler's
// pre-check.
func (r *sqlPinRepo) PinnedAmong(ctx context.Context, noteIDs []string) (map[string][]repository.PinnedNote, error) {
	out := map[string][]repository.PinnedNote{}
	if len(noteIDs) == 0 {
		return out, nil
	}
	idsJSON, err := json.Marshal(noteIDs)
	if err != nil {
		return nil, fmt.Errorf("pins: marshal note ids: %w", err)
	}
	const pinsQuery = `SELECT note_id, pinned_at, scope, owner, value, status, deleted_at
FROM pinned_notes
WHERE status = 'active'
  AND note_id IN (SELECT value FROM json_each(?))`
	rows, err := r.pool.QueryContext(ctx, pinsQuery, string(idsJSON))
	if err != nil {
		return nil, fmt.Errorf("pins: batch pinned read: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var noteID, scope, owner, value, status string
		var pinnedAt int64
		var deletedAt sql.NullInt64
		if err := rows.Scan(&noteID, &pinnedAt, &scope, &owner, &value, &status, &deletedAt); err != nil {
			return nil, fmt.Errorf("pins: scan pinned row: %w", err)
		}
		out[noteID] = append(out[noteID], repository.PinnedNote{
			NoteID:    noteID,
			PinnedAt:  pinnedAt,
			Scope:     scope,
			Owner:     owner,
			Value:     value,
			Status:    status,
			DeletedAt: nullInt64(deletedAt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pins: iterate pinned rows: %w", err)
	}
	return out, nil
}

func (r *sqlPinRepo) IsPinned(ctx context.Context, noteID string) (bool, error) {
	pins, err := r.PinnedAmong(ctx, []string{noteID})
	if err != nil {
		return false, err
	}
	_, ok := pins[noteID]
	return ok, nil
}

func (r *sqlPinRepo) ListPinned(ctx context.Context, scope string) ([]repository.PinnedNote, error) {
	rows, err := r.q.ListPinnedNotesByScope(ctx, scope)
	if err != nil {
		return nil, err
	}
	out := make([]repository.PinnedNote, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.PinnedNote{
			NoteID:    row.NoteID,
			PinnedAt:  row.PinnedAt,
			Scope:     row.Scope,
			Owner:     row.Owner,
			Value:     row.Value,
			Status:    row.Status,
			DeletedAt: nullInt64(row.DeletedAt),
		})
	}
	return out, nil
}

func (r *sqlPinRepo) RecordDeletionAsk(ctx context.Context, ask repository.PinnedDeletionAsk) error {
	if ask.NoteID == "" || ask.DeletionEventID == "" {
		return fmt.Errorf("pins: deletion ask needs a note id and a deletion event id")
	}
	return r.q.InsertPinnedDeletionAsk(ctx, db.InsertPinnedDeletionAskParams{
		NoteID:          ask.NoteID,
		DeletionEventID: ask.DeletionEventID,
		Author:          ask.Author,
		AskedAt:         ask.AskedAt,
	})
}

func (r *sqlPinRepo) HasBlockingDeletionAsk(ctx context.Context, noteID string) (bool, error) {
	n, err := r.q.CountBlockingDeletionAsks(ctx, noteID)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *sqlPinRepo) ListPendingDeletionAsks(ctx context.Context) ([]repository.PinnedDeletionAsk, error) {
	rows, err := r.q.ListPendingDeletionAsks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.PinnedDeletionAsk, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.PinnedDeletionAsk{
			NoteID:          row.NoteID,
			DeletionEventID: row.DeletionEventID,
			Author:          row.Author,
			AskedAt:         row.AskedAt,
			Answer:          row.Answer,
		})
	}
	return out, nil
}

func (r *sqlPinRepo) AnswerDeletionAsk(ctx context.Context, noteID, answer string) error {
	if answer != "keep" && answer != "delete" {
		return fmt.Errorf("pins: deletion ask answer must be keep or delete")
	}
	return r.q.AnswerPinnedDeletionAsk(ctx, db.AnswerPinnedDeletionAskParams{
		Answer: answer,
		NoteID: noteID,
	})
}

func (r *sqlPinRepo) MarkPinKept(ctx context.Context, noteID string) error {
	return r.q.MarkPinsKept(ctx, noteID)
}

func (r *sqlPinRepo) MarkPinDeleted(ctx context.Context, noteID string, at int64) error {
	return r.q.MarkPinsDeleted(ctx, db.MarkPinsDeletedParams{
		NoteID:    noteID,
		DeletedAt: sql.NullInt64{Int64: at, Valid: true},
	})
}

// nullInt64 converts an optional deleted_at column.
func nullInt64(v sql.NullInt64) int64 {
	if !v.Valid {
		return 0
	}
	return v.Int64
}
