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

func TestNotes_SaveThenGetRoundTripsRaw(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	note := testNote("n1", 100)
	note.Raw = []byte(`{"id":"n1"}`)
	if err := store.Notes().Save(ctx, note); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(got.Raw) != `{"id":"n1"}` {
		t.Fatalf("Get.Raw = %q, want the saved bytes", got.Raw)
	}
}

func TestNotes_GetOnANoteSavedBeforeRawExistedLeavesItNil(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("n1", 100)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Raw != nil {
		t.Fatalf("Get.Raw = %v, want nil", got.Raw)
	}
}

// A post saved with imeta-carrying Raw (the only place Media lives on
// the wire) must come back out with Media populated — otherwise a
// media-carrying post would lose its attachments every time it round-
// trips through the feed.
func TestNotes_SaveThenGetRoundTripsMediaDerivedFromRaw(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	note := testNote("n1", 100)
	note.Raw = []byte(`{"id":"n1","pubkey":"author-n1","kind":1,"created_at":100,"tags":[["imeta","url https://x/a.jpg","m image/jpeg","cid bafycid","fallback ygg://x/a.jpg","dim 800x600"]],"content":"n1","sig":""}`)
	if err := store.Notes().Save(ctx, note); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.Media) != 1 {
		t.Fatalf("Get.Media len = %d, want 1", len(got.Media))
	}
	m := got.Media[0]
	if m.URL != "https://x/a.jpg" || m.MIMEType != "image/jpeg" ||
		m.CID != "bafycid" || m.FallbackURL != "ygg://x/a.jpg" ||
		m.Width != 800 || m.Height != 600 {
		t.Errorf("Media[0] = %+v, want full imeta round trip", m)
	}
}

// A note saved before RawEvent existed (ticket 13's comment on the
// column) or authored locally before signing has no wire bytes, so
// Media stays empty — this is the no-op branch of noteFromRow.
func TestNotes_GetOnANoteWithoutRawHasNoMedia(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("n1", 100)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.Media) != 0 {
		t.Errorf("Get.Media = %v, want empty", got.Media)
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

	got, err := store.Notes().ListByTag(ctx, "golang", 1)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListByTag(golang) returned %d notes, want 2", len(got))
	}
	if got[0].ID != "new" || got[1].ID != "old" {
		t.Fatalf("ListByTag(golang) order = [%s %s], want [new old] (most recent first)", got[0].ID, got[1].ID)
	}

	rustOnly, err := store.Notes().ListByTag(ctx, "rust", 1)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(rustOnly) != 1 || rustOnly[0].ID != "unrelated" {
		t.Fatalf("ListByTag(rust) = %+v, want exactly [unrelated]", rustOnly)
	}
}

func TestNotes_ListByTagOnUnknownTagReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Notes().ListByTag(context.Background(), "never-used", 1)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListByTag(never-used) = %+v, want empty", got)
	}
}

func TestNotes_ListByTagIsScopedToKindEvenWhenAnotherKindSharesTheTag(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	post := testNote("post", 100, "golang")
	if err := store.Notes().Save(ctx, post); err != nil {
		t.Fatalf("Save (post): %v", err)
	}
	comment := testNote("comment", 200, "golang")
	comment.Kind = 1111
	comment.ReplyTo = &network.NoteRef{ID: "post", Root: "post", Author: "author-post"}
	if err := store.Notes().Save(ctx, comment); err != nil {
		t.Fatalf("Save (comment): %v", err)
	}

	got, err := store.Notes().ListByTag(ctx, "golang", 1)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 1 || got[0].ID != "post" {
		t.Fatalf("ListByTag(golang, kind=1) = %+v, want only the post, not the comment sharing its tag", got)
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
	byTag, err := store.Notes().ListByTag(ctx, "golang", 1)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(byTag) != 0 {
		t.Fatalf("ListByTag(golang) after delete = %+v, want empty (tags must be cleaned up too)", byTag)
	}
}

func TestNotes_SaveThenGetRoundTripsReplyTo(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	root := testNote("root", 100)
	if err := store.Notes().Save(ctx, root); err != nil {
		t.Fatalf("Save (root): %v", err)
	}
	reply := testNote("reply", 200)
	reply.ReplyTo = &network.NoteRef{ID: "root", Root: "root", Author: "author-root"}
	if err := store.Notes().Save(ctx, reply); err != nil {
		t.Fatalf("Save (reply): %v", err)
	}

	got, err := store.Notes().Get(ctx, "reply")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ReplyTo == nil || got.ReplyTo.ID != "root" || got.ReplyTo.Root != "root" || got.ReplyTo.Author != "author-root" {
		t.Fatalf("Get.ReplyTo = %+v, want {ID:root Root:root Author:author-root}", got.ReplyTo)
	}
}

func TestNotes_GetOnANonReplyLeavesReplyToNil(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("n1", 100)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Notes().Get(ctx, "n1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ReplyTo != nil {
		t.Fatalf("Get.ReplyTo = %+v, want nil for a note that isn't a reply", got.ReplyTo)
	}
}

func TestNotes_ListByRootReturnsTheWholeThreadOldestFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	root := testNote("root", 100)
	if err := store.Notes().Save(ctx, root); err != nil {
		t.Fatalf("Save (root): %v", err)
	}
	topLevel := testNote("c1", 200)
	topLevel.ReplyTo = &network.NoteRef{ID: "root", Root: "root", Author: "author-root"}
	if err := store.Notes().Save(ctx, topLevel); err != nil {
		t.Fatalf("Save (c1): %v", err)
	}
	nested := testNote("c2", 150) // created before c1 despite being a reply to it
	nested.ReplyTo = &network.NoteRef{ID: "c1", Root: "root", Author: "author-c1"}
	if err := store.Notes().Save(ctx, nested); err != nil {
		t.Fatalf("Save (c2): %v", err)
	}
	unrelated := testNote("other-root", 50)
	if err := store.Notes().Save(ctx, unrelated); err != nil {
		t.Fatalf("Save (unrelated): %v", err)
	}

	got, err := store.Notes().ListByRoot(ctx, "root")
	if err != nil {
		t.Fatalf("ListByRoot: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListByRoot(root) returned %d notes, want 2 (the root itself is not included)", len(got))
	}
	if got[0].ID != "c2" || got[1].ID != "c1" {
		t.Fatalf("ListByRoot(root) order = [%s %s], want [c2 c1] (oldest first, by timestamp not by nesting)", got[0].ID, got[1].ID)
	}
}

func TestNotes_ListByRootOnUnknownRootReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Notes().ListByRoot(context.Background(), "nobody")
	if err != nil {
		t.Fatalf("ListByRoot: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListByRoot(nobody) = %+v, want empty", got)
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

// ─── moderation labels (ticket 14) ────────────────────────────────────────────

// TestNotes_LabelLatestPerLabelerWins proves the relabel rule: a newer
// label replaces an older one, and a stale replay of the older one
// cannot flip it back. One row per (post, labeler), either direction.
func TestNotes_LabelLatestPerLabelerWins(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Bob flags as ugc/spam at t=1, then relabels annotation/cw-violence
	// at t=2: the later label wins.
	for _, l := range []repository.PostLabel{
		{PostID: "p1", LabelerPubkey: "bob", Namespace: "ugc", Value: "spam", CreatedAt: 100},
		{PostID: "p1", LabelerPubkey: "bob", Namespace: "annotation", Value: "cw-violence", Reason: "author missed it", CreatedAt: 200},
	} {
		if err := store.Notes().SaveLabel(ctx, l); err != nil {
			t.Fatalf("SaveLabel: %v", err)
		}
	}
	// A stale replay of bob's older label must not flip it back.
	if err := store.Notes().SaveLabel(ctx, repository.PostLabel{
		PostID: "p1", LabelerPubkey: "bob", Namespace: "ugc", Value: "spam", CreatedAt: 50,
	}); err != nil {
		t.Fatalf("SaveLabel (stale): %v", err)
	}

	labels, err := store.Notes().ListLabels(ctx, "p1")
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 1 {
		t.Fatalf("labels = %d, want 1 (bob's latest)", len(labels))
	}
	want := repository.PostLabel{PostID: "p1", LabelerPubkey: "bob", Namespace: "annotation", Value: "cw-violence", Reason: "author missed it", CreatedAt: 200}
	if labels[0] != want {
		t.Fatalf("label = %+v, want %+v", labels[0], want)
	}
}

// TestNotes_LabelsListPerPost proves the post-scoped read behind the
// postLabels surface: every labeler's current label on one post, oldest
// first.
func TestNotes_LabelsListPerPost(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, l := range []repository.PostLabel{
		{PostID: "p1", LabelerPubkey: "bob", Namespace: "ugc", Value: "spam", CreatedAt: 100},
		{PostID: "p2", LabelerPubkey: "bob", Namespace: "appreciation", Value: "well-sourced", CreatedAt: 200},
		{PostID: "p1", LabelerPubkey: "carol", Namespace: "annotation", Value: "outdated", CreatedAt: 300},
	} {
		if err := store.Notes().SaveLabel(ctx, l); err != nil {
			t.Fatalf("SaveLabel: %v", err)
		}
	}

	mine, err := store.Notes().ListLabels(ctx, "p1")
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(mine) != 2 || mine[0].LabelerPubkey != "bob" || mine[1].LabelerPubkey != "carol" {
		t.Fatalf("p1 labels = %+v, want bob's and carol's oldest first", mine)
	}
}

// TestNotes_LabelOpenVocabulary proves the open-vocabulary rule at the
// storage boundary: an unknown value under a known namespace is stored
// and returned verbatim, not rejected.
func TestNotes_LabelOpenVocabulary(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.Notes().SaveLabel(ctx, repository.PostLabel{
		PostID: "p1", LabelerPubkey: "bob", Namespace: "annotation", Value: "cw-self-harm", CreatedAt: 100,
	})
	if err != nil {
		t.Fatalf("SaveLabel with a novel value: %v", err)
	}
	labels, err := store.Notes().ListLabels(ctx, "p1")
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 1 || labels[0].Value != "cw-self-harm" {
		t.Fatalf("labels = %+v, want the novel value stored verbatim", labels)
	}

	// An unknown namespace, by contrast, is a constraint violation - the
	// three namespaces are the mechanism-level severity (ADR 0022 as
	// amended), not an open set.
	if err := store.Notes().SaveLabel(ctx, repository.PostLabel{
		PostID: "p1", LabelerPubkey: "carol", Namespace: "nsfw", Value: "x", CreatedAt: 100,
	}); err == nil {
		t.Fatal("SaveLabel with an unknown namespace should fail the CHECK constraint")
	}
}
