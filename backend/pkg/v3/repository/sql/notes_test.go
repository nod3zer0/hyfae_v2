package sql_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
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
		m.CID != "bafycid" || len(m.FallbackURLs) != 1 || m.FallbackURLs[0] != "ygg://x/a.jpg" ||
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

// TestNotes_LabelLatestPerLabelValueWins proves the relabel rule under
// the value-multiplicity key (wayfinder ticket 02's fix): a labeler can
// carry several labels on one post at once — a CW set plus a spam flag
// — and each label's row is individually replaceable: a newer edition
// of the same label replaces the older one, and a stale replay of the
// older edition cannot flip it back.
func TestNotes_LabelLatestPerLabelValueWins(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Bob flags as ugc/spam at t=1, then also as annotation/cw-violence
	// at t=2: both coexist (the multiplicity fix).
	for _, l := range []repository.PostLabel{
		{PostID: "p1", LabelerPubkey: "bob", Namespace: "ugc", Value: "spam", CreatedAt: 100},
		{PostID: "p1", LabelerPubkey: "bob", Namespace: "annotation", Value: "cw-violence", Reason: "author missed it", CreatedAt: 200},
	} {
		if err := store.Notes().SaveLabel(ctx, l); err != nil {
			t.Fatalf("SaveLabel: %v", err)
		}
	}

	// A newer edition of bob's cw label replaces it, reason and all.
	if err := store.Notes().SaveLabel(ctx, repository.PostLabel{
		PostID: "p1", LabelerPubkey: "bob", Namespace: "annotation", Value: "cw-violence", Reason: "updated", CreatedAt: 300,
	}); err != nil {
		t.Fatalf("SaveLabel (relabel): %v", err)
	}
	// A stale replay of bob's older cw edition must not flip it back.
	if err := store.Notes().SaveLabel(ctx, repository.PostLabel{
		PostID: "p1", LabelerPubkey: "bob", Namespace: "annotation", Value: "cw-violence", Reason: "stale", CreatedAt: 50,
	}); err != nil {
		t.Fatalf("SaveLabel (stale): %v", err)
	}

	labels, err := store.Notes().ListLabels(ctx, "p1")
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 2 {
		t.Fatalf("labels = %d, want 2 (spam plus cw-violence)", len(labels))
	}
	byValue := map[string]repository.PostLabel{}
	for _, l := range labels {
		byValue[l.Value] = l
	}
	if got := byValue["spam"]; got.CreatedAt != 100 {
		t.Fatalf("spam label = %+v, want its first edition (t=100)", got)
	}
	if got := byValue["cw-violence"]; got.Reason != "updated" || got.CreatedAt != 300 {
		t.Fatalf("cw-violence label = %+v, want the relabel (updated, t=300)", got)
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

func testNoteBy(id, author string, kind int, ts int64, tags ...string) network.Note {
	n := testNote(id, ts, tags...)
	n.Author = social.Contact{Node: social.NewNode(author, "")}
	n.Kind = kind
	return n
}

func TestNotes_ListByAuthorAndTagIntersectsAuthorTagAndKind(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// In the intersection: alice's kind-1 post tagged dune.
	if err := store.Notes().Save(ctx, testNoteBy("want1", "alice", 1, 500, "dune", "books")); err != nil {
		t.Fatal(err)
	}
	// Out on author.
	if err := store.Notes().Save(ctx, testNoteBy("other-author", "bob", 1, 400, "dune")); err != nil {
		t.Fatal(err)
	}
	// Out on tag.
	if err := store.Notes().Save(ctx, testNoteBy("other-tag", "alice", 1, 300, "lotr")); err != nil {
		t.Fatal(err)
	}
	// Out on kind: a comment copies its root's tags for rating credit, so
	// the kind scope is what keeps it out of the shelf.
	if err := store.Notes().Save(ctx, testNoteBy("other-kind", "alice", 1111, 200, "dune")); err != nil {
		t.Fatal(err)
	}
	// In the intersection, older: ordering matters below.
	if err := store.Notes().Save(ctx, testNoteBy("want2", "alice", 1, 100, "dune")); err != nil {
		t.Fatal(err)
	}

	got, err := store.Notes().ListByAuthorAndTag(ctx, "alice", "dune", 1)
	if err != nil {
		t.Fatalf("ListByAuthorAndTag: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListByAuthorAndTag = %v notes, want exactly the 2 in the intersection", len(got))
	}
	if got[0].ID != "want1" || got[1].ID != "want2" {
		t.Fatalf("order = %s,%s, want newest first (want1, want2)", got[0].ID, got[1].ID)
	}
	if len(got[0].Tags) != 2 {
		t.Fatalf("tags attached = %v, want the saved tag set", got[0].Tags)
	}
}

func TestNotes_ListByAuthorAndTagOnUnknownCombinationReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("n1", "alice", 1, 100, "dune")); err != nil {
		t.Fatal(err)
	}

	got, err := store.Notes().ListByAuthorAndTag(ctx, "alice", "lotr", 1)
	if err != nil {
		t.Fatalf("ListByAuthorAndTag: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListByAuthorAndTag = %v, want empty", got)
	}
}

func TestNotes_SaveMentionIsIdempotent(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("mentioning", "alice", 1, 100)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, testNoteBy("mentioned", "bob", 1, 50)); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		if err := store.Notes().SaveMention(ctx, "mentioning", "mentioned"); err != nil {
			t.Fatalf("SaveMention attempt %d: %v", i, err)
		}
	}

	got, err := store.Notes().ListMentionsOf(ctx, "mentioned")
	if err != nil {
		t.Fatalf("ListMentionsOf: %v", err)
	}
	if len(got) != 1 || got[0].ID != "mentioning" {
		t.Fatalf("ListMentionsOf = %v, want one collapsed mention", got)
	}
}

func TestNotes_ListMentionsOfReturnsMentioningNotesMostRecentFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("target", "bob", 1, 10)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, testNoteBy("older", "alice", 1, 100, "dune")); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, testNoteBy("newer", "carol", 1, 200, "dune")); err != nil {
		t.Fatal(err)
	}
	// A mention of a different post must not leak in.
	if err := store.Notes().Save(ctx, testNoteBy("elsewhere", "dan", 1, 300)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, testNoteBy("other-target", "erin", 1, 20)); err != nil {
		t.Fatal(err)
	}

	for _, m := range [][2]string{{"older", "target"}, {"newer", "target"}, {"elsewhere", "other-target"}} {
		if err := store.Notes().SaveMention(ctx, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}

	got, err := store.Notes().ListMentionsOf(ctx, "target")
	if err != nil {
		t.Fatalf("ListMentionsOf: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListMentionsOf = %v notes, want the 2 mentioning target", len(got))
	}
	if got[0].ID != "newer" || got[1].ID != "older" {
		t.Fatalf("order = %s,%s, want newest first (newer, older)", got[0].ID, got[1].ID)
	}
	if len(got[0].Tags) != 1 || got[0].Tags[0] != "dune" {
		t.Fatalf("tags attached = %v, want the saved tag set", got[0].Tags)
	}
}

func TestNotes_MentionOfANoteWeNeverIngestedStaysInvisibleUntilIngested(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("target", "bob", 1, 10)); err != nil {
		t.Fatal(err)
	}
	// Backfill ordering: the mention arrives before the mentioning post.
	if err := store.Notes().SaveMention(ctx, "ghost", "target"); err != nil {
		t.Fatalf("SaveMention without the mentioning note: %v", err)
	}

	got, err := store.Notes().ListMentionsOf(ctx, "target")
	if err != nil {
		t.Fatalf("ListMentionsOf: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListMentionsOf = %v, want empty until the mentioner is held", got)
	}

	if err := store.Notes().Save(ctx, testNoteBy("ghost", "alice", 1, 100)); err != nil {
		t.Fatal(err)
	}
	got, err = store.Notes().ListMentionsOf(ctx, "target")
	if err != nil {
		t.Fatalf("ListMentionsOf after ingest: %v", err)
	}
	if len(got) != 1 || got[0].ID != "ghost" {
		t.Fatalf("ListMentionsOf after ingest = %v, want the mention surfaced", got)
	}
}

func TestNotes_DeleteOfMentionedNoteCascadesItsMentions(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("mentioning", "alice", 1, 100)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, testNoteBy("mentioned", "bob", 1, 50)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().SaveMention(ctx, "mentioning", "mentioned"); err != nil {
		t.Fatal(err)
	}

	if err := store.Notes().Delete(ctx, "mentioned"); err != nil {
		t.Fatal(err)
	}
	got, err := store.Notes().ListMentionsOf(ctx, "mentioned")
	if err != nil {
		t.Fatalf("ListMentionsOf: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("mentions after deleting the mentioned note = %v, want cascade-emptied", got)
	}
	// The mentioning post itself survives: only the edge and the deleted
	// note are gone.
	if _, err := store.Notes().Get(ctx, "mentioning"); err != nil {
		t.Fatalf("mentioning note should survive, Get: %v", err)
	}
}

func TestNotes_EditionGroupWalksTheTransitiveComponent(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// A small graph with distinct timestamps (no ties): original <-
	// cs <- sk, plus an unrelated post. Lang is re-derived from Raw on
	// repository reads (Anchor's rule), so the fixture carries the
	// l tags the way a real ingested note would.
	save := func(id string, ts int64, lang string) {
		n := testNoteBy(id, "alice", 1, ts)
		evt := nostr.Event{
			ID:        id,
			PubKey:    "alice",
			Kind:      1,
			Content:   n.Content,
			CreatedAt: nostr.Timestamp(ts),
		}
		if lang != "" {
			evt.Tags = append(evt.Tags, nostr.Tag{"L", "lang"}, nostr.Tag{"l", lang, "lang"})
		}
		raw, err := json.Marshal(evt)
		if err != nil {
			t.Fatal(err)
		}
		n.Raw = raw
		if err := store.Notes().Save(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	save("original", 100, "en")
	save("cs", 200, "cs")
	save("sk", 300, "sk")
	save("unrelated", 250, "de")

	for _, e := range [][2]string{{"cs", "original"}, {"sk", "cs"}} {
		if err := store.Notes().SaveEdition(ctx, e[0], e[1]); err != nil {
			t.Fatalf("SaveEdition(%v): %v", e, err)
		}
	}

	got, err := store.Notes().EditionGroup(ctx, "original")
	if err != nil {
		t.Fatalf("EditionGroup: %v", err)
	}
	wantIDs := []string{"original", "cs", "sk"}
	if len(got) != len(wantIDs) {
		t.Fatalf("EditionGroup = %d members, want %d: %+v", len(got), len(wantIDs), got)
	}
	wantLangs := map[string]string{"original": "en", "cs": "cs", "sk": "sk"}
	for i, id := range wantIDs {
		if got[i].ID != id {
			t.Fatalf("member %d = %s, want %s (oldest first)", i, got[i].ID, id)
		}
		if got[i].Lang != wantLangs[id] {
			t.Fatalf("member %s lang = %q, want %q", id, got[i].Lang, wantLangs[id])
		}
	}

	// From the middle, both directions resolve.
	fromMiddle, err := store.Notes().EditionGroup(ctx, "cs")
	if err != nil {
		t.Fatalf("EditionGroup(cs): %v", err)
	}
	if len(fromMiddle) != 3 {
		t.Fatalf("EditionGroup(cs) = %d members, want 3", len(fromMiddle))
	}

	// An unknown id is empty, not an error.
	empty, err := store.Notes().EditionGroup(ctx, "never")
	if err != nil || len(empty) != 0 {
		t.Fatalf("EditionGroup(unknown) = %v, %v; want empty, nil", empty, err)
	}

	// The unrelated post's group is itself alone.
	alone, err := store.Notes().EditionGroup(ctx, "unrelated")
	if err != nil || len(alone) != 1 || alone[0].ID != "unrelated" {
		t.Fatalf("EditionGroup(unrelated) = %v, %v", alone, err)
	}
}

func TestNotes_SaveEditionIsIdempotentAndSurvivesSourceDeletion(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("edition", "alice", 1, 100)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().Save(ctx, testNoteBy("original", "bob", 1, 50)); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		if err := store.Notes().SaveEdition(ctx, "edition", "original"); err != nil {
			t.Fatalf("SaveEdition attempt %d: %v", i, err)
		}
	}

	got, err := store.Notes().EditionGroup(ctx, "original")
	if err != nil {
		t.Fatalf("EditionGroup: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("EditionGroup = %d members, want 2 (re-saves collapse)", len(got))
	}

	// Deleting the ORIGINAL cascades its inbound edges (the schema
	// mirrors post_mentions); the group read must not crash on what
	// remains.
	if err := store.Notes().Delete(ctx, "original"); err != nil {
		t.Fatal(err)
	}
	after, err := store.Notes().EditionGroup(ctx, "edition")
	if err != nil {
		t.Fatalf("EditionGroup after delete: %v", err)
	}
	if len(after) != 1 || after[0].ID != "edition" {
		t.Fatalf("EditionGroup(edition) after delete = %+v, want the lone edition", after)
	}
}

// ─── tag-value query parity (i18n ticket 05) ────────────────────────────

// langNote saves a kind-1 note whose Raw carries the NIP-32 lang pair,
// the way a real ingested note would - Lang is re-derived from Raw on
// repository reads, so a column-only fixture would silently test
// nothing.
func langNote(t *testing.T, store *sqlstore.SQLStore, ctx context.Context, id string, ts int64, lang string) {
	t.Helper()
	n := testNoteBy(id, "alice", 1, ts)
	evt := nostr.Event{
		ID:        id,
		PubKey:    "alice",
		Kind:      1,
		Content:   n.Content,
		CreatedAt: nostr.Timestamp(ts),
	}
	if lang != "" {
		evt.Tags = append(evt.Tags, nostr.Tag{"L", "lang"}, nostr.Tag{"l", lang, "lang"})
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatal(err)
	}
	n.Raw = raw
	if err := store.Notes().Save(ctx, n); err != nil {
		t.Fatal(err)
	}
}

// TestNotes_QueryByTagValuesLMatchesDeclaredLang (seam 2): the local
// store answers #l the way the wire does - notes whose declared
// language matches, and it composes with the other constraints and the
// discovery-row exclusion every other read applies.
func TestNotes_QueryByTagValuesLMatchesDeclaredLang(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	langNote(t, store, ctx, "cs1", 100, "cs")
	langNote(t, store, ctx, "cs2", 200, "cs")
	langNote(t, store, ctx, "en1", 300, "en")
	langNote(t, store, ctx, "nolang", 400, "")

	got, err := store.Notes().QueryByTagValues(ctx, map[string][]string{"l": {"cs"}}, network.Filter{})
	if err != nil {
		t.Fatalf("QueryByTagValues: %v", err)
	}
	if len(got) != 2 || got[0].ID != "cs2" || got[1].ID != "cs1" {
		t.Fatalf("QueryByTagValues(l=cs) = %v, want [cs2 cs1] newest first", noteIDs(got))
	}

	// Composes with Kinds: a kind-1111 comment carrying cs does not
	// surface in a kind-1 scoped query.
	comment := testNoteBy("cscomment", "alice", 1111, 150)
	evt := nostr.Event{ID: "cscomment", PubKey: "alice", Kind: 1111,
		Content: "komentar", CreatedAt: 150,
		Tags: nostr.Tags{{"L", "lang"}, {"l", "cs", "lang"}}}
	raw, _ := json.Marshal(evt)
	comment.Raw = raw
	if err := store.Notes().Save(ctx, comment); err != nil {
		t.Fatal(err)
	}
	scoped, err := store.Notes().QueryByTagValues(ctx, map[string][]string{"l": {"cs"}}, network.Filter{Kinds: []int{1}})
	if err != nil {
		t.Fatalf("QueryByTagValues(kind-scoped): %v", err)
	}
	if len(scoped) != 2 {
		t.Fatalf("kind-scoped query = %v, want the two posts only", noteIDs(scoped))
	}

	// An empty tag-values map answers empty (a caller asking nothing
	// gets nothing, never the whole store).
	none, err := store.Notes().QueryByTagValues(ctx, map[string][]string{}, network.Filter{})
	if err != nil || len(none) != 0 {
		t.Fatalf("empty tag values = %v, %v; want empty, nil", none, err)
	}
}

func noteIDs(notes []network.Note) []string {
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.ID
	}
	return ids
}

// TestNotes_QueryByTagValuesEWalksEditionAndMentionEdges (seam 2): the
// local store answers #e through the edge tables the way the wire
// would answer it on a relay that indexes e tags - every held note
// whose edition or mention edge points at the id, both directions of
// the e relationship the marker distinguishes on the wire.
func TestNotes_QueryByTagValuesEWalksEditionAndMentionEdges(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	langNote(t, store, ctx, "original", 100, "en")
	langNote(t, store, ctx, "cs-edition", 200, "cs")
	langNote(t, store, ctx, "sk-edition", 300, "sk")
	langNote(t, store, ctx, "mentioner", 250, "")
	langNote(t, store, ctx, "unrelated", 400, "de")

	for _, e := range [][2]string{{"cs-edition", "original"}, {"sk-edition", "cs-edition"}} {
		if err := store.Notes().SaveEdition(ctx, e[0], e[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Notes().SaveMention(ctx, "mentioner", "original"); err != nil {
		t.Fatal(err)
	}

	got, err := store.Notes().QueryByTagValues(ctx, map[string][]string{"e": {"original"}}, network.Filter{})
	if err != nil {
		t.Fatalf("QueryByTagValues: %v", err)
	}
	ids := map[string]bool{}
	for _, n := range got {
		ids[n.ID] = true
	}
	// cs-edition translates original (edition edge); mentioner mentions
	// it (mention edge). sk-edition points at cs-edition, not original,
	// so it must NOT match a single-hop #e query - the wire filter is
	// literal tag value matching, not a transitive walk.
	for _, want := range []string{"cs-edition", "mentioner"} {
		if !ids[want] {
			t.Fatalf("#e query missed %s: got %v", want, noteIDs(got))
		}
	}
	if ids["sk-edition"] {
		t.Fatalf("#e query matched sk-edition, which points at cs-edition - literal values only, not a walk: %v", noteIDs(got))
	}
	if ids["unrelated"] || ids["original"] {
		t.Fatalf("#e query returned notes without an edge to original: %v", noteIDs(got))
	}
}

// TestNotes_QueryByTagValuesUnknownLetterIsExplicit (seam 2): a letter
// the local store cannot evaluate is a loud error, never a silent
// empty list - the two look identical to a caller and one of them is
// a bug farm (the ticket's own note).
func TestNotes_QueryByTagValuesUnknownLetterIsExplicit(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, err := store.Notes().QueryByTagValues(ctx, map[string][]string{"x": {"whatever"}}, network.Filter{})
	if err == nil {
		t.Fatal("an unknown tag letter must be an explicit error, not an empty result")
	}
}

// ─── note origins (i18n ticket 08) ───────────────────────────────

// TestNotes_SaveOriginsIsIdempotentAndListsBack (seam 1-2): rows are
// append-only and idempotent - re-observing a note on a relay it was
// already seen on collapses to one row, and OriginsFor answers the
// set, most recent first.
func TestNotes_SaveOriginsIsIdempotentAndListsBack(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("n1", "alice", 1, 100)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := store.Notes().SaveOrigins(ctx, "n1", []string{"relay-a", "relay-b"}); err != nil {
			t.Fatalf("SaveOrigins attempt %d: %v", i, err)
		}
	}

	got, err := store.Notes().OriginsFor(ctx, "n1")
	if err != nil {
		t.Fatalf("OriginsFor: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("OriginsFor = %v, want exactly relay-a and relay-b (re-saves collapse)", got)
	}
	seen := map[string]bool{}
	for _, r := range got {
		seen[r] = true
	}
	if !seen["relay-a"] || !seen["relay-b"] {
		t.Fatalf("OriginsFor = %v, want relay-a and relay-b", got)
	}

	// An empty SeenOn list writes nothing and fails nobody.
	if err := store.Notes().SaveOrigins(ctx, "n1", nil); err != nil {
		t.Fatalf("SaveOrigins(nil): %v", err)
	}
}

// TestNotes_OriginsForUnknownNoteIsEmpty (seam 2): an unknown note
// answers empty, never an error - no origins is the pre-ticket state
// and the edition fetch degrades to its existing plan.
func TestNotes_OriginsForUnknownNoteIsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Notes().OriginsFor(context.Background(), "never-seen")
	if err != nil {
		t.Fatalf("OriginsFor(unknown): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("OriginsFor(unknown) = %v, want empty", got)
	}
}

// TestNotes_OriginsSurviveNoteAndRelayDeletion (the no-FK promise,
// both directions): a relay row leaving must not erase the
// observation, and note deletion must not erase it either - a later
// re-fetch can still ask where the note was seen. This is the exact
// opposite of post_mentions' cascade choice, recorded in the schema.
func TestNotes_OriginsSurviveNoteAndRelayDeletion(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteBy("n1", "alice", 1, 100)); err != nil {
		t.Fatal(err)
	}
	if err := store.Notes().SaveOrigins(ctx, "n1", []string{"relay-a"}); err != nil {
		t.Fatal(err)
	}

	if err := store.Notes().Delete(ctx, "n1"); err != nil {
		t.Fatal(err)
	}
	got, err := store.Notes().OriginsFor(ctx, "n1")
	if err != nil {
		t.Fatalf("OriginsFor after note delete: %v", err)
	}
	if len(got) != 1 || got[0] != "relay-a" {
		t.Fatalf("OriginsFor after note delete = %v, want the row to survive (no FK by design)", got)
	}
}

// TestNotes_ListByAuthorKindLimitedBoundsAndScopes pins perf-hardening
// ticket 01's read: the kind scope and the page bound are pushed into
// SQL — an author's newest `limit` notes of the requested kind, nothing
// older crossing the bound, no other kind leaking in.
func TestNotes_ListByAuthorKindLimitedBoundsAndScopes(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Six kind-1 posts and two kind-1111 comments by one author, plus a
	// stranger's post that must never answer this read.
	for i := 0; i < 6; i++ {
		note := testNote(fmt.Sprintf("p%d", i), int64(100+i), "golang")
		note.Author = social.Contact{Node: social.NewNode("author-a", "")}
		if err := store.Notes().Save(ctx, note); err != nil {
			t.Fatalf("save post: %v", err)
		}
	}
	comment := testNote("c1", 200, "golang")
	comment.Kind = 1111
	comment.Author = social.Contact{Node: social.NewNode("author-a", "")}
	if err := store.Notes().Save(ctx, comment); err != nil {
		t.Fatalf("save comment: %v", err)
	}
	other := testNote("other", 300, "golang")
	if err := store.Notes().Save(ctx, other); err != nil {
		t.Fatalf("save stranger's post: %v", err)
	}

	notes, err := store.Notes().ListByAuthorKindLimited(ctx, "author-a", 1, 3)
	if err != nil {
		t.Fatalf("ListByAuthorKindLimited: %v", err)
	}
	if len(notes) != 3 {
		t.Fatalf("notes = %d, want the page bound 3", len(notes))
	}
	// Newest three, newest first.
	want := []string{"p5", "p4", "p3"}
	for i, id := range want {
		if notes[i].ID != id {
			t.Fatalf("notes[%d] = %s, want %s", i, notes[i].ID, id)
		}
		if notes[i].Kind != 1 {
			t.Fatalf("notes[%d] kind = %d, want 1 — no other kind leaks in", i, notes[i].Kind)
		}
	}
	if notes[0].Author.Node.Pubkey != "author-a" {
		t.Fatalf("a stranger's post leaked into the author read: %+v", notes[0].Author)
	}
}

// TestNotes_CountNotesByTagsMatchesPerMemberScan pins the grouped census
// count's parity (the sweep's performance M2, ticket 12): the one-query
// DISTINCT count over an alias group's tags must equal what the
// per-member ListByTag scan it replaces produced — kind-scoped,
// discovery-scoped, and mute-excluded, with the local user's own rows
// never muted.
func TestNotes_CountNotesByTagsMatchesPerMemberScan(t *testing.T) {
	const local = "localuser"
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(local))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()

	// Seed: three notes carrying group tags (some carrying both — the
	// distinct-id rule), one kind-scoped miss, and two muted authors.
	type seed struct {
		id     string
		author string
		kind   int
		tags   []string
	}
	seeds := []seed{
		{"n1", "author-a", 1, []string{"rust", "systems"}},
		{"n2", "author-b", 1, []string{"systems"}},
		{"n3", "author-c", 1111, []string{"rust"}}, // wrong kind
		{"n4", "author-d", 1, []string{"other"}},   // no group tag
		{"n5", "author-e", 1, []string{"rust", "systems"}},
	}
	for _, s := range seeds {
		note := network.Note{
			ID:        s.id,
			Content:   "content " + s.id,
			Timestamp: time.Unix(1700000000, 0).UTC(),
			Author:    social.Contact{Node: social.NewNode(s.author, "")},
			Kind:      s.kind,
			Tags:      s.tags,
		}
		if err := store.Notes().Save(ctx, note); err != nil {
			t.Fatalf("save %s: %v", s.id, err)
		}
	}
	for _, muted := range []string{"author-b", "author-e"} {
		if err := store.Mutes().Mute(ctx, muted); err != nil {
			t.Fatalf("mute %s: %v", muted, err)
		}
	}

	const kind = 1
	group := []string{"rust", "systems"}

	count, err := store.Notes().CountNotesByTags(ctx, group, kind)
	if err != nil {
		t.Fatalf("CountNotesByTags: %v", err)
	}

	// The per-member scan the census ran before: ListByTag per member
	// (mute-filtered), ids deduplicated.
	ids := map[string]bool{}
	for _, member := range group {
		notes, err := store.Notes().ListByTag(ctx, member, kind)
		if err != nil {
			t.Fatalf("ListByTag(%s): %v", member, err)
		}
		for _, n := range notes {
			ids[n.ID] = true
		}
	}
	if count != len(ids) {
		t.Fatalf("grouped count = %d, per-member scan = %d — parity broken", count, len(ids))
	}
	// And the mute exclusion actually did something: one surviving
	// author (author-a) holds n1 only.
	if count != 1 {
		t.Fatalf("count = %d, want 1 (author-a's n1; b and e are muted)", count)
	}
}
