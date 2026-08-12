package store_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// TestDedupePostMedia_RemovesStackedDuplicates simulates the pre-fix bug
// directly at the storage layer: InsertPostMedia has no unique constraint of
// its own, so nothing ever stopped repeated inserts for the same
// (post_event_id, sort_order) — which is exactly what storePost
// (pkg/twitter/sync.go) used to produce every time an already-stored event
// was redelivered by a relay. DedupePostMedia must collapse those back down
// to one row per attachment, keeping the earliest.
func TestDedupePostMedia_RemovesStackedDuplicates(t *testing.T) {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()

	require.NoError(t, db.Q.InsertNode(ctx, "author1"))
	_, err = db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   "evt1",
		AuthorPub: "author1",
	})
	require.NoError(t, err)

	// Simulate 3 redeliveries of the same event, each re-inserting the same
	// attachment at sort_order 0.
	for i := 0; i < 3; i++ {
		require.NoError(t, db.Q.InsertPostMedia(ctx, dbgen.InsertPostMediaParams{
			PostEventID: "evt1",
			Url:         "https://example.com/a.jpg",
			Sha256Hash:  "abc123",
			MimeType:    "image/jpeg",
			SortOrder:   0,
		}))
	}

	before, err := db.Q.GetPostMedia(ctx, "evt1")
	require.NoError(t, err)
	require.Len(t, before, 3, "setup should have produced 3 duplicate rows")

	deleted, err := db.Q.DedupePostMedia(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(2), deleted)

	after, err := db.Q.GetPostMedia(ctx, "evt1")
	require.NoError(t, err)
	require.Len(t, after, 1)
	require.Equal(t, before[0].ID, after[0].ID, "the earliest row must be the one kept")
}
