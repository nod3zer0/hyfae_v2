package twitter

import (
	"context"
	"os"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/store"
)

func setupSyncTestDB(t *testing.T) *store.DB {
	t.Helper()
	_ = os.Chdir("../..")
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

// TestStorePost_RedeliveredEvent_DoesNotDuplicateMedia guards against a
// regression where storePost unconditionally re-parsed and re-inserted
// post_media/post_tag rows every time it ran, even for an event already
// stored — post_media has no unique constraint of its own to fall back on,
// so a relay redelivering the same event (most commonly the historical
// backfill re-fetching the last 24h on every app startup) stacked up one
// extra duplicate attachment row per restart.
func TestStorePost_RedeliveredEvent_DoesNotDuplicateMedia(t *testing.T) {
	db := setupSyncTestDB(t)
	ctx := context.Background()

	ev := &nostr.Event{
		ID:      "evt1",
		PubKey:  "author1",
		Kind:    1,
		Content: "hello with media",
		Tags: nostr.Tags{
			{"imeta", "url https://example.com/a.jpg", "m image/jpeg", "x abc123"},
		},
	}

	isNew := storePost(ctx, db, ev)
	require.True(t, isNew, "first delivery of a new event should be reported as new")

	isNew = storePost(ctx, db, ev)
	require.False(t, isNew, "redelivery of an already-stored event should be reported as not-new")

	media, err := db.Q.GetPostMedia(ctx, ev.ID)
	require.NoError(t, err)
	require.Len(t, media, 1, "redelivering the same event must not duplicate its media attachments")
}
