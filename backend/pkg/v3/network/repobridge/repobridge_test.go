package repobridge_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// fakeNoteGetErr embeds a nil repository.NoteRepository and overrides only
// Get, so it can inject an arbitrary storage error without a full fake
// implementation of every other method.
type fakeNoteGetErr struct {
	repository.NoteRepository
	err error
}

func (f fakeNoteGetErr) Get(context.Context, string) (network.Note, error) {
	return network.Note{}, f.err
}

// fakeStoreNotesErr embeds a real repository.Store (promoting
// everything else unchanged) and overrides only Notes(), so Get's control
// flow can be tested while notes lookups fail.
type fakeStoreNotesErr struct {
	repository.Store
	notes repository.NoteRepository
}

func (f fakeStoreNotesErr) Notes() repository.NoteRepository { return f.notes }

func openTestStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestSource_GetFindsANoteByID(t *testing.T) {
	store := openTestStore(t)
	note := network.Note{
		ID: "n1", Content: "hi", Timestamp: time.Unix(100, 0).UTC(),
		Author: social.Contact{Node: social.NewNode("author-1", "")}, Kind: 1, Raw: []byte(`{"id":"n1"}`),
	}
	if err := store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("Save: %v", err)
	}

	src := repobridge.New(store)
	got, ok := src.Get("n1")
	if !ok || got.ID != "n1" || string(got.Raw) != `{"id":"n1"}` {
		t.Fatalf("Get(n1) = %+v, ok=%v, want the saved note with its Raw bytes", got, ok)
	}
	if !src.Has("n1") {
		t.Fatal("Has(n1) = false, want true")
	}
}


func TestSource_GetOnUnknownIDReturnsFalse(t *testing.T) {
	store := openTestStore(t)
	src := repobridge.New(store)
	if _, ok := src.Get("nobody"); ok {
		t.Fatal("Get(nobody) ok = true, want false")
	}
	if src.Has("nobody") {
		t.Fatal("Has(nobody) = true, want false")
	}
}



func TestSource_SatisfiesContentSource(t *testing.T) {
	store := openTestStore(t)
	var _ network.ContentSource = repobridge.New(store)
}
