package sql

import (
	"context"
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// Static-embedding persistence (tag-suggestion ticket 01). The
// vectors are JSON-encoded [f32] arrays: corpus sizes are thousands
// of rows and the corpus read scans the whole table anyway, so a
// packed binary format would buy nothing the scan could notice.

// embedVec is the on-disk vector encoding, a plain JSON array. Kept
// local to this file so the schema's TEXT column never leaks into
// the repository interface.
func embedVec(v []float32) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal embedding vector: %w", err)
	}
	return string(b), nil
}

func parseEmbedVec(s string) ([]float32, error) {
	var v []float32
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil, fmt.Errorf("parse embedding vector: %w", err)
	}
	return v, nil
}

// SaveEmbedding implements repository.NoteRepository.
func (r *sqlNoteRepo) SaveEmbedding(ctx context.Context, noteID string, vector []float32) error {
	enc, err := embedVec(vector)
	if err != nil {
		return err
	}
	return r.q.SaveNoteEmbedding(ctx, db.SaveNoteEmbeddingParams{
		NoteID: noteID,
		Vector: enc,
	})
}

// NotesNeedingEmbedding implements repository.NoteRepository. One
// row per note (no tag join, so no folding), content carried through
// so the backfiller embeds without a per-row re-read.
func (r *sqlNoteRepo) NotesNeedingEmbedding(ctx context.Context, kind int, limit int) ([]repository.NoteToEmbed, error) {
	rows, err := r.q.ListNotesNeedingEmbedding(ctx, db.ListNotesNeedingEmbeddingParams{
		Kind:  int64(kind),
		Limit: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.NoteToEmbed, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.NoteToEmbed{NoteID: row.ID, Content: row.Content})
	}
	return out, nil
}

// EmbeddingsForSuggest implements repository.NoteRepository. The
// query returns one row per (note, tag) — a note with no tags is one
// row with a NULL tag, and a note with three tags is three rows — so
// the rows are folded back into one NoteEmbedding per note here.
// Ordering (newest first) is preserved by the sort field riding the
// first row of each note's run.
func (r *sqlNoteRepo) EmbeddingsForSuggest(ctx context.Context, kind int, limit int) ([]repository.NoteEmbedding, error) {
	// The limit caps notes, not rows: fetch limit tags-worth of headroom,
	// then stop collecting once that many notes have been read.
	//
	// The 32 is an assumption, and it can under-fill: a note with more
	// than 32 tags consumes more than its 32-slot share of the row
	// window, so a tag-flood peer (the wire imposes no tag-count cap —
	// normalizeTags bounds spelling, not count) can shrink the window
	// to fewer than `limit` notes while more tagged notes exist. The
	// consumer is the tag suggester, where fewer candidate notes is a
	// degraded suggestion set, not a wrong answer — the honest degrade.
	// The full fix is a keyset cursor (re-query on note-id when the
	// window exhausts before `limit` notes); recorded as a ticket
	// decision rather than paid for here.
	rows, err := r.q.ListNoteEmbeddings(ctx, db.ListNoteEmbeddingsParams{
		Kind:  int64(kind),
		Limit: int64(limit) * 32,
	})
	if err != nil {
		return nil, err
	}
	var out []repository.NoteEmbedding
	for _, row := range rows {
		if len(out) > 0 && out[len(out)-1].NoteID == row.NoteID {
			if row.Tag.Valid {
				out[len(out)-1].Tags = append(out[len(out)-1].Tags, row.Tag.String)
			}
			continue
		}
		if len(out) >= limit {
			break
		}
		vec, err := parseEmbedVec(row.Vector)
		if err != nil {
			return nil, err
		}
		e := repository.NoteEmbedding{NoteID: row.NoteID, Vector: vec}
		if row.Tag.Valid {
			e.Tags = append(e.Tags, row.Tag.String)
		}
		out = append(out, e)
	}
	return out, nil
}
