//go:build !nop2p

package swarm

import (
	"fmt"
	"testing"
)

func TestScorePeer(t *testing.T) {
	p := &Prefetcher{}

	peer := &peerInfo{
		items:    []*pendingItem{{Sha256: "a"}, {Sha256: "b"}},
		isAuthor: map[string]bool{"a": true},
	}

	got := p.scorePeer(peer)
	want := float64(len(peer.items)) + authorScoreBonus
	if got != want {
		t.Errorf("scorePeer = %v, want %v", got, want)
	}
}

func TestScorePeer_NoAuthorBonus(t *testing.T) {
	p := &Prefetcher{}

	peer := &peerInfo{
		items:    []*pendingItem{{Sha256: "a"}, {Sha256: "b"}, {Sha256: "c"}},
		isAuthor: map[string]bool{},
	}

	got := p.scorePeer(peer)
	want := float64(3)
	if got != want {
		t.Errorf("scorePeer = %v, want %v", got, want)
	}
}

func TestAssignItems_AllItemsAssignedAndDeduplicated(t *testing.T) {
	p := &Prefetcher{}

	items := make([]*pendingItem, 12)
	for i := range items {
		items[i] = &pendingItem{Sha256: fmt.Sprintf("item-%d", i)}
	}

	// peerA can serve all 12 items (higher score), peerB can only serve the first 5.
	peerA := &peerInfo{gateway: "http://a", items: items, isAuthor: map[string]bool{}}
	peerB := &peerInfo{gateway: "http://b", items: items[:5], isAuthor: map[string]bool{}}

	peers := map[string]*peerInfo{"http://a": peerA, "http://b": peerB}
	for _, peer := range peers {
		peer.score = p.scorePeer(peer)
	}

	assignments, fallback := p.assignItems(peers, items)

	assigned := 0
	seen := map[string]bool{}
	for _, list := range assignments {
		for _, item := range list {
			if seen[item.Sha256] {
				t.Errorf("item %s assigned to more than one peer", item.Sha256)
			}
			seen[item.Sha256] = true
			assigned++
		}
	}

	if assigned != len(items) {
		t.Errorf("expected all %d items assigned, got %d assigned (%d fell back)", len(items), assigned, len(fallback))
	}
	if len(fallback) != 0 {
		t.Errorf("expected no fallback items when peers can cover everything, got %d", len(fallback))
	}
	if len(assignments["http://a"]) == 0 {
		t.Errorf("expected higher-scored peerA to receive at least some items")
	}
}

func TestAssignItems_UnservedItemFallsBackToBlossom(t *testing.T) {
	p := &Prefetcher{}

	served := &pendingItem{Sha256: "served"}
	orphan := &pendingItem{Sha256: "orphan", URL: "https://blossom.example/orphan"}

	peer := &peerInfo{gateway: "http://a", items: []*pendingItem{served}, isAuthor: map[string]bool{}}
	peer.score = p.scorePeer(peer)

	assignments, fallback := p.assignItems(map[string]*peerInfo{"http://a": peer}, []*pendingItem{served, orphan})

	if len(assignments["http://a"]) != 1 || assignments["http://a"][0] != served {
		t.Errorf("expected served item assigned to peer, got %v", assignments)
	}
	if len(fallback) != 1 || fallback[0] != orphan {
		t.Errorf("expected orphan item to fall back to blossom, got %v", fallback)
	}
}

func TestAssignItems_NoPeersEverythingFallsBack(t *testing.T) {
	p := &Prefetcher{}

	item := &pendingItem{Sha256: "orphan", URL: "https://blossom.example/orphan"}
	assignments, fallback := p.assignItems(map[string]*peerInfo{}, []*pendingItem{item})

	if len(assignments) != 0 {
		t.Errorf("expected no assignments with no peers, got %v", assignments)
	}
	if len(fallback) != 1 || fallback[0] != item {
		t.Errorf("expected item to fall back to blossom, got %v", fallback)
	}
}
