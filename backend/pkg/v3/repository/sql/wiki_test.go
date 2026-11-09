package sql_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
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

func TestWiki_ListRevisionsReturnsArticlePageNewestFirst(t *testing.T) {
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

	got, err := store.Wiki().ListRevisions(ctx, "alice", "golang-basics", 100, 0)
	if err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	if len(got) != 2 || got[0].ID != "v2" || got[1].ID != "v1" {
		t.Fatalf("ListRevisions = %+v, want [v2 v1] newest first, excluding bob's separate article", got)
	}
}

func TestWiki_ListRevisionsOnUnknownArticleReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Wiki().ListRevisions(context.Background(), "nobody", "nothing", 100, 0)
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

	got, err := store.Wiki().ListMergeRequests(ctx, "alice", "golang-basics", 100, 0)
	if err != nil {
		t.Fatalf("ListMergeRequests: %v", err)
	}
	if len(got) != 1 || got[0].ID != "mr1" || got[0].ProposedRevisionID != "proposed" {
		t.Fatalf("ListMergeRequests = %+v, want exactly [mr1]", got)
	}
}

func TestWiki_ListMergeRequestsOnUnknownArticleReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	got, err := store.Wiki().ListMergeRequests(context.Background(), "nobody", "nothing", 100, 0)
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

func TestWiki_SearchFindsByContentKeywordAcrossAuthors(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	mk := func(id, author, title, body string) repository.WikiRevision {
		return repository.WikiRevision{
			ID: id, DTag: id, Title: title, Content: body,
			AuthorPubkey: author, CreatedAt: 100,
			RawEvent: []byte(`{"id":"` + id + `"}`),
		}
	}
	for _, r := range []repository.WikiRevision{
		mk("a", "alice", "Go slices", "append grows a slice by copying its backing array"),
		mk("b", "bob", "Rust ownership", "each value has exactly one owner at a time"),
		mk("c", "carol", "Rust borrows", "a borrow lends a slice of memory without copying"),
	} {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}

	got, err := store.Wiki().Search(ctx, "slice", 50)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if len(ids) != 2 || !(ids[0] == "a" && ids[1] == "c") && !(ids[0] == "c" && ids[1] == "a") {
		t.Fatalf("Search(slice) ids = %v, want the two slice-mentioning revisions", ids)
	}
}

func TestWiki_SearchOnAnEmptyStoreReturnsEmptyNotError(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	got, err := store.Wiki().Search(ctx, "anything", 50)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Search on empty store = %v, want empty", got)
	}
}

func TestWiki_TrendingRanksBySummedQualityThenRecency(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Three articles. alice's is rated high twice, bob's once low, carol's
	// never — trending should score alice highest, then bob, then carol at 0
	// (present, not dropped: an unrated article is still discoverable).
	for _, r := range []repository.WikiRevision{
		testRevision("a1", "alice", "go", 100),
		testRevision("a2", "alice", "go", 200),
		testRevision("b1", "bob", "rust", 150),
		testRevision("c1", "carol", "nix", 300),
	} {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}
	// Ratings live against notes, not revisions: seed one note per rated
	// author and rate it, so trending's author-scoped SUM has something to
	// join on. (ratings.post_id REFERENCES notes(id) - the note must exist.)
	if err := store.Notes().Save(ctx, testNoteByAuthor("n-alice", "alice", 1)); err != nil {
		t.Fatalf("Notes().Save alice: %v", err)
	}
	if err := store.Notes().Save(ctx, testNoteByAuthor("n-bob", "bob", 1)); err != nil {
		t.Fatalf("Notes().Save bob: %v", err)
	}
	// Two separate raters score alice's note; bob's gets one lower rating.
	for _, rt := range []repository.Rating{
		{PostID: "n-alice", RaterPubkey: "r1", AuthorPubkey: "alice", Quality: 1.0, Agreement: 0, CreatedAt: 1},
		{PostID: "n-alice", RaterPubkey: "r2", AuthorPubkey: "alice", Quality: 1.0, Agreement: 0, CreatedAt: 2},
		{PostID: "n-bob", RaterPubkey: "r1", AuthorPubkey: "bob", Quality: 0.5, Agreement: 0, CreatedAt: 1},
	} {
		if err := store.Ratings().Save(ctx, rt); err != nil {
			t.Fatalf("Ratings().Save: %v", err)
		}
	}

	got, err := store.Wiki().Trending(ctx, 50)
	if err != nil {
		t.Fatalf("Trending: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("Trending len = %d, want 3 (one per article): %+v", len(got), got)
	}
	if got[0].AuthorPubkey != "alice" {
		t.Fatalf("Trending[0] = %+v, want alice first (highest summed quality)", got[0])
	}
	if got[0].WoTScore != 2.0 {
		t.Fatalf("Trending[0].WoTScore = %v, want 2.0 (1.0 + 1.0 across two raters)", got[0].WoTScore)
	}
	// The revision rendered for alice is her latest.
	if got[0].Revision.ID != "a2" {
		t.Fatalf("Trending[0].Revision.ID = %q, want a2 (alice's latest)", got[0].Revision.ID)
	}
	if got[1].AuthorPubkey != "bob" || got[1].WoTScore != 0.5 {
		t.Fatalf("Trending[1] = %+v, want bob at 0.5", got[1])
	}
	// carol has no ratings: present, scored 0, not dropped.
	if got[2].AuthorPubkey != "carol" || got[2].WoTScore != 0 {
		t.Fatalf("Trending[2] = %+v, want carol present at 0", got[2])
	}
}

func TestWiki_LibrarySaveThenListThenUnsaveRoundTrips(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Wiki().SaveLibraryEntry(ctx, "alice", "go-basics", 500); err != nil {
		t.Fatalf("SaveLibraryEntry: %v", err)
	}
	// A second save of the same article is a no-op, keeping the original
	// savedAt rather than bumping it.
	if err := store.Wiki().SaveLibraryEntry(ctx, "alice", "go-basics", 999); err != nil {
		t.Fatalf("SaveLibraryEntry (dup): %v", err)
	}

	saved, err := store.Wiki().ListLibrarySaved(ctx)
	if err != nil {
		t.Fatalf("ListLibrarySaved: %v", err)
	}
	if len(saved) != 1 || saved[0].AuthorPubkey != "alice" || saved[0].DTag != "go-basics" {
		t.Fatalf("ListLibrarySaved = %+v, want exactly (alice, go-basics)", saved)
	}
	if saved[0].SavedAt != 500 {
		t.Fatalf("ListLibrarySaved[0].SavedAt = %d, want 500 (first save wins)", saved[0].SavedAt)
	}

	if err := store.Wiki().DeleteLibraryEntry(ctx, "alice", "go-basics"); err != nil {
		t.Fatalf("DeleteLibraryEntry: %v", err)
	}
	saved, err = store.Wiki().ListLibrarySaved(ctx)
	if err != nil {
		t.Fatalf("ListLibrarySaved after delete: %v", err)
	}
	if len(saved) != 0 {
		t.Fatalf("ListLibrarySaved after delete = %+v, want empty", saved)
	}
}

func TestWiki_LibraryResolvesTheLatestRevisionForASavedArticle(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, r := range []repository.WikiRevision{
		testRevision("a1", "alice", "go-basics", 100),
		testRevision("a2", "alice", "go-basics", 200),
	} {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}
	if err := store.Wiki().SaveLibraryEntry(ctx, "alice", "go-basics", 500); err != nil {
		t.Fatalf("SaveLibraryEntry: %v", err)
	}

	saved, err := store.Wiki().ListLibrarySaved(ctx)
	if err != nil {
		t.Fatalf("ListLibrarySaved: %v", err)
	}
	if len(saved) != 1 || saved[0].Revision == nil || saved[0].Revision.ID != "a2" {
		t.Fatalf("ListLibrarySaved[0] = %+v, want latest revision a2", saved)
	}
}

func TestWiki_LibraryAuthoredGroupsMultipleRevisionsIntoOneEntry(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, r := range []repository.WikiRevision{
		testRevision("a1", "me", "go-basics", 100),
		testRevision("a2", "me", "go-basics", 200),
		testRevision("b1", "me", "rust-basics", 150),
		testRevision("c1", "someone-else", "nix", 999),
	} {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}

	authored, err := store.Wiki().ListLibraryAuthored(ctx, "me")
	if err != nil {
		t.Fatalf("ListLibraryAuthored: %v", err)
	}
	if len(authored) != 2 {
		t.Fatalf("ListLibraryAuthored len = %d, want 2 (one per article I authored): %+v", len(authored), authored)
	}
	// Most recently revised first: go-basics (200) ahead of rust-basics (150).
	if authored[0].DTag != "go-basics" || authored[0].Revision == nil || authored[0].Revision.ID != "a2" {
		t.Fatalf("ListLibraryAuthored[0] = %+v, want go-basics at latest revision a2", authored[0])
	}
	if authored[1].DTag != "rust-basics" || authored[1].Revision == nil || authored[1].Revision.ID != "b1" {
		t.Fatalf("ListLibraryAuthored[1] = %+v, want rust-basics at latest revision b1", authored[1])
	}
}

// ─── endorsements (ticket 19 group B) ────────────────────────────────────────

func TestWiki_EndorsementLatestVerdictPerLabelerWins(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	rev := testRevision("r1", "alice", "go-basics", 100)
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	// Bob endorses at t=1, then debunks at t=2: the later verdict wins,
	// not both counted.
	for _, e := range []repository.WikiEndorsement{
		{RevisionID: "r1", LabelerPubkey: "bob", Verdict: "endorse", Reason: "solid", CreatedAt: 100},
		{RevisionID: "r1", LabelerPubkey: "bob", Verdict: "debunk", Reason: "on reflection", CreatedAt: 200},
	} {
		if err := store.Wiki().SaveEndorsement(ctx, e); err != nil {
			t.Fatalf("SaveEndorsement: %v", err)
		}
	}
	// Carol endorses once, at t=1.
	if err := store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: "r1", LabelerPubkey: "carol", Verdict: "endorse", Reason: "", CreatedAt: 100,
	}); err != nil {
		t.Fatalf("SaveEndorsement: %v", err)
	}

	counts, err := store.Wiki().EndorsementCounts(ctx, "r1")
	if err != nil {
		t.Fatalf("EndorsementCounts: %v", err)
	}
	if counts.Endorse != 1 || counts.Debunk != 1 {
		t.Fatalf("counts = %+v, want 1 endorse (carol) + 1 debunk (bob's latest)", counts)
	}

	// A stale replay of bob's earlier endorse cannot resurrect it.
	if err := store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: "r1", LabelerPubkey: "bob", Verdict: "endorse", Reason: "stale replay", CreatedAt: 50,
	}); err != nil {
		t.Fatalf("SaveEndorsement stale: %v", err)
	}
	counts, err = store.Wiki().EndorsementCounts(ctx, "r1")
	if err != nil {
		t.Fatalf("EndorsementCounts after stale: %v", err)
	}
	if counts.Endorse != 1 || counts.Debunk != 1 {
		t.Fatalf("counts after stale = %+v, want unchanged 1/1", counts)
	}
}

func TestWiki_EndorsementScopeSurvivesReopenAndLatestReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wiki.db")
	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: "r1", LabelerPubkey: "bob", Verdict: "endorse", CreatedAt: 100,
	}); err != nil {
		t.Fatal(err)
	}
	passage := repository.WikiEndorsement{
		RevisionID: "r1", LabelerPubkey: "bob", Verdict: "debunk", Reason: "line two", StartLine: 2, EndLine: 3, CreatedAt: 200,
	}
	if err := store.Wiki().SaveEndorsement(ctx, passage); err != nil {
		t.Fatal(err)
	}
	// A stale whole-version replay cannot displace the newer scoped judgment.
	if err := store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: "r1", LabelerPubkey: "bob", Verdict: "endorse", CreatedAt: 150,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = sqlstore.NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	got, err := store.Wiki().Endorsement(ctx, "r1", "bob")
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != "debunk" || got.StartLine != 2 || got.EndLine != 3 || got.CreatedAt != 200 {
		t.Fatalf("reopened endorsement = %+v, want line 2..3 debunk at t=200", got)
	}
	counts, err := store.Wiki().EndorsementCounts(ctx, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if counts.Endorse != 0 || counts.Debunk != 0 {
		t.Fatalf("passage entered whole-version tally: %+v", counts)
	}
}

func TestWiki_EndorsementLegacyRowsMigrateAsWholeVersionWithoutDataLoss(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE wiki_endorsements (
		revision_id TEXT NOT NULL,
		labeler_pubkey TEXT NOT NULL,
		verdict TEXT NOT NULL CHECK(verdict IN ('endorse', 'debunk')),
		reason TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		PRIMARY KEY (revision_id, labeler_pubkey)
	);
	INSERT INTO wiki_endorsements (revision_id, labeler_pubkey, verdict, reason, created_at)
	VALUES ('legacy-revision', 'legacy-labeler', 'endorse', 'keep this reason', 123);`)
	if err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := sqlstore.NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	got, err := store.Wiki().Endorsement(context.Background(), "legacy-revision", "legacy-labeler")
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != "endorse" || got.Reason != "keep this reason" || got.CreatedAt != 123 || got.StartLine != 0 || got.EndLine != 0 {
		t.Fatalf("migrated legacy endorsement = %+v, want original row with zero scope", got)
	}
}

func TestWiki_EndorsementCountsForUnknownRevisionIsZeroZero(t *testing.T) {
	store := openTestStore(t)

	counts, err := store.Wiki().EndorsementCounts(context.Background(), "never-seen")
	if err != nil {
		t.Fatalf("EndorsementCounts: %v", err)
	}
	if counts.Endorse != 0 || counts.Debunk != 0 {
		t.Fatalf("counts = %+v, want 0/0", counts)
	}
}

// ─── backlinks (ticket 19 group B) ───────────────────────────────────────────

func TestWiki_BacklinksListForksAndWikilinks(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	revs := []repository.WikiRevision{
		testRevision("t1", "alice", "go-basics", 100),
		testRevision("t2", "alice", "go-basics", 200),
		// Bob forked alice's t1.
		{ID: "f1", DTag: "go-basics", Title: "bob's fork", Content: "fork of t1", AuthorPubkey: "bob", CreatedAt: 150, ForkOf: "t1", RawEvent: []byte(`{"id":"f1"}`)},
		// Carol's unrelated article wikilinks to [[go-basics]].
		{ID: "c1", DTag: "nix", Title: "carol on nix", Content: "see also [[go-basics]]", AuthorPubkey: "carol", CreatedAt: 300, RawEvent: []byte(`{"id":"c1"}`)},
		// Dan's article mentions the d_tag without brackets — not a wikilink.
		{ID: "d1", DTag: "zig", Title: "dan on zig", Content: "go-basics is a fine tag", AuthorPubkey: "dan", CreatedAt: 300, RawEvent: []byte(`{"id":"d1"}`)},
	}
	for _, r := range revs {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}

	links, err := store.Wiki().Backlinks(ctx, "alice", "go-basics")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("Backlinks len = %d, want 2 (bob's fork + carol's wikilink): %+v", len(links), links)
	}
	var fork, wikilink bool
	for _, l := range links {
		switch {
		case l.AuthorPubkey == "bob" && l.DTag == "go-basics" && l.Kind == "fork":
			fork = true
		case l.AuthorPubkey == "carol" && l.DTag == "nix" && l.Kind == "wikilink":
			wikilink = true
		}
	}
	if !fork || !wikilink {
		t.Fatalf("Backlinks = %+v, want one fork and one wikilink entry", links)
	}
}

func TestWiki_BacklinksExcludesSelfForks(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Alice's own second revision forked her own first: her own lineage,
	// not a backlink from someone else.
	revs := []repository.WikiRevision{
		testRevision("a1", "alice", "go-basics", 100),
		{ID: "a2", DTag: "go-basics", Title: "rework", Content: "v2", AuthorPubkey: "alice", CreatedAt: 200, ForkOf: "a1", RawEvent: []byte(`{"id":"a2"}`)},
	}
	for _, r := range revs {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}

	links, err := store.Wiki().Backlinks(ctx, "alice", "go-basics")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(links) != 0 {
		t.Fatalf("Backlinks = %+v, want empty (own forks are not backlinks)", links)
	}
}

func TestWiki_MergeResponseLatestPerResponderWins(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Wiki().SaveMergeResponse(ctx, repository.WikiMergeResponse{
		MergeRequestID: "mr-1", ResponderPubkey: "alice", Verdict: "accept", CreatedAt: 100,
	}); err != nil {
		t.Fatalf("SaveMergeResponse: %v", err)
	}
	// Same (mr, responder) with an older timestamp: the stale replay is
	// ignored, not resurrected.
	if err := store.Wiki().SaveMergeResponse(ctx, repository.WikiMergeResponse{
		MergeRequestID: "mr-1", ResponderPubkey: "alice", Verdict: "reject", CreatedAt: 50,
	}); err != nil {
		t.Fatalf("SaveMergeResponse (stale): %v", err)
	}
	got, err := store.Wiki().MergeResponse(ctx, "mr-1", "alice")
	if err != nil {
		t.Fatalf("MergeResponse: %v", err)
	}
	if got.Verdict != "accept" {
		t.Fatalf("verdict after stale replay = %q, want accept", got.Verdict)
	}

	// A newer response replaces the older one.
	if err := store.Wiki().SaveMergeResponse(ctx, repository.WikiMergeResponse{
		MergeRequestID: "mr-1", ResponderPubkey: "alice", Verdict: "reject", CreatedAt: 200,
	}); err != nil {
		t.Fatalf("SaveMergeResponse (newer): %v", err)
	}
	got, err = store.Wiki().MergeResponse(ctx, "mr-1", "alice")
	if err != nil {
		t.Fatalf("MergeResponse: %v", err)
	}
	if got.Verdict != "reject" {
		t.Fatalf("verdict after newer response = %q, want reject", got.Verdict)
	}

	// A different responder is a different row, never Alice's verdict.
	if err := store.Wiki().SaveMergeResponse(ctx, repository.WikiMergeResponse{
		MergeRequestID: "mr-1", ResponderPubkey: "carol", Verdict: "accept", CreatedAt: 300,
	}); err != nil {
		t.Fatalf("SaveMergeResponse (carol): %v", err)
	}
	got, err = store.Wiki().MergeResponse(ctx, "mr-1", "alice")
	if err != nil {
		t.Fatalf("MergeResponse (alice after carol): %v", err)
	}
	if got.Verdict != "reject" {
		t.Fatalf("alice's verdict after carol responded = %q, want reject", got.Verdict)
	}

	if _, err := store.Wiki().MergeResponse(ctx, "mr-1", "nobody"); err != repository.ErrNotFound {
		t.Fatalf("MergeResponse for unknown responder err = %v, want ErrNotFound", err)
	}
}

func TestWiki_MergeRequestInboxHalves(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// wiki_merge_requests has FK constraints on its revision ids, so the
	// referenced revisions must exist first.
	for _, r := range []repository.WikiRevision{
		testRevision("a1", "alice", "go-basics", 100),
		testRevision("b1", "bob", "bobs-go-basics", 150),
		testRevision("b2", "bob", "bobs-other", 150),
		testRevision("c1", "carol", "other", 100),
		testRevision("e1", "erin", "erins-go-basics", 150),
	} {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}

	for _, m := range []repository.WikiMergeRequest{
		{ID: "mr-1", TargetAuthorPubkey: "alice", TargetDTag: "go-basics", BaseRevisionID: "a1", ProposedRevisionID: "b1", Message: "first", ProposerPubkey: "bob", CreatedAt: 100},
		{ID: "mr-2", TargetAuthorPubkey: "carol", TargetDTag: "other", BaseRevisionID: "c1", ProposedRevisionID: "b2", Message: "second", ProposerPubkey: "bob", CreatedAt: 200},
		{ID: "mr-3", TargetAuthorPubkey: "alice", TargetDTag: "go-basics", BaseRevisionID: "a1", ProposedRevisionID: "e1", Message: "third", ProposerPubkey: "erin", CreatedAt: 300},
	} {
		if err := store.Wiki().SaveMergeRequest(ctx, m); err != nil {
			t.Fatalf("SaveMergeRequest %s: %v", m.ID, err)
		}
	}

	incoming, err := store.Wiki().ListMergeRequestsTargetingAuthor(ctx, "alice", 100, 0)
	if err != nil {
		t.Fatalf("ListMergeRequestsTargetingAuthor: %v", err)
	}
	if len(incoming) != 2 || incoming[0].ID != "mr-3" || incoming[1].ID != "mr-1" {
		t.Fatalf("alice's incoming = %+v, want [mr-3 mr-1] newest first", incoming)
	}

	outgoing, err := store.Wiki().ListMergeRequestsByProposer(ctx, "bob", 100, 0)
	if err != nil {
		t.Fatalf("ListMergeRequestsByProposer: %v", err)
	}
	if len(outgoing) != 2 || outgoing[0].ID != "mr-2" || outgoing[1].ID != "mr-1" {
		t.Fatalf("bob's outgoing = %+v, want [mr-2 mr-1] newest first", outgoing)
	}

	got, err := store.Wiki().GetMergeRequest(ctx, "mr-2")
	if err != nil {
		t.Fatalf("GetMergeRequest: %v", err)
	}
	if got.Message != "second" || got.TargetAuthorPubkey != "carol" {
		t.Fatalf("GetMergeRequest = %+v, want mr-2's row", got)
	}
	if _, err := store.Wiki().GetMergeRequest(ctx, "missing"); err != repository.ErrNotFound {
		t.Fatalf("GetMergeRequest(missing) err = %v, want ErrNotFound", err)
	}
}

func TestWiki_PostContextRoundTripAndReattach(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	rev := testRevision("r1", "alice", "go-basics", 100)
	if err := store.Wiki().SaveRevision(ctx, rev); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}
	later := testRevision("r2", "alice", "go-basics", 200)
	if err := store.Wiki().SaveRevision(ctx, later); err != nil {
		t.Fatalf("SaveRevision: %v", err)
	}

	// Attach r1, then re-attach r2: latest-per-(post, attacher) replaces,
	// and the card keeps showing the exact referenced revision.
	for i, r := range []repository.WikiRevision{rev, later} {
		if err := store.Notes().SavePostContext(ctx, repository.PostWikiContext{
			PostID: "p1", AttacherPubkey: "alice", AuthorPubkey: "alice",
			DTag: "go-basics", RevisionID: r.ID, AttachedAt: int64(100 + i),
		}); err != nil {
			t.Fatalf("SavePostContext (%s): %v", r.ID, err)
		}
	}

	contexts, err := store.Notes().ListPostContext(ctx, "p1")
	if err != nil {
		t.Fatalf("ListPostContext: %v", err)
	}
	if len(contexts) != 1 {
		t.Fatalf("contexts = %+v, want the one (replaced) attachment", contexts)
	}
	if contexts[0].RevisionID != "r2" {
		t.Fatalf("revision after re-attach = %q, want r2 (the re-attached one)", contexts[0].RevisionID)
	}
	if contexts[0].Revision == nil || contexts[0].Revision.ID != "r2" {
		t.Fatalf("joined revision = %+v, want r2's row", contexts[0].Revision)
	}

	// A reference to a revision the node doesn't hold (LEFT JOIN miss):
	// the reference survives, Revision is nil.
	if err := store.Notes().SavePostContext(ctx, repository.PostWikiContext{
		PostID: "p2", AttacherPubkey: "alice", AuthorPubkey: "bob",
		DTag: "unfetched", RevisionID: "r-missing", AttachedAt: 100,
	}); err != nil {
		t.Fatalf("SavePostContext (p2): %v", err)
	}
	contexts, err = store.Notes().ListPostContext(ctx, "p2")
	if err != nil {
		t.Fatalf("ListPostContext (p2): %v", err)
	}
	if len(contexts) != 1 || contexts[0].Revision != nil {
		t.Fatalf("orphaned reference = %+v, want one entry with nil Revision", contexts)
	}

	// (ADR 0035.) A stale wire replay must not resurrect a replaced
	// attachment: r1's old row, replayed after r2 took the address, is
	// ignored by the attached_at guard.
	if err := store.Notes().SavePostContext(ctx, repository.PostWikiContext{
		PostID: "p1", AttacherPubkey: "alice", AuthorPubkey: "alice",
		DTag: "go-basics", RevisionID: "r1", AttachedAt: 100,
	}); err != nil {
		t.Fatalf("SavePostContext (stale replay): %v", err)
	}
	if contexts, err := store.Notes().ListPostContext(ctx, "p1"); err != nil ||
		len(contexts) != 1 || contexts[0].RevisionID != "r2" {
		t.Fatalf("after stale replay contexts = %+v (err %v), want r2 still", contexts, err)
	}

	// The guard is >=, not the community note's strict >: on a
	// same-second tie last arrival wins, so the attacher's own echo (the
	// same timestamp as the handler's save) and a same-second re-attach
	// both land instead of silently diverging from the other nodes.
	if err := store.Notes().SavePostContext(ctx, repository.PostWikiContext{
		PostID: "p1", AttacherPubkey: "alice", AuthorPubkey: "alice",
		DTag: "go-basics", RevisionID: "r1", AttachedAt: 101,
	}); err != nil {
		t.Fatalf("SavePostContext (same-second tie): %v", err)
	}
	if contexts, err := store.Notes().ListPostContext(ctx, "p1"); err != nil ||
		len(contexts) != 1 || contexts[0].RevisionID != "r1" {
		t.Fatalf("after same-second re-attach contexts = %+v (err %v), want r1", contexts, err)
	}

	// (ADR 0035.) A pinned revision that belongs to a different article
	// than the attacher named renders no card: the join demands the
	// revision be owned by exactly the (author, dTag) claimed.
	if err := store.Notes().SavePostContext(ctx, repository.PostWikiContext{
		PostID: "p3", AttacherPubkey: "mallory", AuthorPubkey: "carol",
		DTag: "someone-elses", RevisionID: "r1", AttachedAt: 100,
	}); err != nil {
		t.Fatalf("SavePostContext (forged triple): %v", err)
	}
	if contexts, err := store.Notes().ListPostContext(ctx, "p3"); err != nil ||
		len(contexts) != 1 || contexts[0].Revision != nil {
		t.Fatalf("forged triple = %+v (err %v), want one entry with nil Revision", contexts, err)
	}
}

// TestWiki_SearchTieBreaksDeterministicallyOnID pins the by-construction
// rewrite: two revisions of ONE article in the same second (a created_at
// tie) must serve exactly the id-DESC row, not whichever row SQLite
// encountered first under the old GROUP BY + bare-columns shape. Same
// shape as TestWiki_ListByDTag's own tie pin, on the search path.
func TestWiki_SearchTieBreaksDeterministicallyOnID(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	mk := func(id, author, dTag, title, body string, ts int64) repository.WikiRevision {
		return repository.WikiRevision{
			ID: id, DTag: dTag, Title: title, Content: body,
			AuthorPubkey: author, CreatedAt: ts,
			RawEvent: []byte(`{"id":"` + id + `"}`),
		}
	}
	// One article, two revisions at the SAME created_at, both matching
	// the query. The id-DESC pick is rev-b.
	for _, r := range []repository.WikiRevision{
		mk("rev-a", "alice", "go-intro", "golang basics", "intro to golang", 100),
		mk("rev-b", "alice", "go-intro", "golang basics v2", "intro to golang, revised", 100),
		// A different article by the same author also matching: must
		// still appear exactly once.
		mk("other-1", "alice", "go-adv", "golang advanced", "advanced golang", 200),
	} {
		if err := store.Wiki().SaveRevision(ctx, r); err != nil {
			t.Fatalf("SaveRevision %s: %v", r.ID, err)
		}
	}

	got, err := store.Wiki().Search(ctx, "golang", 50)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if len(ids) != 2 {
		t.Fatalf("Search ids = %v, want exactly one row per article (2), not one per revision", ids)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	if !seen["rev-b"] {
		t.Fatalf("Search ids = %v, want rev-b (the id-DESC pick of the tied pair)", ids)
	}
	if seen["rev-a"] {
		t.Fatalf("Search ids = %v, must not serve both rows of a tied pair", ids)
	}
	if !seen["other-1"] {
		t.Fatalf("Search ids = %v, want the other article too", ids)
	}
}

// TestWiki_ResolutionChangeOnlyWrites pins the kind 8822 storage guard
// (ADR 0034): only a change of honored revision writes, and only when
// the event is newer — a stale replay cannot flip a resolution back.
func TestWiki_ResolutionChangeOnlyWrites(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	save := func(revisionID string, at int64) {
		t.Helper()
		if err := store.Wiki().SaveResolution(ctx, repository.WikiResolution{
			ResolverPubkey: "carol", AuthorPubkey: "alice", DTag: "atlas",
			RevisionID: revisionID, ResolvedAt: at,
		}); err != nil {
			t.Fatalf("SaveResolution(%s, %d): %v", revisionID, at, err)
		}
	}
	get := func() repository.WikiResolution {
		t.Helper()
		res, err := store.Wiki().GetResolution(ctx, "carol", "alice", "atlas")
		if err != nil {
			t.Fatalf("GetResolution: %v", err)
		}
		return res
	}

	save("r1", 100)
	if res := get(); res.RevisionID != "r1" || res.ResolvedAt != 100 {
		t.Fatalf("resolution = %+v, want r1@100", res)
	}
	// Same revision replayed: no write, the timestamp stands.
	save("r1", 200)
	if res := get(); res.ResolvedAt != 100 {
		t.Fatalf("same-revision replay rewrote resolved_at: %+v", res)
	}
	// A change to a new revision, newer event: writes.
	save("r2", 200)
	if res := get(); res.RevisionID != "r2" || res.ResolvedAt != 200 {
		t.Fatalf("resolution = %+v, want r2@200", res)
	}
	// A stale replay of the older resolution cannot flip it back.
	save("r1", 150)
	if res := get(); res.RevisionID != "r2" {
		t.Fatalf("stale replay flipped resolution back: %+v", res)
	}

	// The DAG read lists the resolver's current row only.
	rows, err := store.Wiki().ListResolutionsByArticle(ctx, "alice", "atlas", 100, 0)
	if err != nil {
		t.Fatalf("ListResolutionsByArticle: %v", err)
	}
	if len(rows) != 1 || rows[0].RevisionID != "r2" || rows[0].ResolverPubkey != "carol" {
		t.Fatalf("resolutions = %+v, want one row: carol -> r2", rows)
	}
}
