//go:build !js

package sql_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	_ "github.com/mattn/go-sqlite3"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// Objects feature storage tests (.scratch/objects/spec.md): the
// note_urls junction the Save writes from the note's URL list, the
// two-kind census merge, the object feed slices, and the device-local
// blocked-object verdicts.

func objectsTestNote(t *testing.T, notes repository.NoteRepository, id, content string, urls []string, kind int, at time.Time) network.Note {
	t.Helper()
	evt := nostr.Event{PubKey: "alice", Kind: kind, Content: content, CreatedAt: nostr.Timestamp(at.Unix())}
	for _, link := range urls {
		evt.Tags = append(evt.Tags, nostr.Tag{"r", link})
	}
	note := network.NoteFromEvent(evt)
	note.ID = id
	if err := notes.Save(context.Background(), note); err != nil {
		t.Fatalf("save %s: %v", id, err)
	}
	return note
}

// The census merges both object kinds busiest-first and flags the
// blocked rows; the slice read returns only the carrying notes and
// honors the block verdict with an empty result.
func TestObjects_CensusSliceAndBlocks(t *testing.T) {
	store := openTestStore(t)
	notes := store.Notes()
	ctx := context.Background()

	seeded := objectsTestNote(t, notes, "post-1", "read this https://Example.com:443/A/", []string{"https://example.com/a"}, post1Kind(), nowish())
	objectsTestNote(t, notes, "post-2", "again https://example.com/a and https://other.example/b", []string{"https://example.com/a", "https://other.example/b"}, post1Kind(), nowish())
	_ = seeded

	// A media attachment's evidence: the media module records one row
	// per held event attachment; the census join reads it by kind.
	media, ok := store.Media().(repository.MediaAttributionRepository)
	if !ok {
		t.Fatal("media repo does not implement attachment attribution")
	}
	if err := media.RecordMediaAttachments(ctx, []repository.MediaAttachmentEvidence{{
		ReferenceID: "post-3", SHA256: "abc123", Author: "alice", CreatedAt: nowish().Unix(),
	}}); err != nil {
		t.Fatalf("record attachment evidence: %v", err)
	}
	objectsTestNote(t, notes, "post-3", "look at this", nil, post1Kind(), nowish())

	counts, err := notes.TrendingObjects(ctx, post1Kind(), 0, 20)
	if err != nil {
		t.Fatalf("trending objects: %v", err)
	}
	if len(counts) != 3 {
		t.Fatalf("census = %+v, want three object rows", counts)
	}
	// Busiest first: the URL carried by two posts leads.
	if counts[0].Ref.Kind != "url" || counts[0].Ref.Value != "https://example.com/a" || counts[0].Count != 2 {
		t.Fatalf("census head = %+v, want url https://example.com/a x2", counts[0])
	}
	var hashRow *repository.ObjectCount
	var otherRow *repository.ObjectCount
	for i := range counts {
		switch {
		case counts[i].Ref.Kind == "sha256":
			hashRow = &counts[i]
		case counts[i].Ref.Value == "https://other.example/b":
			otherRow = &counts[i]
		}
	}
	if hashRow == nil || hashRow.Count != 1 {
		t.Fatalf("media census row = %+v, want sha256 abc123 x1", hashRow)
	}
	if otherRow == nil || otherRow.Count != 1 {
		t.Fatalf("second url row = %+v, want x1", otherRow)
	}

	// The link slice returns both carriers, newest first.
	slice, err := notes.ListByObjectObserved(ctx, post1Kind(), repository.ObjectRef{Kind: "url", Value: "https://example.com/a"})
	if err != nil {
		t.Fatalf("object slice: %v", err)
	}
	if len(slice.Notes) != 2 || slice.Notes[0].ID != "post-2" {
		t.Fatalf("url slice = %+v, want post-2 then post-1", slice.Notes)
	}
	// The media slice joins the evidence table.
	hashSlice, err := notes.ListByObjectObserved(ctx, post1Kind(), repository.ObjectRef{Kind: "sha256", Value: "abc123"})
	if err != nil {
		t.Fatalf("hash slice: %v", err)
	}
	if len(hashSlice.Notes) != 1 || hashSlice.Notes[0].ID != "post-3" {
		t.Fatalf("hash slice = %+v, want post-3", hashSlice.Notes)
	}

	// The block verdict flags the census row and empties the slice; no
	// purge — the note stays held and its own reads keep working.
	if err := notes.BlockObject(ctx, repository.ObjectRef{Kind: "url", Value: "https://example.com/a"}); err != nil {
		t.Fatalf("block object: %v", err)
	}
	blocked, err := notes.ListBlockedObjects(ctx)
	if err != nil || len(blocked) != 1 || blocked[0].Ref.Value != "https://example.com/a" {
		t.Fatalf("blocked list = %+v err %v, want the one verdict", blocked, err)
	}
	counts, err = notes.TrendingObjects(ctx, post1Kind(), 0, 20)
	if err != nil {
		t.Fatalf("trending objects after block: %v", err)
	}
	for _, row := range counts {
		if row.Ref.Value == "https://example.com/a" && !row.Blocked {
			t.Fatalf("census row for blocked url not flagged: %+v", row)
		}
	}
	if _, err := notes.Get(ctx, "post-1"); err != nil {
		t.Fatalf("blocked object purged its post: %v", err)
	}
	slice, err = notes.ListByObjectObserved(ctx, post1Kind(), repository.ObjectRef{Kind: "url", Value: "https://example.com/a"})
	if err != nil {
		t.Fatalf("object slice after block: %v", err)
	}
	if len(slice.Notes) != 0 {
		t.Fatalf("blocked object's slice = %+v, want empty", slice.Notes)
	}
	if err := notes.UnblockObject(ctx, repository.ObjectRef{Kind: "url", Value: "https://example.com/a"}); err != nil {
		t.Fatalf("unblock object: %v", err)
	}
	slice, err = notes.ListByObjectObserved(ctx, post1Kind(), repository.ObjectRef{Kind: "url", Value: "https://example.com/a"})
	if err != nil || len(slice.Notes) != 2 {
		t.Fatalf("slice after unblock = %+v err %v, want two rows again", slice.Notes, err)
	}

	// Junk refs are refused at the write, not stored as ghosts.
	junkErr := notes.BlockObject(ctx, repository.ObjectRef{Kind: "tag", Value: "x"})
	if junkErr == nil || !strings.Contains(junkErr.Error(), "kind must be url or sha256") {
		t.Fatalf("block object with junk kind = %v, want validation error", junkErr)
	}
}

// Orphan evidence — a media row whose wrapping note is gone — drops out
// of both the census and the slice on the join.
func TestObjects_OrphanEvidenceIsInvisible(t *testing.T) {
	store := openTestStore(t)
	notes := store.Notes()
	media, ok := store.Media().(repository.MediaAttributionRepository)
	if !ok {
		t.Fatal("media repo does not implement attachment attribution")
	}
	ctx := context.Background()
	if err := media.RecordMediaAttachments(ctx, []repository.MediaAttachmentEvidence{{
		ReferenceID: "ghost-post", SHA256: "deadbeef", Author: "alice", CreatedAt: nowish().Unix(),
	}}); err != nil {
		t.Fatalf("record attachment evidence: %v", err)
	}
	counts, err := notes.TrendingObjects(ctx, post1Kind(), 0, 20)
	if err != nil {
		t.Fatalf("trending objects: %v", err)
	}
	for _, row := range counts {
		if row.Ref.Value == "deadbeef" {
			t.Fatalf("orphan evidence counted: %+v", row)
		}
	}
	slice, err := notes.ListByObjectObserved(ctx, post1Kind(), repository.ObjectRef{Kind: "sha256", Value: "deadbeef"})
	if err != nil {
		t.Fatalf("hash slice: %v", err)
	}
	if len(slice.Notes) != 0 {
		t.Fatalf("orphan slice = %+v, want empty", slice.Notes)
	}
}

func post1Kind() int { return 1 }

func nowish() time.Time { return time.Now().Add(-time.Minute) }

// URL search (grilling Q7): the fragment matches anywhere in the
// normalized URL, escaped against LIKE metacharacters, and a post
// carrying several matching links appears once.
func TestObjects_SearchPostsByURL(t *testing.T) {
	store := openTestStore(t)
	notes := store.Notes()
	ctx := context.Background()

	objectsTestNote(t, notes, "post-1", "one", []string{"https://example.com/a/b?x=1"}, post1Kind(), nowish())
	objectsTestNote(t, notes, "post-2", "two", []string{"https://example.com/a/c"}, post1Kind(), nowish())
	objectsTestNote(t, notes, "post-3", "three", []string{"https://other.example/d"}, post1Kind(), nowish())

	host, err := notes.SearchPostsByURL(ctx, "example.com", 10)
	if err != nil {
		t.Fatalf("host search: %v", err)
	}
	if len(host) != 2 {
		t.Fatalf("host search = %d rows, want the two example.com posts", len(host))
	}
	path, err := notes.SearchPostsByURL(ctx, "a/b", 10)
	if err != nil {
		t.Fatalf("path search: %v", err)
	}
	if len(path) != 1 || path[0].ID != "post-1" {
		t.Fatalf("path search = %+v, want post-1", path)
	}
	// A LIKE-metacharacter fragment matches literally, never as a
	// pattern: "b?x" is a substring, "?" is not a wildcard here.
	literal, err := notes.SearchPostsByURL(ctx, "b?x", 10)
	if err != nil {
		t.Fatalf("literal search: %v", err)
	}
	if len(literal) != 1 || literal[0].ID != "post-1" {
		t.Fatalf("literal search = %+v, want post-1 only", literal)
	}
	// Empty fragment: no results, not everything.
	empty, err := notes.SearchPostsByURL(ctx, "   ", 10)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty fragment = %+v err %v, want nothing", empty, err)
	}
}

// The interests table rebuild (grilling Q6): a store created before
// the objects feature carried a CHECK restricting kinds to
// exact-tag/person; the migration widens it without losing a single
// subscribed row, and object subscriptions then write.
func TestObjects_InterestKindsMigration(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	retention := store.Retention()
	if err := retention.ReplaceExactTagInterests(ctx, []string{"music", "go"}, 1000); err != nil {
		t.Fatalf("seed tag interests: %v", err)
	}
	if err := retention.ReplaceObjectInterests(ctx, []repository.ObjectRef{
		{Kind: "url", Value: "https://example.com/a"},
		{Kind: "sha256", Value: "beef"},
	}, 1001); err != nil {
		t.Fatalf("object interests refused: %v", err)
	}
	rows, err := retention.ListActiveInterests(ctx)
	if err != nil {
		t.Fatalf("list interests: %v", err)
	}
	subscribedTags := map[string]bool{}
	subscribedObjects := map[string]bool{}
	for _, row := range rows {
		if !row.Subscribed {
			continue
		}
		switch row.Kind {
		case "exact-tag":
			subscribedTags[row.Value] = true
		case "url", "sha256":
			subscribedObjects[row.Kind+":"+row.Value] = true
		}
	}
	if !subscribedTags["music"] || !subscribedTags["go"] {
		t.Fatalf("the rebuild lost subscribed tags: %v", subscribedTags)
	}
	if !subscribedObjects["url:https://example.com/a"] || !subscribedObjects["sha256:beef"] {
		t.Fatalf("object subscriptions not readable: %v", subscribedObjects)
	}
}

// The rebuild's real subject: a store written by a build PREDATING the
// objects feature — the old CHECK constraint, real subscribed rows —
// opens, keeps every row, and then accepts object subscriptions.
func TestObjects_InterestKindsMigrationFromOldShape(t *testing.T) {
	// A file-backed fixture: the raw open and the store's own open must
	// see the same database, and ":memory:" is per-connection here by
	// design (store.go's one-connection rule).
	dir := t.TempDir()
	dsn := dir + "/interests.db"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatalf("open raw db: %v", err)
	}
	oldSchema := `CREATE TABLE retention_active_interests (
scope TEXT PRIMARY KEY,
kind TEXT NOT NULL CHECK(kind IN ('exact-tag', 'person')),
value TEXT NOT NULL,
subscribed INTEGER NOT NULL DEFAULT 1,
updated_at INTEGER NOT NULL,
last_activity INTEGER NOT NULL
);`
	if _, err := db.Exec(oldSchema); err != nil {
		t.Fatalf("create old-shape table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO retention_active_interests
(scope, kind, value, subscribed, updated_at, last_activity)
VALUES ('exact-tag:music', 'exact-tag', 'music', 1, 10, 10)`); err != nil {
		t.Fatalf("seed old row: %v", err)
	}
	db.Close()

	store, err := sqlstore.NewStore(dsn)
	if err != nil {
		t.Fatalf("open store over old shape: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()
	retention := store.Retention()
	if err := retention.ReplaceObjectInterests(ctx, []repository.ObjectRef{
		{Kind: "url", Value: "https://example.com/a"},
	}, 2000); err != nil {
		t.Fatalf("object subscription refused after migration: %v", err)
	}
	rows, err := retention.ListActiveInterests(ctx)
	if err != nil {
		t.Fatalf("list interests: %v", err)
	}
	keptMusic := false
	gotObject := false
	for _, row := range rows {
		if row.Kind == "exact-tag" && row.Value == "music" && row.Subscribed {
			keptMusic = true
		}
		if row.Kind == "url" && row.Value == "https://example.com/a" && row.Subscribed {
			gotObject = true
		}
	}
	if !keptMusic {
		t.Fatal("the migration lost the pre-existing subscribed tag")
	}
	if !gotObject {
		t.Fatal("the migrated store refused the object subscription")
	}
}
