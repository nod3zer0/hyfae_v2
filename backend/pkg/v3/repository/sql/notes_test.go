package sql_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func testNote(id string, ts int64, tags ...string) network.Note {
	return network.Note{
		ID:        id,
		Content:   "content of " + id,
		Timestamp: time.Unix(ts, 0).UTC(),
		Author:    social.Contact{Node: social.NewNode("author-"+id, "")},
		Kind:      1,
		Tags:      tags,
	}
}

func TestNotes_SaveThenGetRoundTripsTags(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	note := testNote("n1", 100, "golang", "nostr")
	if err := store.Notes().Save(ctx, note); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != note.ID || got.Content != note.Content {
		t.Fatalf("Get = %+v, want %+v", got, note)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "golang" || got.Tags[1] != "nostr" {
		t.Fatalf("Get tags = %v, want [golang nostr]", got.Tags)
	}
}

func TestNotes_GetOnAbsentNoteReturnsErrNotFound(t *testing.T) {
	store := openTestStore(t)
	_, err := store.Notes().Get(context.Background(), "nobody")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("error = %v, want repository.ErrNotFound", err)
	}
}

func TestNotes_SaveReplacesTheTagSetRatherThanAccumulating(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("n1", 100, "golang", "nostr")); err != nil {
		t.Fatalf("Save (initial): %v", err)
	}
	if err := store.Notes().Save(ctx, testNote("n1", 200, "rust")); err != nil {
		t.Fatalf("Save (update): %v", err)
	}

	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "rust" {
		t.Fatalf("Get tags = %v, want exactly [rust] — old tags must not survive an update", got.Tags)
	}
}

func TestNotes_ListByTagReturnsMatchingNotesMostRecentFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("old", 100, "golang")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Notes().Save(ctx, testNote("new", 300, "golang", "nostr")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Notes().Save(ctx, testNote("unrelated", 200, "rust")); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Notes().ListByTag(ctx, "golang")
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListByTag(golang) returned %d notes, want 2", len(got))
	}
	if got[0].ID != "new" || got[1].ID != "old" {
		t.Fatalf("ListByTag(golang) order = [%s %s], want [new old] (most recent first)", got[0].ID, got[1].ID)
	}

	rustOnly, err := store.Notes().ListByTag(ctx, "rust")
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(rustOnly) != 1 || rustOnly[0].ID != "unrelated" {
		t.Fatalf("ListByTag(rust) = %+v, want exactly [unrelated]", rustOnly)
	}
}

func TestNotes_ListByTagOnUnknownTagReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Notes().ListByTag(context.Background(), "never-used")
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListByTag(never-used) = %+v, want empty", got)
	}
}

func TestNotes_DeleteRemovesTheNoteAndItsTags(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("n1", 100, "golang")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Notes().Delete(ctx, "n1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := store.Notes().Get(ctx, "n1")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get after delete: error = %v, want repository.ErrNotFound", err)
	}
	byTag, err := store.Notes().ListByTag(ctx, "golang")
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(byTag) != 0 {
		t.Fatalf("ListByTag(golang) after delete = %+v, want empty (tags must be cleaned up too)", byTag)
	}
}

func TestNotes_ListAndListByAuthorAndListByKindIncludeTags(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("n1", 100, "golang")); err != nil {
		t.Fatalf("Save: %v", err)
	}

	all, err := store.Notes().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 1 || len(all[0].Tags) != 1 || all[0].Tags[0] != "golang" {
		t.Fatalf("List = %+v, want one note tagged [golang]", all)
	}

	byAuthor, err := store.Notes().ListByAuthor(ctx, "author-n1")
	if err != nil {
		t.Fatalf("ListByAuthor: %v", err)
	}
	if len(byAuthor) != 1 || len(byAuthor[0].Tags) != 1 {
		t.Fatalf("ListByAuthor = %+v, want one note with its tag", byAuthor)
	}

	byKind, err := store.Notes().ListByKind(ctx, 1)
	if err != nil {
		t.Fatalf("ListByKind: %v", err)
	}
	if len(byKind) != 1 || len(byKind[0].Tags) != 1 {
		t.Fatalf("ListByKind = %+v, want one note with its tag", byKind)
	}
}

func TestNotes_SaveParticipatesInWithTx(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.WithTx(ctx, func(tx repository.Store) error {
		return tx.Notes().Save(ctx, testNote("n1", 100, "golang"))
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get after commit: %v", err)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "golang" {
		t.Fatalf("Get = %+v, want tag [golang]", got)
	}
}

func TestNotes_WithTxRollsBackTagsToo(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	sentinel := errors.New("boom")

	err := store.WithTx(ctx, func(tx repository.Store) error {
		if err := tx.Notes().Save(ctx, testNote("n1", 100, "golang")); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx error = %v, want sentinel", err)
	}

	_, err = store.Notes().Get(ctx, "n1")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get after rollback: error = %v, want repository.ErrNotFound", err)
	}
}
