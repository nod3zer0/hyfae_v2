package sql

import (
	"context"
	"sync/atomic"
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
	// The projection pass is a background drain now (the write path
	// only marks dirty): the drain waits out its debounce window, so
	// the table materializes within one window of the save. The
	// foreground freshness contract rides Provisional — covered by the
	// composition tests.
	require.Eventually(t, func() bool {
		rows, err := store.FeedPools().List(ctx)
		return err == nil && len(rows) == 1
	// 9s: one debounce window plus margin (the window is 8s — the
	// reads bridge the lag through Provisional, the test asserts the
	// table catches up).
	}, 9*time.Second, 100*time.Millisecond, "the kind-1 post materializes within a debounce window; the comment never does")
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

func TestPoolDrainGateOptionHonorsForegroundPredicate(t *testing.T) {
	var inflight atomic.Bool
	store, err := NewStore(":memory:", WithForegroundWaitGate(func() bool { return inflight.Load() }, nil))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	ctx := context.Background()
	// With the foreground predicate held true, the drain stands down:
	// the save marks dirty, the debounce closes, and the pass must NOT
	// run while the gate holds (the bound is 2s; assert before it).
	inflight.Store(true)
	require.NoError(t, store.Notes().Save(ctx, network.Note{
		ID: "post-1", Kind: 1, Content: "post", Timestamp: time.Now(),
		Author: social.Contact{Node: social.NewNode("author", "")},
	}))
	time.Sleep(2900 * time.Millisecond)
	rows, err := store.FeedPools().List(ctx)
	require.NoError(t, err)
	assert.Empty(t, rows, "the drain must not pass while a foreground op is in flight")

	inflight.Store(false)
	require.Eventually(t, func() bool {
		rows, err := store.FeedPools().List(ctx)
		return err == nil && len(rows) == 1
	// 11s: the pass waits out the 8s debounce window after the gate
	// releases (the Eventually's poll starts when the gate drops).
	}, 11*time.Second, 100*time.Millisecond, "releasing the gate lets the pass run")
}
