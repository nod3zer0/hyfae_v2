package network_test

import (
	"reflect"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// SourceSelector's two views of the same ranker: Candidates, who we can ask
// right now, and Known, who we could reach at all (relays-as-trackers ticket 04
// — the second one is what makes demand-dialling possible, and the reason the
// fetcher has a second leg).

func TestSourceSelector_KnownUnionsSessionsAndAddressesOnceEach(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob"})
	dialer := newTablePeerDialer(network.TransportWebRTC)
	peers.RegisterDialer(dialer)

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{
			{Peer: "carol", Transport: network.TransportWebRTC},
			{Peer: "bob", Transport: network.TransportWebRTC},   // dialable *and* connected
			{Peer: "carol", Transport: network.TransportWebRTC}, // listed twice by two contacts
		}
	}

	if got, want := sel.Known(), []network.PeerID{"bob", "carol"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Known = %v, want %v (each peer once, tied scores broken by id)", got, want)
	}
}

// TestSourceSelector_KnownIgnoresAnAddressNoDialerSpeaks: "known" means
// reachable. An address over a path with no registered dialer would cost the
// fetcher a hop to discover that for itself, so it is filtered here, where the
// question is actually asked.
func TestSourceSelector_KnownIgnoresAnAddressNoDialerSpeaks(t *testing.T) {
	peers := network.NewPeerManager()
	peers.RegisterDialer(newTablePeerDialer(network.TransportWebRTC)) // webrtc only

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{
			{Peer: "ygg-only", Transport: network.TransportYggdrasil, Addr: "ygg:ygg-only"},
			{Peer: "dialable", Transport: network.TransportWebRTC},
		}
	}

	if got, want := sel.Known(), []network.PeerID{"dialable"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Known = %v, want %v — nothing registered speaks yggdrasil here", got, want)
	}
}

// TestSourceSelector_KnownRanksAddressesAgainstSessions: an address book entry
// is not a reason to prefer a peer over one we are already sitting on, and a
// stranger the ledger rates highly should be dialled before a session that has
// never answered us. One Score over one list is the only shape that can say
// both.
func TestSourceSelector_KnownRanksAddressesAgainstSessions(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob"}) // connected, never served us
	peers.Register(&scriptedPeerConn{peer: "unknown"})
	dialer := newTablePeerDialer(network.TransportWebRTC)
	peers.RegisterDialer(dialer)

	rank := network.NewPeerRanker(func(network.PeerID) bool { return false })
	rank.RecordServed("carol", []string{"n1"}) // the stranger who has answered us before

	sel := network.NewSourceSelector(peers)
	sel.Score = rank.Score
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{{Peer: "carol", Transport: network.TransportWebRTC}}
	}

	got := sel.Known()
	if len(got) == 0 || got[0] != "carol" {
		t.Fatalf("Known = %v, want the peer with measured serving first even though she is only an address", got)
	}
	if !reflect.DeepEqual(got[1:], []network.PeerID{"bob", "unknown"}) {
		t.Fatalf("Known tail = %v, want the two sessions in their scored order", got[1:])
	}
}

// TestSourceSelector_NilDialablesKeepsKnownTheConnectedSet is the degrade case:
// a host that installs no address book gets exactly the selector it had before
// this leg existed, so the second fetch leg becomes a no-op rather than a
// surprise dial.
func TestSourceSelector_NilDialablesKeepsKnownTheConnectedSet(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "carol"})
	peers.Register(&scriptedPeerConn{peer: "alice"})

	sel := network.NewSourceSelector(peers)
	if !reflect.DeepEqual(sel.Known(), sel.Candidates()) {
		t.Fatalf("Known = %v, Candidates = %v, want them identical with no address book",
			sel.Known(), sel.Candidates())
	}
}

// TestSourceSelector_CandidatesIgnoresDialables pins the boundary between the
// two views: the cheap one stays cheap. If dialables leaked into Candidates,
// DirectFetcher's first leg would dial through the address book before ever
// falling back, and the ordering rule the fetcher documents would be a comment
// with no code behind it.
func TestSourceSelector_CandidatesIgnoresDialables(t *testing.T) {
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob"})
	peers.RegisterDialer(newTablePeerDialer(network.TransportWebRTC))

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{{Peer: "aaa", Transport: network.TransportWebRTC}}
	}

	if got, want := sel.Candidates(), []network.PeerID{"bob"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Candidates = %v, want %v — a peer we cannot ask yet does not belong in the connected view", got, want)
	}
}
