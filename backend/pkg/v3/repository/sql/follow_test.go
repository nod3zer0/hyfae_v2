package sql_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func newFollowStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	s, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestFollowRepo_ReplaceAllRoundTrip pins the wholesale-replacement
// contract: a newer edition replaces the follower's whole list (dropped
// edges vanish), and Version reports the edition it last applied.
func TestFollowRepo_ReplaceAllRoundTrip(t *testing.T) {
	r := newFollowStore(t).Follows()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob", "carol"}, 100))
	followed, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []string{"bob", "carol"}, followed)

	// A newer edition drops bob entirely — that is what a kind-3 is.
	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"carol", "dave"}, 200))
	followed, err = r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []string{"carol", "dave"}, followed)

	v, err := r.Version(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, int64(200), v)
}

// TestFollowRepo_StaleEditionIsRejected proves the timestamp guard: a
// replayed older edition cannot resurrect an edge a newer one removed.
func TestFollowRepo_StaleEditionIsRejected(t *testing.T) {
	r := newFollowStore(t).Follows()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob"}, 200))
	// A late replay of the edition that had bob (and not dave) — the
	// network redelivering an old event, exactly what the wiki
	// endorsements guard exists for too.
	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob", "carol"}, 100))

	followed, err := r.List(ctx, "alice")
	require.NoError(t, err)
	// Bob stays (both editions carried him); carol never appears.
	assert.Equal(t, []string{"bob"}, followed)
}

// TestFollowRepo_EdgesArePerFollower pins that one follower's list
// never touches another's — the graph is a set of independent lists,
// not one shared edge soup.
func TestFollowRepo_EdgesArePerFollower(t *testing.T) {
	r := newFollowStore(t).Follows()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob"}, 100))
	require.NoError(t, r.ReplaceAll(ctx, "erin", []string{"frank"}, 150))

	followed, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []string{"bob"}, followed)

	followed, err = r.List(ctx, "erin")
	require.NoError(t, err)
	assert.Equal(t, []string{"frank"}, followed)

	// An empty list is a valid edition, not a wipe of the table.
	require.NoError(t, r.ReplaceAll(ctx, "erin", nil, 200))
	followed, err = r.List(ctx, "erin")
	require.NoError(t, err)
	assert.Empty(t, followed)

	followed, err = r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []string{"bob"}, followed)
}

// TestFollowRepo_VersionStartsAtZero pins day-zero: a follower this node
// has never seen a kind-3 for has version 0 and an empty list.
func TestFollowRepo_VersionStartsAtZero(t *testing.T) {
	r := newFollowStore(t).Follows()
	ctx := context.Background()

	v, err := r.Version(ctx, "nobody")
	require.NoError(t, err)
	assert.Equal(t, int64(0), v)

	followed, err := r.List(ctx, "nobody")
	require.NoError(t, err)
	assert.Empty(t, followed)
}

// TestFollowRepo_SameSecondReplaceApplies pins the guard's equal case:
// the Go-level check rejects strictly-older editions, so an edition of
// the same second is the newest commit and the replace must apply, not
// no-op. A no-op delete here would leave dropped edges in the table
// while the live graph dropped them — the two halves diverging until a
// restart resurrected the removed follow.
func TestFollowRepo_SameSecondReplaceApplies(t *testing.T) {
	r := newFollowStore(t).Follows()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob", "carol"}, 100))
	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"carol"}, 100))

	followed, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, []string{"carol"}, followed)

	v, err := r.Version(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, int64(100), v)
}

// TestFollowRepo_EmptyListKeepsVersion pins the version anchor's reason
// to exist: emptying a list deletes all its edges, and a MAX over the
// edges would collapse to 0 — after which any stale replay of a
// pre-emptying edition would be "newer" and resurrect what the emptying
// edition removed. The follow_lists anchor row survives the deletion.
func TestFollowRepo_EmptyListKeepsVersion(t *testing.T) {
	r := newFollowStore(t).Follows()
	ctx := context.Background()

	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob"}, 200))
	require.NoError(t, r.ReplaceAll(ctx, "alice", nil, 300))

	v, err := r.Version(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, int64(300), v)

	// A late replay of the t=250 edition, older than the t=300
	// emptying — rejected, not applied.
	require.NoError(t, r.ReplaceAll(ctx, "alice", []string{"bob"}, 250))
	followed, err := r.List(ctx, "alice")
	require.NoError(t, err)
	assert.Empty(t, followed)
}
