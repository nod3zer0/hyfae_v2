package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// peerbook_test.go covers NetState.PeerBook, the read the net.peers op
// exposes to the client (relays-as-trackers ticket 10's UI half): the peer
// plane's address book as the dialer reads it. The pins here are the two
// selections the snapshot's HyfaePeers count deliberately does NOT make —
// self out, stale out — plus the propagation rule that makes the list and
// the count one source rather than two.

func TestNetState_PeerBookAnswersTheDialersRead(t *testing.T) {
	view := NewNetworkView()
	now := time.Now().UTC()
	// Ourself: the view holds our own announcement on purpose (netview.go's
	// HyfaePeers comment), and the dial side refuses it. A list that answers
	// "who could I ask" must refuse it too.
	view.SetPeerCapability(PeerCapability{From: "self", Version: 1, Listen: []string{"wss://home.example"}}, now)
	// A fresh announcement with two listen relays, in the publisher's own
	// order — the dialer asks the first one first, so the read must not
	// silently re-rank it.
	view.SetPeerCapability(PeerCapability{From: "aa", Version: 1, Listen: []string{"wss://first.example", "wss://second.example"}}, now)
	// An announcement with no listen set is a claim with an empty Addr (the
	// pubkey is the rendezvous), not an absent one.
	view.SetPeerCapability(PeerCapability{From: "bb", Version: 1}, now)
	// Past the freshness floor: held, but not acted on.
	view.SetPeerCapability(PeerCapability{From: "cc", Version: 1, Listen: []string{"wss://old.example"}}, now.Add(-ReferralFreshnessFloor-time.Hour))

	state := NewNetState(view, nil)
	got := state.PeerBook("self")
	assert.Equal(t, []PeerAddr{
		{Peer: "aa", Transport: TransportWebRTC, Addr: "wss://first.example"},
		{Peer: "aa", Transport: TransportWebRTC, Addr: "wss://second.example"},
		{Peer: "bb", Transport: TransportWebRTC, Addr: ""},
	}, got,
		"fresh announcements as the addresses a fetch would dial, in the publisher's order — self and the stale claim absent")

	// The list and the count read the same view, so the one difference a
	// consumer ever sees is the designed one: the count includes self (the
	// zero-reading invariant, netstate.go), the list excludes it (it answers
	// "who could I ask").
	assert.Equal(t, 3, state.Snapshot(t.Context()).Indexing.HyfaePeers,
		"the count includes self; only the who-can-I-ask list excludes it")
}

func TestNetState_PeerBookNilIsEmpty(t *testing.T) {
	var nilState *NetState
	assert.Nil(t, nilState.PeerBook("self"),
		"a node with no network layer has no book, which is the empty answer rather than a panic")
	assert.Nil(t, NewNetState(nil, nil).PeerBook("self"),
		"a nil view is no address book yet — the same answer as an empty one")
}
