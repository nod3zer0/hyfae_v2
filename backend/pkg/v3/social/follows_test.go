package social

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
)

func sorted(xs []string) []string {
	sort.Strings(xs)
	return xs
}

func TestFollowGraph_FollowAndFollowing(t *testing.T) {
	g := NewFollowGraph()
	g.Follow("alice", "bob")
	g.Follow("alice", "carol")
	g.Follow("alice", "bob") // idempotent

	assert.Equal(t, []string{"bob", "carol"}, sorted(g.Following("alice")))
	assert.True(t, g.IsFollowing("alice", "bob"))
	assert.False(t, g.IsFollowing("bob", "alice"))
}

func TestFollowGraph_ReverseIndex(t *testing.T) {
	g := NewFollowGraph()
	g.Follow("alice", "self")
	g.Follow("bob", "self")
	g.Follow("carol", "other")

	assert.Equal(t, []string{"alice", "bob"}, sorted(g.Followers("self")))
	assert.Equal(t, []string{"carol"}, g.Followers("other"))
}

func TestFollowGraph_MutualRequiresBothDirectionsAndNoSelfEdge(t *testing.T) {
	g := NewFollowGraph()
	g.Follow("alice", "bob")
	g.Follow("bob", "alice")
	g.Follow("alice", "carol")
	g.Follow("dave", "alice")
	g.Follow("alice", "alice")

	assert.Equal(t, []string{"bob", "carol"}, sorted(g.Following("alice")))
	assert.Equal(t, []string{"bob", "dave"}, sorted(g.Followers("alice")))
	assert.Equal(t, []string{"bob"}, g.Mutuals("alice"))

	oneWay := NewFollowGraph()
	oneWay.Follow("alice", "bob")
	assert.Empty(t, oneWay.Mutuals("alice"))
}

func TestFollowGraph_Unfollow(t *testing.T) {
	g := NewFollowGraph()
	g.Follow("alice", "bob")
	g.Unfollow("alice", "bob")

	assert.False(t, g.IsFollowing("alice", "bob"))
	assert.Empty(t, g.Following("alice"))
	assert.Empty(t, g.Followers("bob"))
	// Unfollowing a non-edge is a no-op.
	g.Unfollow("alice", "nobody")
}
