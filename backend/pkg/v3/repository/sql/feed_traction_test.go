package sql_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// testComment seeds one kind:1111 comment on root at unix ts — the raw
// material of every traction test here.
func testComment(id, root string, ts int64, author string) network.Note {
	return network.Note{
		ID:        id,
		Content:   "comment " + id,
		Timestamp: time.Unix(ts, 0).UTC(),
		Author:    social.Contact{Node: social.NewNode(author, "")},
		Kind:      1111,
		ReplyTo:   &network.NoteRef{ID: root, Root: root},
	}
}

func TestPostReads_MarkReadStillCountsOnlyNew(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if n, err := store.PostReads().MarkRead(ctx, []string{"p1"}); err != nil || n != 1 {
		t.Fatalf("first MarkRead = %d, %v; want 1, nil", n, err)
	}
	if n, err := store.PostReads().MarkRead(ctx, []string{"p1"}); err != nil || n != 0 {
		t.Fatalf("re-reported MarkRead = %d, %v; want 0, nil", n, err)
	}
}

func TestPostReads_ActivitySinceReadCountsOnlyNewerComments(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Read p1 first, so read_at sits between the two comments.
	if _, err := store.PostReads().MarkRead(ctx, []string{"p1", "p2"}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	now := time.Now().Unix()
	seed := []network.Note{
		testNote("p1", now, "health"),
		testNote("p2", now, "health"),
		testComment("c-old", "p1", now-1000, "bob"), // before the read: not new
		testComment("c-new", "p1", now+1000, "carol"),
		testComment("c-new-2", "p1", now+2000, "bob"),
	}
	for _, n := range seed {
		if err := store.Notes().Save(ctx, n); err != nil {
			t.Fatalf("Save %s: %v", n.ID, err)
		}
	}

	acts, err := store.PostReads().ActivitySinceRead(ctx)
	if err != nil {
		t.Fatalf("ActivitySinceRead: %v", err)
	}
	byPost := map[string]repository.ReadActivity{}
	for _, a := range acts {
		byPost[a.PostID] = a
	}
	a, ok := byPost["p1"]
	if !ok {
		t.Fatalf("p1 absent from activity: %+v", acts)
	}
	if a.NewComments != 2 {
		t.Fatalf("p1 NewComments = %d, want 2 (only post-read comments)", a.NewComments)
	}
	if a.LastCommentAt != now+2000 {
		t.Fatalf("p1 LastCommentAt = %d, want %d", a.LastCommentAt, now+2000)
	}
	if _, ok := byPost["p2"]; ok {
		t.Fatalf("p2 (read, no new comments) should be absent: %+v", acts)
	}
}

func TestPostReads_ReReadEndsResurfacingUntilNewerComments(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if _, err := store.PostReads().MarkRead(ctx, []string{"p1"}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	// A comment one second after the first read: new at first, stale
	// after the re-read's touched read_at passes it.
	newAt := time.Now().Unix() + 1
	if err := store.Notes().Save(ctx, testNote("p1", newAt, "health")); err != nil {
		t.Fatalf("Save p1: %v", err)
	}
	if err := store.Notes().Save(ctx, testComment("c1", "p1", newAt, "bob")); err != nil {
		t.Fatalf("Save c1: %v", err)
	}
	acts, err := store.PostReads().ActivitySinceRead(ctx)
	if err != nil || len(acts) != 1 || acts[0].NewComments != 1 {
		t.Fatalf("before re-read: %+v, %v; want one p1 activity", acts, err)
	}

	time.Sleep(2 * time.Second) // let the touch land strictly after c1's second
	if _, err := store.PostReads().MarkRead(ctx, []string{"p1"}); err != nil {
		t.Fatalf("re-MarkRead: %v", err)
	}
	acts, err = store.PostReads().ActivitySinceRead(ctx)
	if err != nil {
		t.Fatalf("ActivitySinceRead after re-read: %v", err)
	}
	if len(acts) != 0 {
		t.Fatalf("after re-read the comment is no longer new: %+v", acts)
	}
}

func TestNotes_HotCommentedRespectsWindowFloorAndKindOneRoots(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	now := time.Now().Unix()
	seed := []network.Note{
		testNote("hot", now, "health"),
		testNote("warm", now, "health"),
		testNote("cold", now, "health"),
		testNote("wiki-root", now, "health"), // kind 1, but see the wiki case below
		// Two fresh comments on hot, one old: 2 in-window.
		testComment("c1", "hot", now-10, "bob"),
		testComment("c2", "hot", now-20, "carol"),
		testComment("c3", "hot", now-100000, "dave"), // outside the window
		// One comment on warm: below the floor of 2.
		testComment("c4", "warm", now-10, "bob"),
	}
	for _, n := range seed {
		if err := store.Notes().Save(ctx, n); err != nil {
			t.Fatalf("Save %s: %v", n.ID, err)
		}
	}
	// A comment rooted at a non-kind-1 note (a wiki revision stored as a
	// note): its thread must never feed a post hot list.
	wiki := testNote("wiki-rev", now, "health")
	wiki.Kind = 30023
	wiki.DTag = "article"
	if err := store.Notes().Save(ctx, wiki); err != nil {
		t.Fatalf("Save wiki-rev: %v", err)
	}
	if err := store.Notes().Save(ctx, testComment("c5", "wiki-rev", now-10, "bob")); err != nil {
		t.Fatalf("Save c5: %v", err)
	}

	hot, err := store.Notes().HotCommented(ctx, now-60, 2, 50)
	if err != nil {
		t.Fatalf("HotCommented: %v", err)
	}
	if len(hot) != 1 || hot[0].PostID != "hot" || hot[0].Count != 2 {
		t.Fatalf("HotCommented = %+v; want [{hot 2}] only", hot)
	}
}

func TestNotes_CommentCountsBatchAndEmptyGuard(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	now := time.Now().Unix()
	if err := store.Notes().Save(ctx, testNote("p1", now, "health")); err != nil {
		t.Fatalf("Save p1: %v", err)
	}
	for _, c := range []network.Note{
		testComment("c1", "p1", now, "bob"),
		testComment("c2", "p1", now, "carol"),
	} {
		if err := store.Notes().Save(ctx, c); err != nil {
			t.Fatalf("Save %s: %v", c.ID, err)
		}
	}

	counts, err := store.Notes().CommentCounts(ctx, []string{"p1", "p-absent", ""})
	if err != nil {
		t.Fatalf("CommentCounts: %v", err)
	}
	if counts["p1"] != 2 {
		t.Fatalf("CommentCounts[p1] = %d, want 2", counts["p1"])
	}
	if _, ok := counts["p-absent"]; ok {
		t.Fatalf("absent root should be missing from the map, not zero-valued: %+v", counts)
	}

	if counts, err := store.Notes().CommentCounts(ctx, nil); err != nil || len(counts) != 0 {
		t.Fatalf("empty input = %+v, %v; want empty, nil", counts, err)
	}
}

func TestNotes_CountCommentsByRootAuthor(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	now := time.Now().Unix()
	if err := store.Notes().Save(ctx, testNote("p1", now, "health")); err != nil {
		t.Fatalf("Save p1: %v", err)
	}
	for _, c := range []network.Note{
		testComment("c1", "p1", now, "bob"),
		testComment("c2", "p1", now, "bob"),
		testComment("c3", "p1", now, "carol"),
	} {
		if err := store.Notes().Save(ctx, c); err != nil {
			t.Fatalf("Save %s: %v", c.ID, err)
		}
	}

	if n, err := store.Notes().CountCommentsByRootAuthor(ctx, "p1", "bob"); err != nil || n != 2 {
		t.Fatalf("bob on p1 = %d, %v; want 2, nil", n, err)
	}
	if n, err := store.Notes().CountCommentsByRootAuthor(ctx, "p1", "dave"); err != nil || n != 0 {
		t.Fatalf("dave on p1 = %d, %v; want 0, nil", n, err)
	}
}

func TestRatings_HotRatedRespectsWindowAndFloor(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	now := time.Now().Unix()
	// ratings.post_id carries an FK to notes, so the rated posts exist first.
	for _, id := range []string{"hot", "warm"} {
		if err := store.Notes().Save(ctx, testNote(id, now, "health")); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
	save := func(post, rater string, ts int64) {
		t.Helper()
		if err := store.Ratings().Save(ctx, repository.Rating{
			PostID: post, RaterPubkey: rater, AuthorPubkey: "author",
			Agreement: 0, Quality: 0.5, CreatedAt: ts,
		}); err != nil {
			t.Fatalf("Save rating %s/%s: %v", post, rater, err)
		}
	}
	save("hot", "r1", now-10)
	save("hot", "r2", now-20)
	save("hot", "r3", now-100000) // outside the window
	save("warm", "r1", now-10)    // below the floor

	hot, err := store.Ratings().HotRated(ctx, now-60, 2, 50)
	if err != nil {
		t.Fatalf("HotRated: %v", err)
	}
	if len(hot) != 1 || hot[0].PostID != "hot" || hot[0].Count != 2 {
		t.Fatalf("HotRated = %+v; want [{hot 2}] only", hot)
	}
}

func TestReposts_HotRepostedRespectsWindowAndFloor(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	now := time.Now().Unix()
	save := func(post, reposter string, ts int64) {
		t.Helper()
		if err := store.Reposts().Save(ctx, repository.Repost{
			PostID: post, ReposterPubkey: reposter, RepostEventID: "e-" + reposter, CreatedAt: ts,
		}); err != nil {
			t.Fatalf("Save repost %s/%s: %v", post, reposter, err)
		}
	}
	save("hot", "r1", now-10)
	save("hot", "r2", now-20)
	save("hot", "r3", now-100000) // outside the window
	save("warm", "r1", now-10)    // below the floor

	hot, err := store.Reposts().HotReposted(ctx, now-60, 2, 50)
	if err != nil {
		t.Fatalf("HotReposted: %v", err)
	}
	if len(hot) != 1 || hot[0].PostID != "hot" || hot[0].Count != 2 {
		t.Fatalf("HotReposted = %+v; want [{hot 2}] only", hot)
	}
}
