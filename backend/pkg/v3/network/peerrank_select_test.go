package network_test

import (
	"reflect"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Where the peer ranking meets its consumer: SourceSelector's candidate order,
// which is how a direct ask chooses whom to knock on first (relays-as-trackers
// ticket 03, acceptance 3 — "a peer with positive ledger entries outranks
// unknown peers for direct asks", and the ordering ticket 04's direct fetcher
// inherits by construction).

func TestSourceSelector_PeerRankerOrdersCandidatesByServing(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "alice"}) // a stranger
	peers.Register(&scriptedPeerConn{peer: "carol"}) // has served this node
	peers.Register(&scriptedPeerConn{peer: "bob"})   // followed, never fetched from

	follows := map[network.PeerID]bool{"bob": true}
	rank := network.NewPeerRanker(func(p network.PeerID) bool { return follows[p] })
	rank.RecordServed("carol", []string{"n1"})

	s := network.NewSourceSelector(peers)
	s.Score = rank.Score

	got := s.Candidates()
	want := []network.PeerID{"carol", "bob", "alice"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Candidates = %v, want %v (served, then followed, then unknown)", got, want)
	}
}

// The degrade case, asserted rather than assumed: a host that has no ledger
// installs nothing, and the candidate order must be the one it had before this
// ranking existed — alphabetical, because every peer scores equally.
func TestSourceSelector_UnwiredPeerRankerKeepsTheOldOrder(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "carol"})
	peers.Register(&scriptedPeerConn{peer: "alice"})
	peers.Register(&scriptedPeerConn{peer: "bob"})

	var rank *network.PeerRanker // what a host with no ledger installs
	s := network.NewSourceSelector(peers)
	s.Score = rank.Score

	got := s.Candidates()
	want := []network.PeerID{"alice", "bob", "carol"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Candidates = %v, want %v (a nil ranker scores everyone 0, so peer ID decides)", got, want)
	}
}
