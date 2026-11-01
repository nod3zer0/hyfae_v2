package network_test

import (
	"errors"
	"fmt"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The demand-dial leg of direct fetch (relays-as-trackers ticket 04): who gets
// dialled, in what order, how many dialling one fetch may cause, and which
// failures are allowed to retire a session. Doctrine 1 here is "the ask reaches
// a peer that only existed as an address"; doctrine 3 is the dial count.

// tablePeerDialer is a peer-plane dialer with one scripted session per peer and
// a per-peer dial count, so "we never knocked on her door" is an assertion
// rather than an inference from the fetched note.
type tablePeerDialer struct {
	transport network.Transport
	conns     map[network.PeerID]network.PeerConn
	fail      map[network.PeerID]bool

	dialed map[network.PeerID]int
}

func newTablePeerDialer(transport network.Transport) *tablePeerDialer {
	return &tablePeerDialer{
		transport: transport,
		conns:     map[network.PeerID]network.PeerConn{},
		fail:      map[network.PeerID]bool{},
		dialed:    map[network.PeerID]int{},
	}
}

func (d *tablePeerDialer) Transport() network.Transport { return d.transport }

func (d *tablePeerDialer) Dial(addr network.PeerAddr) (network.PeerConn, error) {
	if d.dialed == nil {
		d.dialed = map[network.PeerID]int{}
	}
	d.dialed[addr.Peer]++
	if d.fail[addr.Peer] {
		return nil, errors.New("dialer: no route to host")
	}
	conn, ok := d.conns[addr.Peer]
	if !ok {
		return nil, fmt.Errorf("dialer: nothing scripted for %s", addr.Peer)
	}
	return conn, nil
}

func (d *tablePeerDialer) total() int {
	n := 0
	for _, c := range d.dialed {
		n += c
	}
	return n
}

func TestDirectFetcher_DialsAPeerItHasNoSessionFor(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	dialer := newTablePeerDialer(network.TransportWebRTC)
	dialer.conns["carol"] = &scriptedPeerConn{peer: "carol", body: raw}
	peers.RegisterDialer(dialer)

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{{Peer: "carol", Transport: network.TransportWebRTC}} // no Addr: the key is the rendezvous
	}
	d := network.NewDirectFetcher(peers, sel)

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v, want the dial leg to reach carol", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch = %+v, want carol's event", note)
	}
	if dialer.dialed["carol"] != 1 {
		t.Fatalf("carol was dialed %d time(s), want 1", dialer.dialed["carol"])
	}
	if _, ok := peers.Connected("carol"); !ok {
		t.Fatal("the dialled session was not pooled — every later fetch would re-pay the handshake")
	}

	// A second fetch rides the same session: PeerManager pools by peer, and the
	// whole point of the plane is that the handshake is paid once.
	if _, err := d.Fetch(evt.ID); err != nil {
		t.Fatalf("second Fetch: %v", err)
	}
	if dialer.dialed["carol"] != 1 {
		t.Fatalf("carol was dialed %d time(s) across two fetches, want 1", dialer.dialed["carol"])
	}
}

// TestDirectFetcher_NeverDialsWhenAStandingSessionCanAnswer is the ordering
// rule, and the amplification rule, in one: dialling is the expensive rung, so
// a fetch that a live session can answer must not cause a single signalling
// round trip — however attractive the address book looks.
//
// Two details are load-bearing, and both came out of a mutation run. The
// ranker rates carol *above* bob (measured serving history), so carol is first
// in Known() and an implementation that consulted the union first would dial
// her and be caught; and bob and carol hold two different events, so "which
// peer answered" is readable from the note rather than inferred. The first
// draft of this test had neither: bob sorted before carol on peer id alone, and
// it passed against a build with the two legs swapped, which is the shape of a
// test that proves nothing while looking exactly like one that does.
func TestDirectFetcher_NeverDialsWhenAStandingSessionCanAnswer(t *testing.T) {
	evtBob, rawBob := signedEvent(t, "from bob")
	evtCarol, rawCarol := signedEvent(t, "from carol")

	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", body: rawBob})
	dialer := newTablePeerDialer(network.TransportWebRTC)
	dialer.conns["carol"] = &scriptedPeerConn{peer: "carol", body: rawCarol}
	peers.RegisterDialer(dialer)

	rank := network.NewPeerRanker(func(network.PeerID) bool { return false })
	rank.RecordServed("carol", []string{"n1"}) // the ranked stranger, first in Known()

	sel := network.NewSourceSelector(peers)
	sel.Score = rank.Score
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{{Peer: "carol", Transport: network.TransportWebRTC}}
	}
	d := network.NewDirectFetcher(peers, sel)

	if got := sel.Known(); len(got) == 0 || got[0] != "carol" {
		t.Fatalf("test setup: Known() = %v, want carol first — without that the ordering rule is unobservable", got)
	}
	note, err := d.Fetch(evtBob.ID)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if note.ID != evtBob.ID {
		t.Fatalf("Fetch = %+v, want bob's event", note)
	}
	if dialer.total() != 0 {
		t.Fatalf("the fetch caused %d dial(s) while a session that holds the content was standing", dialer.total())
	}

	// The same fetcher, the content bob does not hold: now the dial is the right
	// answer, and it is exactly one. Without this half the test would be
	// consistent with a fetcher that never dials anyone at all.
	note2, err := d.Fetch(evtCarol.ID)
	if err != nil {
		t.Fatalf("Fetch(carol's event): %v, want the dial leg to answer what the session cannot", err)
	}
	if note2.ID != evtCarol.ID {
		t.Fatalf("Fetch = %+v, want carol's event", note2)
	}
	if dialer.total() != 1 {
		t.Fatalf("%d dial(s) across both fetches, want exactly 1", dialer.total())
	}
}

// TestDirectFetcher_DemandDiallingIsBoundedByTheHopBudget is the doctrine 3
// assertion for this leg, and it reads the ratchet: more dialable candidates
// than BudgetSignalingOffersPerFetch (the default constructor budget), a
// content nobody holds, and the dial count must stop at the symbol, whatever
// the symbol is edited to. The address book must not become a fan-out.
func TestDirectFetcher_DemandDiallingIsBoundedByTheHopBudget(t *testing.T) {
	peers := network.NewPeerManager()
	dialer := newTablePeerDialer(network.TransportWebRTC)
	var addrs []network.PeerAddr
	for i := 0; i < network.BudgetSignalingOffersPerFetch+2; i++ {
		p := network.PeerID(fmt.Sprintf("peer-%02d", i))
		dialer.conns[p] = &scriptedPeerConn{peer: p, err: &network.NotHeldError{}}
		addrs = append(addrs, network.PeerAddr{Peer: p, Transport: network.TransportWebRTC})
	}
	peers.RegisterDialer(dialer)

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr { return addrs }
	// No MaxHops override: the production default is the behaviour under
	// test here, and the binding of that default to the budget symbol is
	// asserted in budgets_test.go.
	d := network.NewDirectFetcher(peers, sel)

	if _, err := d.Fetch("absent"); !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch = %v, want ErrNoDirectSource", err)
	}
	if got := dialer.total(); got != network.BudgetSignalingOffersPerFetch {
		t.Fatalf("%d dial(s) attempted, want exactly the budget %d — the bound has to cover dialling, not just asking",
			got, network.BudgetSignalingOffersPerFetch)
	}
}

// TestDirectFetcher_AFailedDialCostsAHop: a dial that failed still sent
// signalling, so it is a hop. With a budget of one the second candidate never
// gets tried, which is the whole content of the rule.
func TestDirectFetcher_AFailedDialCostsAHop(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	build := func(t *testing.T) (*network.DirectFetcher, *tablePeerDialer) {
		t.Helper()
		peers := network.NewPeerManager()
		dialer := newTablePeerDialer(network.TransportWebRTC)
		dialer.fail["alice"] = true
		dialer.conns["zoe"] = &scriptedPeerConn{peer: "zoe", body: raw}
		peers.RegisterDialer(dialer)
		sel := network.NewSourceSelector(peers)
		sel.Dialables = func() []network.PeerAddr {
			return []network.PeerAddr{
				{Peer: "alice", Transport: network.TransportWebRTC},
				{Peer: "zoe", Transport: network.TransportWebRTC},
			}
		}
		return network.NewDirectFetcher(peers, sel), dialer
	}

	t.Run("budget of one", func(t *testing.T) {
		d, dialer := build(t)
		d.MaxHops = 1
		if _, err := d.Fetch(evt.ID); !errors.Is(err, network.ErrNoDirectSource) {
			t.Fatalf("Fetch = %v, want the failed dial to consume the only hop", err)
		}
		if dialer.dialed["zoe"] != 0 {
			t.Fatalf("zoe was dialed %d time(s), want 0 — alice's failed dial should have spent the budget", dialer.dialed["zoe"])
		}
	})

	t.Run("budget of two", func(t *testing.T) {
		d, dialer := build(t)
		d.MaxHops = 2
		if _, err := d.Fetch(evt.ID); err != nil {
			t.Fatalf("Fetch: %v, want the second hop to reach zoe", err)
		}
		if dialer.dialed["zoe"] != 1 {
			t.Fatalf("zoe was dialed %d time(s), want 1", dialer.dialed["zoe"])
		}
	})
}

// TestDirectFetcher_AnAddressNoDialerSpeaksCostsNoHop: an address over a path
// with no registered dialer is not a way to reach anyone. Charging it would let
// a stale entry in the address book starve the candidate behind it, which is
// the same failure the bare-PeerID suggestion case guards (and for the same
// reason: no work was done, so nothing is spent).
func TestDirectFetcher_AnAddressNoDialerSpeaksCostsNoHop(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", err: &network.NotHeldError{Suggest: "ghost"}})
	dialer := newTablePeerDialer(network.TransportWebRTC)
	dialer.conns["zoe"] = &scriptedPeerConn{peer: "zoe", body: raw}
	peers.RegisterDialer(dialer) // webrtc only — nothing speaks yggdrasil here

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{
			{Peer: "ghost", Transport: network.TransportYggdrasil, Addr: "ygg:ghost"},
			{Peer: "zoe", Transport: network.TransportWebRTC},
		}
	}
	d := network.NewDirectFetcher(peers, sel)
	d.MaxHops = 2 // bob's answer plus zoe, if ghost is free

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v, want ghost's undialable address to cost nothing (bob tried, then zoe dialled)", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch = %+v, want zoe's event", note)
	}
	if dialer.dialed["ghost"] != 0 {
		t.Fatalf("an address over an unregistered transport was dialed %d time(s), want 0", dialer.dialed["ghost"])
	}
}

// TestDirectFetcher_EvictsASessionThatSaidItIsGone: a peer plane whose sessions
// retire on their own (idle, ServeTTL) has to notice, or every later fetch pays
// a hop rediscovering what the peer already told us.
func TestDirectFetcher_EvictsASessionThatSaidItIsGone(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	dead := &closeTrackingPeerConn{scriptedPeerConn: scriptedPeerConn{
		peer: "bob", err: fmt.Errorf("rtc: session retired after an idle window: %w", network.ErrSessionGone),
	}}
	peers.Register(dead)
	peers.Register(&scriptedPeerConn{peer: "zoe", body: raw})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	if _, err := d.Fetch(evt.ID); err != nil {
		t.Fatalf("Fetch: %v, want zoe to answer after bob's session was dropped", err)
	}
	if _, ok := peers.Connected("bob"); ok {
		t.Fatal("a session that named itself gone is still pooled")
	}
	if !dead.closed {
		t.Fatal("the dead session was forgotten but never closed")
	}
}

// TestDirectFetcher_KeepsASessionThatMerelyDeclined is the other half of the
// rule, and the one a naive implementation gets wrong: ticket 05's gate refuses
// on a window, so a refusal twice an hour is a rate limit rather than a broken
// connection. Dropping the session on it would re-pay a handshake per refused
// fetch — the cost this plane exists to remove.
func TestDirectFetcher_KeepsASessionThatMerelyDeclined(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	refused := &closeTrackingPeerConn{scriptedPeerConn: scriptedPeerConn{
		peer: "bob", err: &network.ServeDeclined{Reason: network.ReasonExhausted, Verdict: network.VerdictUnknown},
	}}
	peers.Register(refused)
	peers.Register(&scriptedPeerConn{peer: "zoe", body: raw})
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	if _, err := d.Fetch(evt.ID); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if _, ok := peers.Connected("bob"); !ok {
		t.Fatal("a refusal retired the session — a windowed gate would then cost a fresh handshake per ask")
	}
	if refused.closed {
		t.Fatal("a refused ask closed the association")
	}
}

// TestDirectFetcher_KeepsASessionThatServedBadBytes: unverifiable bytes are a
// content verdict about what the peer's store held, not a transport verdict
// about the association, and the next candidate may be reached over the very
// same session.
func TestDirectFetcher_KeepsASessionThatServedBadBytes(t *testing.T) {
	peers := network.NewPeerManager()
	liar := &scriptedPeerConn{peer: "bob", body: []byte(`{"id":"` + junkID + `"}`)}
	peers.Register(liar)
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))

	if _, err := d.Fetch(junkID); !errors.Is(err, network.ErrNoDirectSource) {
		t.Fatalf("Fetch = %v, want the forged body rejected", err)
	}
	if _, ok := peers.Connected("bob"); !ok {
		t.Fatal("bad bytes retired the session")
	}
}

var junkID = "0000000000000000000000000000000000000000000000000000000000000000"

// TestDirectFetcher_FollowsASuggestionIntoADial: the declining peer named
// someone we are not connected to but do have an address for — the case the
// old sessions-only fetcher had to skip. A suggestion is a name; the address
// book is what turns it into a reachable peer.
func TestDirectFetcher_FollowsASuggestionIntoADial(t *testing.T) {
	evt, raw := signedEvent(t, "hi")
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "bob", err: &network.NotHeldError{Suggest: "carol"}})
	dialer := newTablePeerDialer(network.TransportWebRTC)
	dialer.conns["carol"] = &scriptedPeerConn{peer: "carol", body: raw}
	peers.RegisterDialer(dialer)

	sel := network.NewSourceSelector(peers)
	sel.Dialables = func() []network.PeerAddr {
		return []network.PeerAddr{{Peer: "carol", Transport: network.TransportWebRTC}}
	}
	d := network.NewDirectFetcher(peers, sel)
	d.MaxHops = 2

	note, err := d.Fetch(evt.ID)
	if err != nil {
		t.Fatalf("Fetch: %v, want bob's suggestion to be dialled rather than skipped", err)
	}
	if note.ID != evt.ID {
		t.Fatalf("Fetch = %+v, want carol's event", note)
	}
}
