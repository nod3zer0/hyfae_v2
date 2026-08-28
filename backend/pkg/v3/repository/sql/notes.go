package sql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type sqlNoteRepo struct {
	q *db.Queries
}

func (r *sqlNoteRepo) Save(ctx context.Context, note network.Note) error {
	return r.q.SaveNote(ctx, db.SaveNoteParams{
		ID:           note.ID,
		Content:      note.Content,
		Timestamp:    note.Timestamp.UTC().Unix(),
		AuthorPubkey: note.Author.Node.Pubkey,
		Kind:         int64(note.Kind),
	})
}

func (r *sqlNoteRepo) Get(ctx context.Context, id string) (network.Note, error) {
	row, err := r.q.GetNote(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return network.Note{}, repository.ErrNotFound
		}
		return network.Note{}, err
	}
	return noteFromRow(row), nil
}

func (r *sqlNoteRepo) Delete(ctx context.Context, id string) error {
	return r.q.DeleteNote(ctx, id)
}

func (r *sqlNoteRepo) List(ctx context.Context) ([]network.Note, error) {
	rows, err := r.q.ListNotes(ctx)
	if err != nil {
		return nil, err
	}
	return notesFromRows(rows), nil
}

func (r *sqlNoteRepo) ListByAuthor(ctx context.Context, pubkey string) ([]network.Note, error) {
	rows, err := r.q.ListNotesByAuthor(ctx, pubkey)
	if err != nil {
		return nil, err
	}
	return notesFromRows(rows), nil
}

func (r *sqlNoteRepo) ListByKind(ctx context.Context, kind int) ([]network.Note, error) {
	rows, err := r.q.ListNotesByKind(ctx, int64(kind))
	if err != nil {
		return nil, err
	}
	return notesFromRows(rows), nil
}

// ─── mapping helpers ──────────────────────────────────────────────────────────

func noteFromRow(row db.Note) network.Note {
	return network.Note{
		ID:        row.ID,
		Content:   row.Content,
		Timestamp: time.Unix(row.Timestamp, 0).UTC(),
		Author:    social.Contact{Node: social.NewNode(row.AuthorPubkey, "")},
		Kind:      int(row.Kind),
	}
}

func notesFromRows(rows []db.Note) []network.Note {
	notes := make([]network.Note, len(rows))
	for i, row := range rows {
		notes[i] = noteFromRow(row)
	}
	return notes
}
