package social

import (
	"sort"
	"sync"
)

// FollowGraph is the in-memory store of follow edges. A follow is a one-way
// "I want to see this pubkey's notes" relationship.
//
// It keeps a reverse index so Followers is as cheap as Following: the network
// layer asks "who follows me?" on every publish (to compute relay coverage), so
// that lookup must not scan the whole graph.
type FollowGraph struct {
	mu sync.RWMutex
	// follows maps a follower to the set of pubkeys it follows.
	follows map[string]map[string]struct{}
	// followedBy is the reverse index: a pubkey to the set of its followers.
	followedBy map[string]map[string]struct{}
}

// NewFollowGraph creates an empty graph.
func NewFollowGraph() *FollowGraph {
	return &FollowGraph{
		follows:    make(map[string]map[string]struct{}),
		followedBy: make(map[string]map[string]struct{}),
	}
}

// Follow records that follower follows followed. Idempotent.
func (g *FollowGraph) Follow(follower, followed string) {
	if follower == "" || followed == "" || follower == followed {
		return // a self-follow is not a social relationship or a mutual connection
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	addEdge(g.follows, follower, followed)
	addEdge(g.followedBy, followed, follower)
}

// Unfollow removes the edge from follower to followed. A no-op if it is absent.
func (g *FollowGraph) Unfollow(follower, followed string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	removeEdge(g.follows, follower, followed)
	removeEdge(g.followedBy, followed, follower)
}

// Following returns the pubkeys that pubkey follows, in unspecified order.
func (g *FollowGraph) Following(pubkey string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return keys(g.follows[pubkey])
}

// Followers returns the pubkeys that follow pubkey, in unspecified order. This is
// the audience relay selection maximises coverage over.
func (g *FollowGraph) Followers(pubkey string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return keys(g.followedBy[pubkey])
}

// IsFollowing reports whether a follows b.
func (g *FollowGraph) IsFollowing(a, b string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	_, ok := g.follows[a][b]
	return ok
}

// Mutuals returns the pubkeys that follow pubkey AND are followed by
// pubkey — the two-way edges. Sorted for deterministic callers (the
// follow-batch's peer selection asserts on the order).
func (g *FollowGraph) Mutuals(pubkey string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]string, 0, len(g.follows[pubkey]))
	for other := range g.follows[pubkey] {
		if _, back := g.followedBy[pubkey][other]; back {
			out = append(out, other)
		}
	}
	sort.Strings(out)
	return out
}

func addEdge(m map[string]map[string]struct{}, from, to string) {
	set := m[from]
	if set == nil {
		set = make(map[string]struct{})
		m[from] = set
	}
	set[to] = struct{}{}
}

func removeEdge(m map[string]map[string]struct{}, from, to string) {
	set := m[from]
	if set == nil {
		return
	}
	delete(set, to)
	if len(set) == 0 {
		delete(m, from)
	}
}

func keys(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}
