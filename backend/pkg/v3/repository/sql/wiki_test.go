package sql_test

import (
	"context"
	"errors"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func testRevision(id, author, dTag string, createdAt int64, tags ...string) repository.WikiRevision {
	return repository.WikiRevision{
		ID:           id,
		DTag:         dTag,
		Title:        "title of " + id,
		Content:      "content of " + id,
		Tags:         tags,
		AuthorPubkey: author,
		CreatedAt:    createdAt,
		RawEvent:     []byte(`{"id":"` + id + `"}`),
	}
}

func TestWiki_SaveThenGetRoundTripsARevision(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	rev := testRevision("r1", "alice", "golang-basics", 100, "golang", "tutorial")
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "r1")
	if err != nil {
		t.Fatalf("GetRevision: %v", err)
	}
	if got.ID != rev.ID || got.Title != rev.Title || got.Content != rev.Content || got.AuthorPubkey != rev.AuthorPubkey {
		t.Fatalf("GetRevision = %+v, want %+v", got, rev)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "golang" || got.Tags[1] != "tutorial" {
		t.Fatalf("GetRevision tags = %v, want [golang tutorial]", got.Tags)
	}
	if got.ForkOf != "" {
		t.Fatalf("GetRevision.ForkOf = %q, want empty for a non-fork", got.ForkOf)
	}
	if string(got.RawEvent) != string(rev.RawEvent) {
		t.Fatalf("GetRevision.RawEvent = %q, want %q", got.RawEvent, rev.RawEvent)
	}
}

func TestWiki_GetOnARevisionSavedBeforeRawEventExistedLeavesItNil(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	rev := testRevision("r1", "alice", "golang-basics", 100)
	rev.RawEvent = nil
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "r1")
	if err != nil {
		t.Fatalf("GetRevision: %v", err)
	}
	if got.RawEvent != nil {
		t.Fatalf("GetRevision.RawEvent = %v, want nil", got.RawEvent)
	}
}

func TestWiki_GetOnAbsentRevisionReturnsErrNotFound(t *testing.T) {
	store := openTestStore(t)
	_, err := store.Wiki().GetRevision(context.Background(), "nobody")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("error = %v, want repository.ErrNotFound", err)
	}
}

func TestWiki_SaveRoundTripsForkOf(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	base := testRevision("base", "alice", "golang-basics", 100)
	if err := store.Wiki().SaveRevision(ctx, base); err != nil {
		t.Fatalf("Save (base): %v", err)
	}
	fork := testRevision("fork", "bob", "golang-basics", 200)
	fork.ForkOf = "base"
	if err := store.Wiki().SaveRevision(ctx, fork); err != nil {
		t.Fatalf("Save (fork): %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "fork")
	if err != nil {
		t.Fatalf("GetRevision: %v", err)
	}
	if got.ForkOf != "base" {
		t.Fatalf("GetRevision(fork).ForkOf = %q, want %q", got.ForkOf, "base")
	}
}

func TestWiki_SavingAnAlreadyKnownRevisionIsAHarmlessNoOp(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	rev := testRevision("r1", "alice", "golang-basics", 100, "golang")
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("Save (first): %v", err)
	}
	// Re-saving the exact same revision id — e.g. the author's own event
	// echoed back by the network — must not error or duplicate tags.
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("Save (re-save): %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "r1")
	if err != nil {
		t.Fatalf("GetRevision: %v", err)
	}
	if len(got.Tags) != 1 {
		t.Fatalf("GetRevision tags = %v, want exactly [golang], not duplicated", got.Tags)
	}
}

func TestWiki_SavingTheSameRevisionIDTwiceWithDifferentTagsReplacesRatherThanAccumulates(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	rev := testRevision("r1", "alice", "golang-basics", 100, "golang", "nostr")
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("Save (first): %v", err)
	}
	rev.Tags = []string{"rust"}
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("Save (second, different tags): %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "r1")
	if err != nil {
		t.Fatalf("GetRevision: %v", err)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "rust" {
		t.Fatalf("GetRevision tags = %v, want exactly [rust] — old tags must not survive a re-save with a different tag set", got.Tags)
	}
}

func TestWiki_OldRevisionRemainsReadableAfterANewerOneExists(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	old := testRevision("v1", "alice", "golang-basics", 100)
	if err := store.Wiki().SaveRevision(ctx, old); err != nil {
		t.Fatalf("Save (v1): %v", err)
	}
	newer := testRevision("v2", "alice", "golang-basics", 200)
	if err := store.Wiki().SaveRevision(ctx, newer); err != nil {
		t.Fatalf("Save (v2): %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "v1")
	if err != nil {
		t.Fatalf("GetRevision(v1) after v2 exists: %v, want the old revision to remain fully readable", err)
	}
	if got.ID != "v1" {
		t.Fatalf("GetRevision(v1) = %+v, want v1 itself, not silently replaced", got)
	}
}

func TestWiki_ListRevisionsReturnsEveryRevisionOfAnArticleOldestFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Wiki().SaveRevision(ctx, testRevision("v2", "alice", "golang-basics", 200)); err != nil {
		t.Fatalf("Save (v2): %v", err)
	}
	if err := store.Wiki().SaveRevision(ctx, testRevision("v1", "alice", "golang-basics", 100)); err != nil {
		t.Fatalf("Save (v1): %v", err)
	}
	// A different author's article at the same d_tag is a separate
	// article lineage entirely — (author, d_tag) is the identity.
	if err := store.Wiki().SaveRevision(ctx, testRevision("bob-v1", "bob", "golang-basics", 150)); err != nil {
		t.Fatalf("Save (bob-v1): %v", err)
	}

	got, err := store.Wiki().ListRevisions(ctx, "alice", "golang-basics")
	if err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	if len(got) != 2 || got[0].ID != "v1" || got[1].ID != "v2" {
		t.Fatalf("ListRevisions = %+v, want [v1 v2] oldest first, excluding bob's separate article", got)
	}
}

func TestWiki_ListRevisionsOnUnknownArticleReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Wiki().ListRevisions(context.Background(), "nobody", "nothing")
	if err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListRevisions = %+v, want empty", got)
	}
}

func TestWiki_ListByTagReturnsMatchingRevisionsMostRecentFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Wiki().SaveRevision(ctx, testRevision("old", "alice", "a1", 100, "golang")); err != nil {
		t.Fatalf("Save (old): %v", err)
	}
	if err := store.Wiki().SaveRevision(ctx, testRevision("new", "bob", "a2", 300, "golang", "nostr")); err != nil {
		t.Fatalf("Save (new): %v", err)
	}
	if err := store.Wiki().SaveRevision(ctx, testRevision("unrelated", "alice", "a3", 200, "rust")); err != nil {
		t.Fatalf("Save (unrelated): %v", err)
	}

	got, err := store.Wiki().ListByTag(ctx, "golang")
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 2 || got[0].ID != "new" || got[1].ID != "old" {
		t.Fatalf("ListByTag(golang) = %+v, want [new old] most recent first", got)
	}
}

func TestWiki_ListByTagOnUnknownTagReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Wiki().ListByTag(context.Background(), "never-used")
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListByTag = %+v, want empty", got)
	}
}

func testMergeRequest(id, targetAuthor, targetDTag, base, proposed, proposer string, createdAt int64) repository.WikiMergeRequest {
	return repository.WikiMergeRequest{
		ID:                 id,
		TargetAuthorPubkey: targetAuthor,
		TargetDTag:         targetDTag,
		BaseRevisionID:     base,
		ProposedRevisionID: proposed,
		Message:            "please merge",
		ProposerPubkey:     proposer,
		CreatedAt:          createdAt,
	}
}

func TestWiki_SaveThenListMergeRequestsRoundTrips(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	base := testRevision("base", "alice", "golang-basics", 100)
	if err := store.Wiki().SaveRevision(ctx, base); err != nil {
		t.Fatalf("Save (base): %v", err)
	}
	proposed := testRevision("proposed", "bob", "golang-basics", 200)
	proposed.ForkOf = "base"
	if err := store.Wiki().SaveRevision(ctx, proposed); err != nil {
		t.Fatalf("Save (proposed): %v", err)
	}

	mr := testMergeRequest("mr1", "alice", "golang-basics", "base", "proposed", "bob", 300)
	if err := store.Wiki().SaveMergeRequest(ctx, mr); err != nil {
		t.Fatalf("SaveMergeRequest: %v", err)
	}

	got, err := store.Wiki().ListMergeRequests(ctx, "alice", "golang-basics")
	if err != nil {
		t.Fatalf("ListMergeRequests: %v", err)
	}
	if len(got) != 1 || got[0].ID != "mr1" || got[0].ProposedRevisionID != "proposed" {
		t.Fatalf("ListMergeRequests = %+v, want exactly [mr1]", got)
	}
}

func TestWiki_ListMergeRequestsOnUnknownArticleReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Wiki().ListMergeRequests(context.Background(), "nobody", "nothing")
	if err != nil {
		t.Fatalf("ListMergeRequests: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListMergeRequests = %+v, want empty", got)
	}
}

func TestWiki_SaveRevisionParticipatesInWithTx(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.WithTx(ctx, func(tx repository.Store) error {
		return tx.Wiki().SaveRevision(ctx, testRevision("r1", "alice", "golang-basics", 100, "golang"))
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	got, err := store.Wiki().GetRevision(ctx, "r1")
	if err != nil {
		t.Fatalf("GetRevision after commit: %v", err)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "golang" {
		t.Fatalf("GetRevision = %+v, want tag [golang]", got)
	}
}

func TestWiki_WithTxRollsBackTagsToo(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	sentinel := errors.New("boom")

	err := store.WithTx(ctx, func(tx repository.Store) error {
		if err := tx.Wiki().SaveRevision(ctx, testRevision("r1", "alice", "golang-basics", 100, "golang")); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx error = %v, want sentinel", err)
	}

	_, err = store.Wiki().GetRevision(ctx, "r1")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("GetRevision after rollback: error = %v, want repository.ErrNotFound", err)
	}
}
