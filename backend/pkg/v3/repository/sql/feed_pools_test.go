package sql

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestFeedPoolMaterializesPostsButNeverComments(t *testing.T) {
	store, err := NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	ctx := context.Background()
	for _, note := range []network.Note{
		{ID: "post-1", Kind: 1, Content: "post", Timestamp: time.Now(), Author: social.Contact{Node: social.NewNode("author", "")}},
		{ID: "comment-1", Kind: 1111, Content: "comment", Timestamp: time.Now(), Author: social.Contact{Node: social.NewNode("commenter", "")}},
	} {
		require.NoError(t, store.Notes().Save(ctx, note))
	}
	rows, err := store.FeedPools().List(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "post-1", rows[0].Note.ID)
}

func TestResolvedFeedAskIsRemovedImmediately(t *testing.T) {
	store, err := NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	ctx := context.Background()
	asks := store.FeedAsks()
	require.NoError(t, asks.Offer(ctx, repository.FeedAsk{ID: "ask-1", Kind: "person_flag", ReferenceID: "flag-1", AskedAt: time.Now().Unix()}))
	rows, err := asks.ListUnresolved(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.NoError(t, asks.Resolve(ctx, rows[0].ID))
	rows, err = asks.ListUnresolved(ctx)
	require.NoError(t, err)
	assert.Empty(t, rows, "an answered ask never returns on the next composed read")
}
