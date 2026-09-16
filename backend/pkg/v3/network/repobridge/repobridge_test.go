package repobridge_test

import (
	"context"
	"errors"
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

// fakeStoreNotesErr embeds a real repository.Store (promoting Wiki() and
// everything else unchanged) and overrides only Notes(), so Get's control
// flow can be tested against a real wiki revision while notes lookups
// fail.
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

func TestSource_GetFindsAWikiRevisionByID(t *testing.T) {
	store := openTestStore(t)
	rev := repository.WikiRevision{
		ID: "r1", DTag: "golang-basics", Title: "Golang Basics", Content: "hi",
		AuthorPubkey: "author-1", CreatedAt: 100, RawEvent: []byte(`{"id":"r1"}`),
	}
	if err := store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	src := repobridge.New(store)
	got, ok := src.Get("r1")
	if !ok || got.ID != "r1" || string(got.Raw) != `{"id":"r1"}` {
		t.Fatalf("Get(r1) = %+v, ok=%v, want the saved wiki revision with its Raw bytes", got, ok)
	}
	if got.Author.Node.Pubkey != "author-1" {
		t.Fatalf("Get(r1).Author = %+v, want pubkey author-1", got.Author)
	}
	if !src.Has("r1") {
		t.Fatal("Has(r1) = false, want true")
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

func TestSource_SnapshotReturnsEveryNoteButNotWikiRevisions(t *testing.T) {
	store := openTestStore(t)
	note := network.Note{
		ID: "n1", Content: "hi", Timestamp: time.Unix(100, 0).UTC(),
		Author: social.Contact{Node: social.NewNode("author-1", "")}, Kind: 1,
	}
	if err := store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("Save (note): %v", err)
	}
	rev := repository.WikiRevision{ID: "r1", DTag: "d", Title: "t", Content: "c", AuthorPubkey: "author-1", CreatedAt: 100}
	if err := store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	src := repobridge.New(store)
	got := src.Snapshot()
	if len(got) != 1 || got[0].ID != "n1" {
		t.Fatalf("Snapshot() = %+v, want exactly the one note (wiki revisions have no enumerable list)", got)
	}
}

func TestSource_GetDoesNotFallBackToWikiOnARealNotesError(t *testing.T) {
	store := openTestStore(t)
	// A wiki revision exists under the same id a notes lookup will fail
	// for, so the old fall-through-on-any-error behavior would have
	// spuriously "found" it instead of surfacing (as best it can) that
	// notes lookup genuinely failed.
	rev := repository.WikiRevision{ID: "shared-id", DTag: "d", Title: "t", Content: "c", AuthorPubkey: "author-1", CreatedAt: 100}
	if err := store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	sentinel := errors.New("disk on fire")
	fake := fakeStoreNotesErr{Store: store, notes: fakeNoteGetErr{err: sentinel}}
	src := repobridge.New(fake)

	if _, ok := src.Get("shared-id"); ok {
		t.Fatal("Get(shared-id) ok = true, want false — a real Notes() error must not fall back to Wiki()")
	}
}

func TestSource_SatisfiesContentSource(t *testing.T) {
	store := openTestStore(t)
	var _ network.ContentSource = repobridge.New(store)
}
