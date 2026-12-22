//go:build !js

package sql_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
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

func TestFTS_PostGeohashIsSearchable(t *testing.T) {
	ctx := context.Background()
	store, err := sqlstore.NewStore(filepath.Join(t.TempDir(), "geohash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	located := nostr.Event{
		ID: "located", PubKey: "author", Kind: 1, CreatedAt: 100,
		Content: "Repair cafe this weekend",
		Tags:    nostr.Tags{{"t", "repair"}, {"g", "u2fkb"}},
	}
	if err := store.Notes().Save(ctx, network.NoteFromEvent(located)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, ftsNote("unlocated", 1, "Other plans")); err != nil {
		t.Fatal(err)
	}
	got, err := store.Notes().SearchPosts(ctx, "u2fkb", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "located" || got[0].Geohash != "u2fkb" {
		t.Fatalf("geohash search = %+v, want only located with its structured geohash", got)
	}
}

func TestFTS_CalendarTitlesAndRepostTargetsAreSearchable(t *testing.T) {
	ctx := context.Background()
	store, err := sqlstore.NewStore(filepath.Join(t.TempDir(), "content.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	calendar := nostr.Event{
		ID: "calendar-target", PubKey: "organizer", Kind: network.KindCalendarEvent,
		Content: "Discuss relay gardening", CreatedAt: 100,
		Tags: nostr.Tags{{"d", "garden"}, {"title", "Relay Meetup"}, {"location", "Prague"}},
	}
	calendarRaw, _ := json.Marshal(calendar)
	if err := store.Notes().Save(ctx, network.NoteFromEvent(calendar)); err != nil {
		t.Fatal(err)
	}
	boost := nostr.Event{
		ID: "calendar-boost", PubKey: "reposter", Kind: network.KindGenericRepost,
		Content: string(calendarRaw), CreatedAt: 200,
	}
	if err := store.Notes().Save(ctx, network.NoteFromEvent(boost)); err != nil {
		t.Fatal(err)
	}
	post := nostr.Event{ID: "post-target", PubKey: "author", Kind: 1, Content: "target-only-phrase", CreatedAt: 100}
	postRaw, _ := json.Marshal(post)
	postBoost := nostr.Event{ID: "post-boost", PubKey: "reposter", Kind: network.KindRepost, Content: string(postRaw), CreatedAt: 200}
	if err := store.Notes().Save(ctx, network.NoteFromEvent(postBoost)); err != nil {
		t.Fatal(err)
	}
	bad := ftsNote("bad-wrapper", network.KindRepost, "not-json")
	bad.Raw = []byte("not-json")
	if err := store.Notes().Save(ctx, bad); err != nil {
		t.Fatalf("malformed wrapper must not fail the note save: %v", err)
	}

	for _, query := range []string{"Relay Meetup", "Prague", "gardening"} {
		got, err := store.Notes().SearchPosts(ctx, query, 10)
		if err != nil {
			t.Fatal(err)
		}
		kinds := map[int]bool{}
		for _, note := range got {
			kinds[note.Kind] = true
		}
		if len(got) != 2 || !kinds[network.KindCalendarEvent] || !kinds[network.KindGenericRepost] {
			t.Fatalf("%q results = %+v, want calendar and its boost", query, got)
		}
	}
	got, err := store.Notes().SearchPosts(ctx, "target-only-phrase", 10)
	if err != nil || len(got) != 1 || got[0].ID != "post-boost" {
		t.Fatalf("embedded kind-6 target = %+v, %v", got, err)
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
}
