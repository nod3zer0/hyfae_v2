//go:build !js

package sql_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func ftsNote(id string, kind int, content string) network.Note {
	return network.Note{
		ID: id, Kind: kind, Content: content,
		Author:    social.Contact{Node: social.NewNode("author-"+id, "")},
		Timestamp: time.Unix(100, 0).UTC(),
	}
}

func TestFTS_PostInsertUpdateDeleteAndRanking(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "posts.db")
	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	for _, note := range []network.Note{
		ftsNote("focused", 1, "needle needle"),
		ftsNote("diluted", 1, "needle plus a great many unrelated words which make this result less relevant"),
		ftsNote("comment", 1111, "needle needle needle"),
		ftsNote("other", 1, "unrelated"),
	} {
		if err := store.Notes().Save(ctx, note); err != nil {
			t.Fatalf("Save(%s): %v", note.ID, err)
		}
	}

	ranked, err := store.Notes().SearchPosts(ctx, "needle", 10)
	if err != nil {
		t.Fatalf("SearchPosts: %v", err)
	}
	if len(ranked) != 2 || ranked[0].ID != "focused" || ranked[1].ID != "diluted" {
		t.Fatalf("ranked ids = %+v, want focused then diluted; comments excluded", ranked)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Bypass every repository write method. Only the SQL triggers installed at
	// migration time can keep the index correct across these changes.
	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := raw.Exec(`UPDATE notes SET content = 'changed phrase' WHERE id = 'focused'`); err != nil {
		t.Fatalf("direct UPDATE: %v", err)
	}
	if _, err := raw.Exec(`UPDATE notes SET kind = 1, content = 'converted spore' WHERE id = 'comment'`); err != nil {
		t.Fatalf("direct kind UPDATE: %v", err)
	}
	if _, err := raw.Exec(`DELETE FROM notes WHERE id = 'diluted'`); err != nil {
		t.Fatalf("direct DELETE: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("raw.Close: %v", err)
	}

	store, err = sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore after direct writes: %v", err)
	}
	defer store.Close()
	got, err := store.Notes().SearchPosts(ctx, "needle", 10)
	if err != nil {
		t.Fatalf("SearchPosts after update/delete: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("stale results after trigger-maintained update/delete: %+v", got)
	}
	got, err = store.Notes().SearchPosts(ctx, "phrase changed", 10)
	if err != nil {
		t.Fatalf("SearchPosts with reversed terms: %v", err)
	}
	if len(got) != 1 || got[0].ID != "focused" {
		t.Fatalf("updated post = %+v, want only focused for terms in any order", got)
	}
	if got, err = store.Notes().SearchPosts(ctx, `" OR`, 10); err != nil || len(got) != 0 {
		t.Fatalf("literal FTS metacharacters = %+v, %v; want no rows and no syntax error", got, err)
	}
}

func TestFTS_WikiInsertUpdateDeleteAndNewestRevision(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "wiki.db")
	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	old := repository.WikiRevision{
		ID: "old", DTag: "article", Title: "ordinary", Content: "mycology",
		AuthorPubkey: "alice", CreatedAt: 100,
	}
	other := repository.WikiRevision{
		ID: "other", DTag: "other", Title: "mycology", Content: "other",
		AuthorPubkey: "bob", CreatedAt: 100,
	}
	for _, rev := range []repository.WikiRevision{old, other} {
		if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("SaveRevision(%s): %v", rev.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := raw.Exec(`UPDATE wiki_revisions SET title = 'renamed', content = 'lichen' WHERE id = 'old'`); err != nil {
		t.Fatalf("direct UPDATE: %v", err)
	}
	if _, err := raw.Exec(`DELETE FROM wiki_revisions WHERE id = 'other'`); err != nil {
		t.Fatalf("direct DELETE: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("raw.Close: %v", err)
	}

	store, err = sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore after direct writes: %v", err)
	}
	defer store.Close()
	got, err := store.Wiki().Search(ctx, "mycology", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("stale wiki results = %+v, %v; want none", got, err)
	}
	got, err = store.Wiki().Search(ctx, "lichen renamed", 10)
	if err != nil || len(got) != 1 || got[0].ID != "old" {
		t.Fatalf("updated wiki result = %+v, %v; want old", got, err)
	}
	newer := old
	newer.ID = "new"
	newer.Title = "lichen updated"
	newer.Content = "mycology returns"
	newer.CreatedAt = 200
	if err := store.Wiki().SaveRevision(ctx, newer); err != nil {
		t.Fatalf("SaveRevision(new): %v", err)
	}
	got, err = store.Wiki().Search(ctx, "lichen mycology", 10)
	if err != nil || len(got) != 1 || got[0].ID != "new" {
		t.Fatalf("new revision result = %+v, %v; want newest matching revision only", got, err)
	}
}

func TestFTS_NewStoreBackfillsPreExistingContent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	_, err = raw.Exec(`
CREATE TABLE notes (
    id TEXT PRIMARY KEY,
    content TEXT NOT NULL,
    timestamp INTEGER NOT NULL,
    author_pubkey TEXT NOT NULL,
    kind INTEGER NOT NULL DEFAULT 0
);
INSERT INTO notes VALUES ('legacy-post', 'ancient spores', 100, 'alice', 1);
INSERT INTO notes VALUES ('legacy-comment', 'ancient spores', 101, 'alice', 1111);
CREATE TABLE wiki_revisions (
    id TEXT PRIMARY KEY,
    d_tag TEXT NOT NULL,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    author_pubkey TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    fork_of TEXT
);
INSERT INTO wiki_revisions VALUES ('legacy-rev', 'article', 'ancient lichens', 'body', 'alice', 100, NULL);
`)
	if err != nil {
		t.Fatalf("create legacy database: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("raw.Close: %v", err)
	}

	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatalf("NewStore migration: %v", err)
	}
	defer store.Close()
	posts, err := store.Notes().SearchPosts(ctx, "spores", 10)
	if err != nil || len(posts) != 1 || posts[0].ID != "legacy-post" {
		t.Fatalf("backfilled posts = %+v, %v; want the post but not its comment", posts, err)
	}
	revisions, err := store.Wiki().Search(ctx, "lichens", 10)
	if err != nil || len(revisions) != 1 || revisions[0].ID != "legacy-rev" {
		t.Fatalf("backfilled revisions = %+v, %v; want legacy-rev", revisions, err)
	}
}
