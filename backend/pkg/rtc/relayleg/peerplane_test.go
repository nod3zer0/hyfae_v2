package relayleg

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// StandPeerPlane's composition, asserted at the seams the ticket named. These are
// not stylistic checks: every step it performs has an order that compiles and a
// failure mode that is silent, and the assertions below are each one of those
// failures made visible.
//
// The legs here stand with no relay dialer registered, which is deliberate: with
// nothing to dial, the subscription fails at once and the leg logs it, so the test
// touches no network — and the two things under test (the pool's dialer table, and
// which kinds the leg grows ears for) are decided before any relay is involved.

// planeDeps is the media leg a root would hand the composition: loopback ICE
// posture so no STUN is consulted, and a source that exists only so Stand has
// somewhere to install (and later remove) its fetch closure.
func planeDeps(self string, conn *network.ConnectionManager) Deps {
	return Deps{
		Conn:       conn,
		SelfPubkey: self,
		Media:      &media.Media{},
		Source:     &media.WebRTCSource{},
		Config:     rtc.Config{LoopbackOnlyICE: true},
	}
}

// TestStandPeerPlanePutsTheLegInThePool is the assertion the 04d list asked for by
// name — `peers.CanDial(network.TransportWebRTC)` after registration — because the
// failure it guards is the one nobody sees: a Dialables list full of announcements
// and no dialer behind them reads as a network with no hyfae peers in it, with no
// hop, no error and no log.
func TestStandPeerPlanePutsTheLegInThePool(t *testing.T) {
	peers := network.NewPeerManager()
	if peers.CanDial(network.TransportWebRTC) {
		t.Fatal("a fresh pool already dials WebRTC — then this test could not tell registration from an empty table")
	}

	leg, fetcher := StandPeerPlane(PeerPlaneDeps{
		Deps: planeDeps(legSelf, emptyConn(legSelf)),
		Pool: peers,
		View: network.NewNetworkView(),
	})
	t.Cleanup(leg.Stop)

	if !peers.CanDial(network.TransportWebRTC) {
		t.Fatal("the leg stands a peer plane the pool cannot dial: RegisterDialer never ran, so every fetch answers ErrNoDirectSource")
	}
	if fetcher == nil {
		t.Fatal("a peer plane with an address book returned no direct fetcher")
	}
	// The ears, from the leg's own decision rather than the pool's table: a leg
	// that registered a dialer but did not grow 21008 ears would dial out and
	// never hear an offer back, which is the same silence wearing a different hat.
	if got := leg.subscriptionKinds(); len(got) != 2 {
		t.Fatalf("subscriptionKinds = %v, want both signaling kinds — the peer plane was asked for and not stood", got)
	}
}

// TestStandPeerPlaneWithoutAPoolIsAMediaLeg covers the off posture, which is what
// config.mediaWebrtc.peerPlane=false and every nowebrtc build produce. The trap it
// pins is a panic: Leg.PeerDialer returns nil when there is no plane precisely so a
// root can check it, and PeerManager.RegisterDialer calls d.Transport() on the map
// key — registering that nil is a crash at boot rather than a node that does not
// dial peers.
func TestStandPeerPlaneWithoutAPoolIsAMediaLeg(t *testing.T) {
	peers := network.NewPeerManager()

	leg, fetcher := StandPeerPlane(PeerPlaneDeps{
		Deps: planeDeps(legSelf, emptyConn(legSelf)),
		Pool: nil,
		View: network.NewNetworkView(),
	})
	t.Cleanup(leg.Stop)

	if fetcher != nil {
		t.Fatal("a node with no peer plane was handed a direct fetcher — it would answer \"no direct source\" after doing the work of deciding there was one")
	}
	if peers.CanDial(network.TransportWebRTC) {
		t.Fatal("the pool can dial WebRTC on a node that stands no peer plane")
	}
	if got := leg.subscriptionKinds(); len(got) != 1 || got[0] != network.KindMediaSignal {
		t.Fatalf("subscriptionKinds = %v, want 21006 only — this node would be reading offers it cannot answer", got)
	}
}

// TestStandPeerPlaneWithoutAViewDialsButDoesNotFetch is the fetch-only half of the
// switch's meaning: the plane stands (ears, dialer, sessions) and no address book
// is installed, so nothing can name a peer to dial. It is a posture rather than a
// bug — dial on invitation, never on one's own initiative — and it is the shape
// `View: nil` has to keep meaning.
func TestStandPeerPlaneWithoutAViewDialsButDoesNotFetch(t *testing.T) {
	peers := network.NewPeerManager()

	leg, fetcher := StandPeerPlane(PeerPlaneDeps{
		Deps: planeDeps(legSelf, emptyConn(legSelf)),
		Pool: peers,
	})
	t.Cleanup(leg.Stop)

	if fetcher != nil {
		t.Fatal("a nil address book produced a fetcher")
	}
	if !peers.CanDial(network.TransportWebRTC) {
		t.Fatal("the plane is off: an absent address book must not reach the dialer's registration")
	}
}

// emptyConn is a connection manager with no dialer registered: the leg's
// subscription fails at once instead of reaching the network, which is the point of
// running a composition test without a fabric. The plan it computes is still real —
// pinned relays plus the bootstrap seeds — so the path exercised is "dial attempted,
// refused", not "nothing to dial".
func emptyConn(self string) *network.ConnectionManager {
	view := network.NewNetworkView()
	return network.NewConnectionManager(network.NewRendezvous(view, self, nil), view)
}
