package network_test

import (
	"reflect"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestSourceSelector_CandidatesIsEmptyWithNoConnectedPeers(t *testing.T) {
	peers := network.NewPeerManager()
	s := network.NewSourceSelector(peers)
	if got := s.Candidates(); len(got) != 0 {
		t.Fatalf("Candidates = %v, want empty", got)
	}
}

func TestSourceSelector_DefaultScoreOrdersDeterministicallyByID(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "carol"})
	peers.Register(&scriptedPeerConn{peer: "bob"})
	s := network.NewSourceSelector(peers)

	got := s.Candidates()
	want := []network.PeerID{"bob", "carol"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Candidates = %v, want %v (alphabetical, since every peer scores equally by default)", got, want)
	}
}

func TestSourceSelector_CustomScoreRanksHighestFirst(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob"})
	peers.Register(&scriptedPeerConn{peer: "carol"})
	s := network.NewSourceSelector(peers)
	s.Score = func(p network.PeerID) float64 {
		if p == "carol" {
			return 10
		}
		return 0
	}

	got := s.Candidates()
	if len(got) != 2 || got[0] != "carol" {
		t.Fatalf("Candidates = %v, want carol first (higher score)", got)
	}
}
