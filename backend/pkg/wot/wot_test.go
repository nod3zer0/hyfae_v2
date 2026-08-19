package wot_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/wot"
)

func setupDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestUpsertAndGet(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	agreement := 0.5
	err := wot.Upsert(ctx, db, wot.Evaluation{
		SubjectPub: "subject-a",
		Tag:        "tech",
		Weight:     0.8,
		Agreement:  &agreement,
		Source:     "manual",
		Note:       "solid work",
	})
	require.NoError(t, err)

	eval, found := wot.Get(ctx, db, "subject-a", "tech")
	require.True(t, found)
	assert.Equal(t, 0.8, eval.Weight)
	assert.Equal(t, "manual", eval.Source)
	assert.True(t, eval.Agreement.Valid)
	assert.Equal(t, 0.5, eval.Agreement.Float64)
}

func TestGet_NotFound(t *testing.T) {
	db := setupDB(t)
	_, found := wot.Get(context.Background(), db, "nobody", "tech")
	assert.False(t, found)
}

func TestWeight_WalksTagHierarchy(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{
		SubjectPub: "subject-a",
		Tag:        "tech",
		Weight:     0.9,
		Source:     "manual",
	}))

	// No evaluation at "tech/programming/dart" — should fall back through
	// "tech/programming" to "tech", where the evaluation above lives.
	weight := wot.Weight(ctx, db, "subject-a", "tech/programming/dart")
	assert.Equal(t, 0.9, weight)
}

func TestWeight_DefaultsToNeutral(t *testing.T) {
	db := setupDB(t)
	weight := wot.Weight(context.Background(), db, "nobody", "tech/anything")
	assert.Equal(t, 0.5, weight)
}

func TestScore_Is5xWeight(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{
		SubjectPub: "subject-a",
		Tag:        "tech",
		Weight:     0.6,
		Source:     "manual",
	}))

	assert.Equal(t, 3.0, wot.Score(ctx, db, "subject-a", "tech"))
}

func TestOverall_AveragesAcrossTags(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{SubjectPub: "subject-a", Tag: "tech", Weight: 1.0, Source: "manual"}))
	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{SubjectPub: "subject-a", Tag: "cooking", Weight: 0.0, Source: "manual"}))

	// average weight 0.5 -> 2.5 on the 0-5 scale
	assert.Equal(t, 2.5, wot.Overall(ctx, db, "subject-a"))
}

func TestOverall_NeutralWhenNoEvaluations(t *testing.T) {
	db := setupDB(t)
	assert.Equal(t, 2.5, wot.Overall(context.Background(), db, "nobody"))
}

func TestMyEntries_MatchesUpserts(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	require.NoError(t, wot.Upsert(ctx, db, wot.Evaluation{SubjectPub: "subject-a", Tag: "tech", Weight: 0.7, Source: "manual"}))

	entries, err := wot.MyEntries(ctx, db)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, wot.Entry{SubjectPub: "subject-a", Tag: "tech", Weight: 0.7}, entries[0])
}

func TestUpsertFriendTrustAndFriendTrustFor(t *testing.T) {
	db := setupDB(t)
	ctx := context.Background()

	err := wot.UpsertFriendTrust(ctx, db, "friend-pub", wot.Entry{
		SubjectPub: "subject-a",
		Tag:        "tech",
		Weight:     0.9,
	})
	require.NoError(t, err)

	entries, err := wot.FriendTrustFor(ctx, db, "friend-pub")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "subject-a", entries[0].SubjectPub)
	assert.Equal(t, "tech", entries[0].Tag)
	assert.Equal(t, 0.9, entries[0].Weight)
}
