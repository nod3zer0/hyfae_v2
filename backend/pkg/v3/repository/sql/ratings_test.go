package sql_test

import (
	"context"
	"errors"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestRatings_SaveThenGetRoundTrips(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}

	rt := repository.Rating{
		PostID:       "p1",
		RaterPubkey:  "rater1",
		AuthorPubkey: "author-p1",
		Agreement:    0.5,
		Quality:      0.8,
		CreatedAt:    100,
		// Empty source is normalized to compass at the store boundary, so
		// the round-trip reads it back as an explicit compass row.
		Source: repository.RatingSourceCompass,
	}
	if err := store.Ratings().Save(ctx, rt); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Ratings().Get(ctx, "p1", "rater1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != rt {
		t.Fatalf("Get = %+v, want %+v", got, rt)
	}
}

// TestRatings_DerivedSourceRoundTrips proves the implicit-endorsement
// spec's source column survives the save/get path for derived rows too
// (repost/reaction), not just the default compass normalization.
func TestRatings_DerivedSourceRoundTrips(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNote("p2", 100)); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}

	rt := repository.Rating{
		PostID:       "p2",
		RaterPubkey:  "rater1",
		AuthorPubkey: "author-p2",
		Agreement:    1,
		Quality:      0.5,
		CreatedAt:    101,
		Source:       repository.RatingSourceRepost,
	}
	if err := store.Ratings().Save(ctx, rt); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Ratings().Get(ctx, "p2", "rater1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != rt {
		t.Fatalf("Get = %+v, want %+v", got, rt)
	}
}

func TestRatings_SummaryForPostsBatchesAcrossPosts(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	for _, n := range []string{"p1", "p2", "p3"} {
		if err := store.Notes().Save(ctx, testNote(n, 100)); err != nil {
			t.Fatalf("Notes().Save %s: %v", n, err)
		}
	}

	// p1 has two ratings; p2 has one; p3 has none.
	mustRate := func(postID, rater string, quality, agreement float64) {
		if err := store.Ratings().Save(ctx, repository.Rating{
			PostID: postID, RaterPubkey: rater, AuthorPubkey: "author",
			Quality: quality, Agreement: agreement, CreatedAt: 100,
		}); err != nil {
			t.Fatalf("Save rating: %v", err)
		}
	}
	mustRate("p1", "r1", 1.0, 1.0)
	mustRate("p1", "r2", 0.5, -0.5)
	mustRate("p2", "r1", 0.2, 0.0)

	got, err := store.Ratings().SummaryForPosts(ctx, []string{"p1", "p2", "p3"})
	if err != nil {
		t.Fatalf("SummaryForPosts: %v", err)
	}

	s1, ok := got["p1"]
	if !ok {
		t.Fatalf("summary for p1 missing")
	}
	if s1.NumRaters != 2 {
		t.Errorf("p1.NumRaters = %d, want 2", s1.NumRaters)
	}
	if s1.AvgQuality != 0.75 {
		t.Errorf("p1.AvgQuality = %v, want 0.75", s1.AvgQuality)
	}
	if s1.AvgAgreement != 0.25 {
		t.Errorf("p1.AvgAgreement = %v, want 0.25", s1.AvgAgreement)
	}

	s2, ok := got["p2"]
	if !ok || s2.NumRaters != 1 || s2.AvgQuality != 0.2 || s2.AvgAgreement != 0.0 {
		t.Errorf("summary for p2 = %+v, want {1, 0.2, 0.0}", s2)
	}
	if _, present := got["p3"]; present {
		t.Errorf("summary for p3 present, want absent — nobody rated p3")
	}
}

func TestRatings_RevisingYourOwnRatingChangesTheSummary(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100)); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}
	save := func(q, a float64) {
		if err := store.Ratings().Save(ctx, repository.Rating{
			PostID: "p1", RaterPubkey: "r1", AuthorPubkey: "author",
			Quality: q, Agreement: a, CreatedAt: 100,
		}); err != nil {
			t.Fatalf("Save rating: %v", err)
		}
	}
	save(1.0, 1.0)
	save(0.0, -1.0) // the rater revises their own rating
	got, err := store.Ratings().SummaryForPosts(ctx, []string{"p1"})
	if err != nil {
		t.Fatalf("SummaryForPosts: %v", err)
	}
	// Both rater counting and averaging must see the latest — the old value
	// is gone, not blended.
	if got["p1"].NumRaters != 1 || got["p1"].AvgQuality != 0.0 || got["p1"].AvgAgreement != -1.0 {
		t.Errorf("summary = %+v, want {1, 0.0, -1.0} (revised rating wins)", got["p1"])
	}
}

func TestRatings_GetOnAbsentRatingReturnsErrNotFound(t *testing.T) {
	store := openTestStore(t)
	_, err := store.Ratings().Get(context.Background(), "nobody", "nobody")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("error = %v, want repository.ErrNotFound", err)
	}
}

func TestRatings_SaveOverwritesTheRatersPriorRatingOfTheSamePost(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNote("p1", 100, "golang")); err != nil {
		t.Fatalf("Notes().Save: %v", err)
	}

	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p1", RaterPubkey: "rater1", AuthorPubkey: "a", Agreement: -1, Quality: 0.1, CreatedAt: 1}); err != nil {
		t.Fatalf("Save (initial): %v", err)
	}
	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p1", RaterPubkey: "rater1", AuthorPubkey: "a", Agreement: 1, Quality: 0.9, CreatedAt: 2}); err != nil {
		t.Fatalf("Save (update): %v", err)
	}

	got, err := store.Ratings().Get(ctx, "p1", "rater1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Quality != 0.9 || got.Agreement != 1 {
		t.Fatalf("Get = %+v, want the updated rating, not a second row", got)
	}
}

func TestRatings_QualityHistoryForAuthorTagRowsCarryQualityAndTimestamps(t *testing.T) {
	// Ticket 08 replaced the pooled (avg, n) summary with the per-row
	// history — forgetting decays each rating from its own timestamp,
	// so the recompute reads rows, not averages. Same fixtures as the
	// old average test: p1/p2 tagged golang, p3 rust-only and excluded.
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Notes().Save(ctx, testNoteByAuthor("p1", "author", 100, "golang")); err != nil {
		t.Fatalf("Save note: %v", err)
	}
	if err := store.Notes().Save(ctx, testNoteByAuthor("p2", "author", 200, "golang")); err != nil {
		t.Fatalf("Save note: %v", err)
	}
	if err := store.Notes().Save(ctx, testNoteByAuthor("p3", "author", 300, "rust")); err != nil {
		t.Fatalf("Save note: %v", err)
	}

	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p1", RaterPubkey: "rater1", AuthorPubkey: "author", Quality: 1.0, CreatedAt: 1}); err != nil {
		t.Fatalf("Save rating: %v", err)
	}
	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p2", RaterPubkey: "rater1", AuthorPubkey: "author", Quality: 0.0, CreatedAt: 2}); err != nil {
		t.Fatalf("Save rating: %v", err)
	}
	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p3", RaterPubkey: "rater1", AuthorPubkey: "author", Quality: 0.0, CreatedAt: 3}); err != nil {
		t.Fatalf("Save rating: %v", err)
	}

	history, err := store.Ratings().QualityHistoryForAuthorTag(ctx, "rater1", "author", "golang")
	if err != nil {
		t.Fatalf("QualityHistoryForAuthorTag: %v", err)
	}
	want := []repository.QualityPoint{{Quality: 1.0, CreatedAt: 1}, {Quality: 0.0, CreatedAt: 2}}
	if len(history) != len(want) {
		t.Fatalf("history = %+v, want %d rows (p3's rust-only rating excluded)", history, len(want))
	}
	for i, p := range history {
		if p != want[i] {
			t.Fatalf("history[%d] = %+v, want %+v (oldest first)", i, p, want[i])
		}
	}
}

func TestRatings_QualityHistoryForAuthorTagWithNoRatingsReturnsEmpty(t *testing.T) {
	store := openTestStore(t)
	history, err := store.Ratings().QualityHistoryForAuthorTag(context.Background(), "rater1", "nobody", "golang")
	if err != nil {
		t.Fatalf("QualityHistoryForAuthorTag: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("history = %+v, want empty", history)
	}
}

func TestRatings_QualityHistoryIsScopedToTheRequestedRater(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Notes().Save(ctx, testNoteByAuthor("p1", "author", 100, "golang")); err != nil {
		t.Fatalf("Save note: %v", err)
	}
	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p1", RaterPubkey: "rater1", AuthorPubkey: "author", Quality: 1.0, CreatedAt: 1}); err != nil {
		t.Fatalf("Save rating: %v", err)
	}
	if err := store.Ratings().Save(ctx, repository.Rating{PostID: "p1", RaterPubkey: "rater2", AuthorPubkey: "author", Quality: 0.0, CreatedAt: 2}); err != nil {
		t.Fatalf("Save rating: %v", err)
	}

	history, err := store.Ratings().QualityHistoryForAuthorTag(ctx, "rater1", "author", "golang")
	if err != nil {
		t.Fatalf("QualityHistoryForAuthorTag: %v", err)
	}
	if len(history) != 1 || history[0].Quality != 1.0 {
		t.Fatalf("rater1's history = %+v, want exactly their own one rating (rater2's must not count)", history)

	}
}

// testNoteByAuthor is testNote with an explicit author, for rating tests
// that need multiple posts by the same author.
func testNoteByAuthor(id, author string, ts int64, tags ...string) network.Note {
	n := testNote(id, ts, tags...)
	n.Author = social.Contact{Node: social.NewNode(author, "")}
	return n
}

func TestRatings_ListByRaterJoinsExcerptAndTagsNewestFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Two rated posts by different authors, plus one by someone else that
	// this rater never touched — the history must show exactly self's
	// own rows, newest first, each carrying what was rated.
	if err := store.Notes().Save(ctx, testNote("old", 100, "mycology")); err != nil {
		t.Fatalf("Notes().Save old: %v", err)
	}
	if err := store.Notes().Save(ctx, testNote("new", 200, "mycology", "golang")); err != nil {
		t.Fatalf("Notes().Save new: %v", err)
	}
	if err := store.Notes().Save(ctx, testNoteByAuthor("other", "someone-else", 300, "golang")); err != nil {
		t.Fatalf("Notes().Save other: %v", err)
	}
	for _, rt := range []repository.Rating{
		{PostID: "old", RaterPubkey: "self", AuthorPubkey: "author-old", Agreement: 0.2, Quality: 0.4, CreatedAt: 100},
		{PostID: "new", RaterPubkey: "self", AuthorPubkey: "author-new", Agreement: -0.5, Quality: 0.9, CreatedAt: 200},
		{PostID: "other", RaterPubkey: "stranger", AuthorPubkey: "someone-else", Agreement: 1, Quality: 1, CreatedAt: 300},
	} {
		if err := store.Ratings().Save(ctx, rt); err != nil {
			t.Fatalf("Save %+v: %v", rt, err)
		}
	}

	got, err := store.Ratings().ListByRater(ctx, "self", "", 100)
	if err != nil {
		t.Fatalf("ListByRater: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ListByRater returned %d rows, want 2 (only self's own): %+v", len(got), got)
	}
	if got[0].PostID != "new" || got[1].PostID != "old" {
		t.Fatalf("rows not newest-first: got [%s, %s], want [new, old]", got[0].PostID, got[1].PostID)
	}
	if got[0].Excerpt != "content of new" {
		t.Fatalf("new row excerpt = %q, want %q", got[0].Excerpt, "content of new")
	}
	// group_concat order isn't the note's own tag order — compare as a set.
	tagSet := map[string]bool{}
	for _, tag := range got[0].Tags {
		tagSet[tag] = true
	}
	if len(got[0].Tags) != 2 || !tagSet["mycology"] || !tagSet["golang"] {
		t.Fatalf("new row tags = %v, want {mycology, golang}", got[0].Tags)
	}

	// The per-person filter narrows to one ratee's rows only.
	onlyOld, err := store.Ratings().ListByRater(ctx, "self", "author-old", 100)
	if err != nil {
		t.Fatalf("ListByRater filtered: %v", err)
	}
	if len(onlyOld) != 1 || onlyOld[0].PostID != "old" {
		t.Fatalf("filtered rows = %+v, want exactly [old]", onlyOld)
	}
}

func TestRatings_AvgAgreementByTagAuthorGroupsPerTagPerAuthor(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Two posts by author-a under golang (+0.5, -0.5 -> avg 0), one by
	// author-b under golang (+1), one by author-a under mycology (+0.8):
	// the per-(tag, author) grouping must keep the tags apart. A
	// derived (repost) row and a stranger's row must not count --
	// self's own stated values only, the stance model's whole privacy
	// stance (ADR 0033).
	for _, n := range []network.Note{
		testNoteByAuthor("a1", "author-a", 100, "golang"),
		testNoteByAuthor("a2", "author-a", 110, "golang"),
		testNoteByAuthor("b1", "author-b", 120, "golang"),
		testNoteByAuthor("a3", "author-a", 130, "mycology"),
		testNoteByAuthor("a4", "author-a", 140, "golang"),
	} {
		if err := store.Notes().Save(ctx, n); err != nil {
			t.Fatalf("Notes().Save: %v", err)
		}
	}
	for _, rt := range []repository.Rating{
		{PostID: "a1", RaterPubkey: "self", AuthorPubkey: "author-a", Agreement: 0.5, Quality: 0.5, CreatedAt: 100},
		{PostID: "a2", RaterPubkey: "self", AuthorPubkey: "author-a", Agreement: -0.5, Quality: 0.5, CreatedAt: 110},
		{PostID: "b1", RaterPubkey: "self", AuthorPubkey: "author-b", Agreement: 1.0, Quality: 0.5, CreatedAt: 120},
		{PostID: "a3", RaterPubkey: "self", AuthorPubkey: "author-a", Agreement: 0.8, Quality: 0.5, CreatedAt: 130},
		{PostID: "a4", RaterPubkey: "self", AuthorPubkey: "author-a", Agreement: 1.0, Quality: 0.5, CreatedAt: 140, Source: repository.RatingSourceRepost},
		{PostID: "a1", RaterPubkey: "stranger", AuthorPubkey: "author-a", Agreement: -1.0, Quality: 0.5, CreatedAt: 150},
	} {
		if err := store.Ratings().Save(ctx, rt); err != nil {
			t.Fatalf("Save %+v: %v", rt, err)
		}
	}

	got, err := store.Ratings().AvgAgreementByTagAuthor(ctx, "self")
	if err != nil {
		t.Fatalf("AvgAgreementByTagAuthor: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("tags = %v, want exactly golang and mycology", got)
	}
	if v := got["golang"]["author-a"]; v != 0 {
		t.Errorf("golang/author-a = %f, want 0 (average of +0.5 and -0.5)", v)
	}
	if v := got["golang"]["author-b"]; v != 1 {
		t.Errorf("golang/author-b = %f, want 1", v)
	}
	if v := got["mycology"]["author-a"]; v != 0.8 {
		t.Errorf("mycology/author-a = %f, want 0.8", v)
	}
	if _, ok := got["golang"]["author-a"]; !ok {
		t.Errorf("golang/author-a missing: %+v", got["golang"])
	}
	if _, ok := got["golang"]["stranger"]; ok {
		t.Errorf("stranger's rows leaked into self's stance model: %+v", got["golang"])
	}
}
