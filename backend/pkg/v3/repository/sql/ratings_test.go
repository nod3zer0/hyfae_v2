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

func TestRatings_AverageQualityForAuthorTagAveragesAcrossPostsUnderThatTag(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// p1 and p2 are both by "author", tagged golang; p3 is by "author" but
	// tagged rust only — it must not count toward the golang average.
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

	avg, n, err := store.Ratings().AverageQualityForAuthorTag(ctx, "rater1", "author", "golang")
	if err != nil {
		t.Fatalf("AverageQualityForAuthorTag: %v", err)
	}
	if n != 2 || avg != 0.5 {
		t.Fatalf("avg=%v n=%v, want avg=0.5 n=2 (p3's rust-only rating excluded)", avg, n)
	}
}

func TestRatings_AverageQualityForAuthorTagWithNoRatingsReturnsZeroCount(t *testing.T) {
	store := openTestStore(t)
	avg, n, err := store.Ratings().AverageQualityForAuthorTag(context.Background(), "rater1", "nobody", "golang")
	if err != nil {
		t.Fatalf("AverageQualityForAuthorTag: %v", err)
	}
	if n != 0 || avg != 0 {
		t.Fatalf("avg=%v n=%v, want avg=0 n=0", avg, n)
	}
}

func TestRatings_AverageIsScopedToTheRequestedRater(t *testing.T) {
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

	avg, n, err := store.Ratings().AverageQualityForAuthorTag(ctx, "rater1", "author", "golang")
	if err != nil {
		t.Fatalf("AverageQualityForAuthorTag: %v", err)
	}
	if n != 1 || avg != 1.0 {
		t.Fatalf("rater1's avg=%v n=%v, want avg=1.0 n=1 (rater2's rating must not count)", avg, n)
	}
}

// testNoteByAuthor is testNote with an explicit author, for rating tests
// that need multiple posts by the same author.
func testNoteByAuthor(id, author string, ts int64, tags ...string) network.Note {
	n := testNote(id, ts, tags...)
	n.Author = social.Contact{Node: social.NewNode(author, "")}
	return n
}
