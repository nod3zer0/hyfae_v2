package network_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The composition half of the direct-fetch plane (relays-as-trackers ticket 04d):
// what a stored kind-11003 becomes on the fetch side, and the three things that
// decide whether a fetch reaches the peer who announced herself.
//
// Two of them are silent failures. An address carrying the zero Transport is
// filtered by PeerManager.CanDial in two places with no hop and no log; a
// candidate list containing our own pubkey is a session with ourselves that
// answers our own ask — a hop spent proving a tautology, out of the same three
// hops a real candidate needed. Neither prints anything, which is why they are
// tested here rather than noticed in a run. The third is the bound: a list this
// node did not write, assembled from events strangers published, must not be able
// to point our dialler anywhere it likes, at whatever rate they like.

// addrRecordingDialer is tablePeerDialer with the one datum this file needs: the
// address a dial was actually attempted at, and how many dials were attempted at
// all. Which relay an offer gets published on is the whole content of a
// kind-11003, and a count alone cannot show it.
type addrRecordingDialer struct {
	transport network.Transport
	conns     map[network.PeerID]*scriptedPeerConn
	last      map[network.PeerID]network.PeerAddr
	// order is the sequence peers were attempted in, which is the only
	// externally visible trace of the ranking: the fetcher's selector is its own
	// business, and a test that reached inside it would be pinning a field
	// rather than a behaviour.
	order []network.PeerID
	dials int
}

func (d *addrRecordingDialer) Transport() network.Transport { return d.transport }

func (d *addrRecordingDialer) Dial(addr network.PeerAddr) (network.PeerConn, error) {
	d.dials++
	d.order = append(d.order, addr.Peer)
	if d.last == nil {
		d.last = map[network.PeerID]network.PeerAddr{}
	}
	d.last[addr.Peer] = addr
	conn, ok := d.conns[addr.Peer]
	if !ok {
		return nil, fmt.Errorf("dialer: nothing scripted for %s", addr.Peer)
	}
	return conn, nil
}

// TestStandPeerFetch_AnnouncementBecomesADial is the seam end to end: the claim in
// the view, the address book the selector reads, and the session the fetcher ends
// up asking — at the relay the peer named first, because that ordering is the only
// thing the announcement was for.
func TestStandPeerFetch_AnnouncementBecomesADial(t *testing.T) {
	evt, raw := signedEvent(t, "held by lena")
	view := network.NewNetworkView()
	view.SetPeerCapability(network.PeerCapability{
		From:    "lena",
		Version: 1,
		// The peer's own ranking, from her subscription plan: hub-a first.
		Listen: []string{"wss://hub-a.example", "wss://hub-b.example"},
	}, time.Now().UTC())

	peers := network.NewPeerManager()
	dialer := &addrRecordingDialer{
		transport: network.TransportWebRTC,
		conns:     map[network.PeerID]*scriptedPeerConn{"lena": {peer: "lena", body: raw}},
	}
	peers.RegisterDialer(dialer)

	fetcher := network.StandPeerFetch(peers, view, "self", nil, nil)
	note, err := fetcher.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch from an announced peer: %v", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch returned %s, want %s", note.ID, evt.ID)
	}
	got, ok := dialer.last["lena"]
	if !ok {
		t.Fatal("no dial was attempted — the announcement never became an address")
	}
	if got.Transport != network.TransportWebRTC {
		t.Errorf("dialled over %v, want WebRTC: a zero Transport never reaches a dialler at all (CanDial filters it), so arriving here on the wrong path means that filter moved", got.Transport)
	}
	if got.Addr != "wss://hub-a.example" {
		t.Errorf("dialled at %q, want the relay she named first (%q) — the listen order is her ranking of where she is most reachable, and we are the ones who asked", got.Addr, "wss://hub-a.example")
	}
}

// TestAnnouncedPeers_SkipsOurOwnPublication is the self-exclusion proof. The view
// includes our own announcement on purpose (netview.go, and
// TestHyfaePeers_IncludesOurOwnAnnouncement), so the reader is where the exclusion
// has to happen — and this is the reader production uses.
func TestAnnouncedPeers_SkipsOurOwnPublication(t *testing.T) {
	const self = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	view := network.NewNetworkView()
	now := time.Now().UTC()
	// A node stands the plane and announces itself before it learns anyone else's.
	view.SetPeerCapability(network.PeerCapability{From: self, Version: 1}, now)
	view.SetPeerCapability(network.PeerCapability{From: "lena", Version: 1}, now)

	addrs := network.AnnouncedPeers(view, self)()
	if len(addrs) != 1 || addrs[0].Peer != "lena" {
		t.Fatalf("AnnouncedPeers = %+v, want lena alone — our own pubkey in a candidate list is a session with ourselves", addrs)
	}

	peers := network.NewPeerManager()
	peers.RegisterDialer(newTablePeerDialer(network.TransportWebRTC))
	sel := network.NewSourceSelector(peers)
	sel.Dialables = network.AnnouncedPeers(view, self)
	if got, want := sel.Known(), []network.PeerID{"lena"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Known = %v, want %v", got, want)
	}
}

// TestAnnouncedPeers_EmptyAndAbsentClaimsAreNotCandidates covers the two ways a
// view entry stops being an address: past the freshness floor (the announcement is
// still held, and acting on it would mean trusting knowledge this node has already
// decided to stop trusting) and a nil view (a host with no address book yet, which
// must answer "nobody" rather than panic on the fetch path).
func TestAnnouncedPeers_EmptyAndAbsentClaimsAreNotCandidates(t *testing.T) {
	view := network.NewNetworkView()
	view.SetPeerCapability(network.PeerCapability{From: "fresh", Version: 1}, time.Now().UTC())
	view.SetPeerCapability(network.PeerCapability{From: "stale", Version: 1},
		time.Now().UTC().Add(-network.ReferralFreshnessFloor-time.Hour))

	if got, want := network.AnnouncedPeers(view, "self")(), []network.PeerAddr{
		{Peer: "fresh", Transport: network.TransportWebRTC},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("AnnouncedPeers = %+v, want %+v — a bare announcement is still an address (the pubkey is the rendezvous), a stale one is not", got, want)
	}

	if got := network.AnnouncedPeers(nil, "self")(); got != nil {
		t.Fatalf("AnnouncedPeers with no view = %+v, want nil", got)
	}
}

// TestStandPeerFetch_InstallsTheScore pins the one argument that
// changes which stranger gets our first hop. The composition root hands this
// function ticket 03's measured ranker; a dropped assignment compiles, runs, and
// ranks everything at the default score, so the fetch order is a sort of pubkeys
// while the panel reports measured usefulness — the two-authority failure the
// snapshot's own tests exist to prevent, reached from the other side.
func TestStandPeerFetch_InstallsTheScore(t *testing.T) {
	view := network.NewNetworkView()
	now := time.Now().UTC()
	for _, name := range []string{"aa", "bb"} {
		view.SetPeerCapability(network.PeerCapability{From: name, Version: 1}, now)
	}

	peers := network.NewPeerManager()
	dialer := &addrRecordingDialer{transport: network.TransportWebRTC}
	peers.RegisterDialer(dialer)

	fetcher := network.StandPeerFetch(peers, view, "self", func(p network.PeerID) float64 {
		if p == "bb" {
			return 9 // the peer the measurement likes, spelled last on purpose
		}
		return 1
	}, nil)
	if _, err := fetcher.Fetch("0000000000000000000000000000000000000000000000000000000000000000"); err == nil {
		t.Fatal("every dial was scripted to fail, so the fetch must report no direct source")
	}
	if len(dialer.order) == 0 || dialer.order[0] != "bb" {
		t.Fatalf("dial order = %v, want bb first — the ranker the root installed is the order the fetcher must try, and a dropped assignment ranks by pubkey instead", dialer.order)
	}
}

// TestStandPeerFetch_AnnouncementsCannotFanOut is doctrine 3 at the one seam where
// a stranger's words become our network traffic: five announced peers, none of them
// reachable, and a fetch that must still cost at most MaxHops dials.
//
// This is the bound that makes accepting announcements from anyone safe to ship
// (ADR 0041 records the ingest side as deliberately ungated): the address book is
// built from events strangers publish, so the cost of reading it has to be a
// constant of ours rather than a function of how many peers — or how many
// colliding pubkeys — anybody can get onto the relays we read.
func TestStandPeerFetch_AnnouncementsCannotFanOut(t *testing.T) {
	view := network.NewNetworkView()
	now := time.Now().UTC()
	for _, name := range []string{"aa", "bb", "cc", "dd", "ee"} {
		view.SetPeerCapability(network.PeerCapability{
			From: name, Version: 1, Listen: []string{"wss://hub-a.example", "wss://hub-b.example"},
		}, now)
	}

	peers := network.NewPeerManager()
	dialer := &addrRecordingDialer{transport: network.TransportWebRTC}
	peers.RegisterDialer(dialer)

	fetcher := network.StandPeerFetch(peers, view, "self", nil, nil)
	if _, err := fetcher.Fetch("0000000000000000000000000000000000000000000000000000000000000000"); !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch with nobody holding it = %v, want ErrNoDirectSource", err)
	}
	if dialer.dials > fetcher.MaxHops {
		t.Fatalf("%d dials for %d announced peers, budget %d — the address book is a stranger's list, so the bound has to be ours",
			dialer.dials, len(view.HyfaePeers()), fetcher.MaxHops)
	}
	if dialer.dials == 0 {
		t.Fatal("no dial at all: the announcements were filtered out before the budget could bind, which is the inert shape this file exists to catch")
	}
}
