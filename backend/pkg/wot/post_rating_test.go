package wot_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/wot"
)

func insertRatedPost(t *testing.T, db *store.DB, eventID, authorPub string, tags ...string) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, db.Q.InsertNode(ctx, authorPub))
	_, err := db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   eventID,
		AuthorPub: authorPub,
		Content:   "hello",
		CreatedAt: 1,
	})
	require.NoError(t, err)
	for _, tag := range tags {
		require.NoError(t, db.Q.InsertTag(ctx, dbgen.InsertTagParams{Name: tag}))
		require.NoError(t, db.Q.InsertPostTag(ctx, dbgen.InsertPostTagParams{
			PostEventID: eventID,
			TagName:     tag,
			Source:      "author",
		}))
	}
}

func TestRecordPostRating_SingleTagRoundTrip(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()
	insertRatedPost(t, db, "post-1", "author-a", "tech")

	agreement := 0.5
	updated, err := wot.RecordPostRating(ctx, db, "post-1", 0.8, &agreement, "compass")
	require.NoError(t, err)
	require.Len(t, updated, 1)
	assert.Equal(t, "author-a", updated[0].SubjectPub)
	assert.Equal(t, "tech", updated[0].Tag)
	assert.Equal(t, 0.8, updated[0].Weight)
	require.NotNil(t, updated[0].Agreement)
	assert.Equal(t, 0.5, *updated[0].Agreement)

	eval, found := wot.Get(ctx, db, "author-a", "tech")
	require.True(t, found)
	assert.Equal(t, 0.8, eval.Weight)
	assert.Equal(t, "post-aggregate", eval.Source)
}

func TestRecordPostRating_AveragesAcrossPosts(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()
	insertRatedPost(t, db, "post-1", "author-a", "tech")
	insertRatedPost(t, db, "post-2", "author-a", "tech")

	_, err := wot.RecordPostRating(ctx, db, "post-1", 1.0, nil, "compass")
	require.NoError(t, err)
	_, err = wot.RecordPostRating(ctx, db, "post-2", 0.0, nil, "compass")
	require.NoError(t, err)

	assert.Equal(t, 0.5, wot.Weight(ctx, db, "author-a", "tech"))
}

func TestRecordPostRating_ReRatingUpdatesNotDuplicates(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()
	insertRatedPost(t, db, "post-1", "author-a", "tech")

	_, err := wot.RecordPostRating(ctx, db, "post-1", 0.2, nil, "compass")
	require.NoError(t, err)
	_, err = wot.RecordPostRating(ctx, db, "post-1", 0.9, nil, "compass")
	require.NoError(t, err)

	// Only the latest rating of post-1 should count, not an average of both.
	assert.Equal(t, 0.9, wot.Weight(ctx, db, "author-a", "tech"))
}

func TestRecordPostRating_UntaggedPostIsNoOpForAggregation(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()
	insertRatedPost(t, db, "post-1", "author-a")

	updated, err := wot.RecordPostRating(ctx, db, "post-1", 0.7, nil, "compass")
	require.NoError(t, err)
	assert.Empty(t, updated)

	// No trust_evaluation row should exist for this author.
	_, found := wot.Get(ctx, db, "author-a", "tech")
	assert.False(t, found)
}

func TestAgreement_WalksHierarchyAndDefaultsNeutral(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	assert.Equal(t, 0.0, wot.Agreement(ctx, db, "nobody", "tech/anything"))

	agreement := -0.3
	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{
		SubjectPub: "author-a", Tag: "tech", Weight: 0.5, Agreement: &agreement, Source: "manual",
	}))
	assert.Equal(t, -0.3, wot.Agreement(ctx, db, "author-a", "tech/programming/dart"))
}

func TestOverallAgreement_SkipsRowsWithoutAgreement(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	agreement := 1.0
	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{
		SubjectPub: "author-a", Tag: "tech", Weight: 0.5, Agreement: &agreement, Source: "manual",
	}))
	// No stance on this one — must be excluded from the average, not treated as 0.
	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{
		SubjectPub: "author-a", Tag: "cooking", Weight: 0.5, Source: "manual",
	}))

	assert.Equal(t, 1.0, wot.OverallAgreement(ctx, db, "author-a"))
}

func TestOverallAgreement_NeutralWhenNoEvaluations(t *testing.T) {
	db := setupDB(t)
	assert.Equal(t, 0.0, wot.OverallAgreement(context.Background(), db, "nobody"))
}
