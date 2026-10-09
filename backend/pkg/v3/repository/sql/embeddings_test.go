package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Tag-suggestion ticket 01: per-note embedding persistence. The
// embeddings table is the KNN corpus — one vector per note, joined
// back to note_tags for the rank step. It is derived data: a note's
// row is written by the embedder (on ingest or on demand) and dies
// with the note (FK cascade, same as note_tags).

func TestEmbeddings_SaveAndReadBack(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, n := range []string{"e1", "e2"} {
		if err := store.Notes().Save(ctx, testNote(n, 100, "go", "nostr")); err != nil {
			t.Fatalf("Save %s: %v", n, err)
		}
	}
	if err := store.Notes().SaveEmbedding(ctx, "e1", []float32{1, 0.5}); err != nil {
		t.Fatalf("SaveEmbedding: %v", err)
	}
	if err := store.Notes().SaveEmbedding(ctx, "e2", []float32{-0.25, 0.75}); err != nil {
		t.Fatalf("SaveEmbedding: %v", err)
	}
	// A second write to the same note replaces (a re-embedded note
	// must not accumulate two vectors).
	if err := store.Notes().SaveEmbedding(ctx, "e1", []float32{9, 9}); err != nil {
		t.Fatalf("SaveEmbedding replace: %v", err)
	}

	rows, err := store.Notes().EmbeddingsForSuggest(ctx, 1 /* kind */, 8)
	if err != nil {
		t.Fatalf("EmbeddingsForSuggest: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	byID := map[string]repository.NoteEmbedding{}
	for _, r := range rows {
		byID[r.NoteID] = r
	}
	if v := byID["e1"]; len(v.Vector) != 2 || v.Vector[0] != 9 || v.Vector[1] != 9 {
		t.Fatalf("e1 vector = %v, want replaced [9 9]", v.Vector)
	}
	if v := byID["e2"]; len(v.Vector) != 2 || v.Vector[0] != -0.25 || v.Vector[1] != 0.75 {
		t.Fatalf("e2 vector = %v, want [-0.25 0.75]", v.Vector)
	}
	if tags := byID["e1"].Tags; len(tags) != 2 || tags[0] != "go" || tags[1] != "nostr" {
		t.Fatalf("e1 tags = %v, want [go nostr]", tags)
	}
}

func TestEmbeddings_OnlyCorpusKindsAndNonDiscovery(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// kind 1 (post): in. kind 1111 (comment): out — comments copy
	// their root's tags, so their tags are not evidence of what the
	// author tagged a post-as-a-post. Discovery rows: out, the same
	// exclusion every other corpus read applies.
	note := testNote("p", 100, "go")
	if err := store.Notes().Save(ctx, note); err != nil {
		t.Fatalf("Save: %v", err)
	}
	comment := testNote("c", 101, "go")
	comment.Kind = 1111
	if err := store.Notes().Save(ctx, comment); err != nil {
		t.Fatalf("Save: %v", err)
	}
	stranger := testNote("d", 102, "go")
	if err := store.Notes().SaveDiscoveryNote(ctx, stranger); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}
	for _, id := range []string{"p", "c", "d"} {
		if err := store.Notes().SaveEmbedding(ctx, id, []float32{1}); err != nil {
			t.Fatalf("SaveEmbedding %s: %v", id, err)
		}
	}

	rows, err := store.Notes().EmbeddingsForSuggest(ctx, 1, 8)
	if err != nil {
		t.Fatalf("EmbeddingsForSuggest: %v", err)
	}
	if len(rows) != 1 || rows[0].NoteID != "p" {
		t.Fatalf("rows = %+v, want only p", rows)
	}
}

func TestEmbeddings_LimitIsABound(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		id := string(rune('a' + i))
		if err := store.Notes().Save(ctx, testNote(id, int64(100+i), "go")); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if err := store.Notes().SaveEmbedding(ctx, id, []float32{1}); err != nil {
			t.Fatalf("SaveEmbedding: %v", err)
		}
	}
	rows, err := store.Notes().EmbeddingsForSuggest(ctx, 1, 2)
	if err != nil {
		t.Fatalf("EmbeddingsForSuggest: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
}

func TestEmbeddings_DeleteCascades(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("e1", 100, "go")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Notes().SaveEmbedding(ctx, "e1", []float32{1}); err != nil {
		t.Fatalf("SaveEmbedding: %v", err)
	}
	if err := store.Notes().Delete(ctx, "e1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	rows, err := store.Notes().EmbeddingsForSuggest(ctx, 1, 8)
	if err != nil {
		t.Fatalf("EmbeddingsForSuggest: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %d, want 0 after delete", len(rows))
	}
}

// The corpus read returns one row per (note, tag) and the repo folds
// them back per note; the fold relies on a note's rows being
// contiguous, which the ORDER BY must guarantee by construction —
// two notes saved with the same timestamp would otherwise interleave
// under whatever plan SQLite picks. Same-second notes are the
// ordinary case (a backfilled page lands in one second).
func TestEmbeddings_SameSecondNotesFoldContiguously(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, id := range []string{"x", "y"} {
		if err := store.Notes().Save(ctx, testNote(id, 100, "one", "two")); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
		if err := store.Notes().SaveEmbedding(ctx, id, []float32{1}); err != nil {
			t.Fatalf("SaveEmbedding %s: %v", id, err)
		}
	}
	rows, err := store.Notes().EmbeddingsForSuggest(ctx, 1, 8)
	if err != nil {
		t.Fatalf("EmbeddingsForSuggest: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2 (the fold split a same-second note)", len(rows))
	}
	for _, r := range rows {
		if len(r.Tags) != 2 {
			t.Fatalf("note %s tags = %v, want both folded", r.NoteID, r.Tags)
		}
	}
}

// The on-demand backfill's read (ticket §3's "and on demand"): held
// notes of the corpus kind that have no embedding row yet, newest
// first. Pre-existing corpora — posts stored before the model
// artifact arrived — would otherwise never join the KNN corpus at
// all, which is exactly the users with the most content.
func TestEmbeddings_ListNeedingEmbedding(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	embedded := testNote("has", 200, "go")
	if err := store.Notes().Save(ctx, embedded); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Notes().SaveEmbedding(ctx, "has", []float32{1}); err != nil {
		t.Fatalf("SaveEmbedding: %v", err)
	}
	missingOld := testNote("old", 100, "go")
	missingNew := testNote("new", 300, "go")
	for _, n := range []network.Note{missingOld, missingNew} {
		if err := store.Notes().Save(ctx, n); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	// Out of corpus scope: a comment and a discovery row never show
	// up needing an embedding (they'd never vote in a suggestion).
	comment := testNote("comment", 400, "go")
	comment.Kind = 1111
	if err := store.Notes().Save(ctx, comment); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Notes().SaveDiscoveryNote(ctx, testNote("disc", 400, "go")); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}

	rows, err := store.Notes().NotesNeedingEmbedding(ctx, 1, 8)
	if err != nil {
		t.Fatalf("NotesNeedingEmbedding: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2 (new, old)", len(rows))
	}
	if rows[0].NoteID != "new" || rows[1].NoteID != "old" {
		t.Fatalf("order = %v, want newest first", rows)
	}
	if rows[0].Content != "content of new" {
		t.Fatalf("content = %q, want the note text to embed", rows[0].Content)
	}

	// Limit bounds the batch (the backfill is incremental by design).
	rows, err = store.Notes().NotesNeedingEmbedding(ctx, 1, 1)
	if err != nil {
		t.Fatalf("NotesNeedingEmbedding limit: %v", err)
	}
	if len(rows) != 1 || rows[0].NoteID != "new" {
		t.Fatalf("limit 1 = %v, want just new", rows)
	}
}

func TestEmbeddings_SaveWithoutNoteFails(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	// The FK is the point: an embedding for an absent note is a
	// corrupt corpus, not a silently dangling row.
	if err := store.Notes().SaveEmbedding(ctx, "ghost", []float32{1}); err == nil {
		t.Fatal("SaveEmbedding for absent note should fail")
	}
}
