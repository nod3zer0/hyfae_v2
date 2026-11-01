package relayleg

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The two pubkeys a dispatched note involves: self is this leg, other is the peer the
// note came from.
const (
	legSelf  = "1111111111111111111111111111111111111111111111111111111111111111"
	legOther = "2222222222222222222222222222222222222222222222222222222222222222"
)

// standLeg builds a leg without touching a network: the services stand because they
// know nothing about relays and need nothing from a plan — the same reason Stand builds
// them before it subscribes — and the subscription is simply absent. What is under test
// here is which service a note is handed to, which happens after that choice.
func standLeg(withPeerPlane bool) *Leg {
	return standLegAs(legSelf, nil, withPeerPlane)
}

// standLegAs is standLeg with the two things a two-leg test has to vary: the pubkey this
// leg answers to, and what its peer plane serves. The pubkeys have to differ, and not
// for tidiness — PeerService.Ingest discards a signal whose From is its own identity, so
// a pair sharing one would each read the other's offer as an echo of itself.
//
// The context is a real cancellable one rather than the background one standLeg used to
// hand out: Leg.cancel is what bounds a handshake in flight and refuses a dial attempted
// after Stop, and a helper that stubbed it to a no-op would leave both of those paths
// looking tested while nothing could fail them.
func standLegAs(self string, ask rtc.PeerAsk, withPeerPlane bool) *Leg {
	cfg := rtc.Config{LoopbackOnlyICE: true}
	ctx, cancel := context.WithCancel(context.Background())
	l := &Leg{
		out: make(chan rtc.Signal, signalBuffer),
		// The pumps' stop signal, because Stop closes it. A leg built without one
		// panics there — which is the same reason Stand makes it before anything can
		// call Stop.
		stopCh: make(chan struct{}),
		ctx:    ctx,
		cancel: cancel,
	}
	l.mgr = rtc.New(cfg, func() string { return self },
		func(context.Context, string) (io.ReadCloser, int64, error) {
			return nil, 0, errors.New("test leg serves no blobs")
		}, l.out)
	if withPeerPlane {
		l.peerOut = make(chan rtc.Signal, signalBuffer)
		l.peers = rtc.NewPeerService(cfg, func() string { return self }, ask, l.peerOut)
	}
	return l
}

// dialPair stands two legs whose peer planes speak to each other directly, each leg's
// outbound channel fed into the other's Ingest. That is all the wire between them needs
// to be, and dropping the relay is what makes the pair a unit test: pkg/rtc/peer_test.go
// ferries two services exactly this way, and what this package wraps around them is the
// leg — the dialer, the adapter and the teardown — none of which exists inside pkg/rtc.
//
// The served bytes are what the second leg answers an ask with; nil makes it refuse with
// the code a miss carries, which is the fetch-and-never-serve posture.
func dialPair(t *testing.T, served []byte) (dialer, server *Leg) {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("pion's js shim drives the browser's RTCPeerConnection and Node has none; " +
			"wasmtest runs this package's logic minus real sessions on purpose")
	}
	ask := func(context.Context, string, string) (io.ReadCloser, int64, error) {
		if served == nil {
			return nil, 0, &rtc.Refusal{Code: rtc.RefusalNotHeld, Reason: "not held here"}
		}
		return io.NopCloser(bytes.NewReader(served)), int64(len(served)), nil
	}
	// Both sides serve, because the direction worth testing is the one the accept
	// hook creates: the node that ACCEPTED the dial asking the peer that dialled it.
	dialer, server = standLegAs(legSelf, ask, true), standLegAs(legOther, ask, true)
	t.Cleanup(func() {
		dialer.Stop()
		server.Stop()
	})
	go ferry(dialer, server)
	go ferry(server, dialer)
	return dialer, server
}

// ferry is one direction of the pair's wire: emitted signals in, Ingest on the far side.
// It leaves on the leg's own stop signal, which is the signal the real pump leaves on, so
// a leg that stops takes its wire down with it instead of stranding a goroutine.
func ferry(from, to *Leg) {
	for {
		select {
		case s := <-from.peerOut:
			to.peers.Ingest(s)
		case <-from.stopCh:
			return
		}
	}
}

// TestPeerLegCancelsItsContext says what the leg's context is for, which is narrower
// than it first looks. A blob session ends inside ServeTTL or FetchCap, so Stop can
// leave in-flight transfers to their own deadlines; a peer session has no such bound, and
// the thing that ends one that already connected is PeerService.Close — asserted on a live
// session in TestLegStopEndsADialerOpenedSession, not here. What the context carries is
// the half a pool close cannot reach: a handshake still in flight when Stop runs dies with
// the leg, and a dial attempted afterwards fails at once instead of standing a session on
// a node that has stopped listening. Stop must kill it, and must do so once.
func TestPeerLegCancelsItsContext(t *testing.T) {
	l := standLeg(true)
	ctx := l.ctx

	l.Stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("Stop did not cancel the leg context, so a handshake in flight outlives the leg")
	}
	l.Stop() // idempotent: a second cancel would panic, a second close would too
}

// TestLegStopEndsADialerOpenedSession is the teardown claim made where it can fail. It
// failed to be testable for a while, and the reason is worth keeping: a leg built by the
// plain helper holds no session, and an assertion about a context being cancelled stays
// green while every pion engine in the node leaks. So this one dials for real, stops the
// leg, and asks the session — through the adapter the fetcher would use — whether it is
// dead. Delete the PeerService.Close call from Stop and this is the test that goes red;
// the leg's context would still cancel, and would still end nothing, because Dial
// registers a session in the plane before its handshake completes and Close retires
// everything registered there.
func TestLegStopEndsADialerOpenedSession(t *testing.T) {
	const id = "4444444444444444444444444444444444444444444444444444444444444444"
	body := []byte(`{"id":"` + id + `"}`)
	dialer, _ := dialPair(t, body)

	conn, err := peerDialer{l: dialer}.Dial(network.PeerAddr{
		Peer:      legOther,
		Transport: network.TransportWebRTC,
	})
	if err != nil {
		t.Fatalf("the pair did not dial: %v", err)
	}

	dialer.Stop()
	if _, err := conn.Fetch(id); !errors.Is(err, network.ErrSessionGone) {
		t.Fatalf("a session that outlived its leg answered %v — Stop must end it through the "+
			"peer plane, or a stopped node keeps pion engines and their UDP sockets alive", err)
	}

	// The context's own job, stated as the failure it prevents: a dial attempted after
	// Stop would otherwise complete a handshake into a node that has cancelled its own
	// leg and has nothing left to answer with.
	stopped := peerDialer{l: dialer}
	if _, err := stopped.Dial(network.PeerAddr{
		Peer:      legOther,
		Transport: network.TransportWebRTC,
	}); err == nil {
		t.Fatal("a dial attempted after Stop stood a session on a leg that has stopped")
	}
}

// TestAcceptedSessionReachesThePool is the asymmetry the plane ships with, closed: a
// dialled session is returned to whoever dialled it, so the fetcher's pool learns about
// it, while an accepted session is returned to nobody at all — only a goroutine that
// reads it forever. Without the accept hook that peer is connected, healthy and holding
// the event, and sits in neither candidate queue, so nothing fails and no fetch ever
// asks them. Hence the second half of this test, which is the point: the fetch runs in
// the direction that did not exist before the hook — the node that ACCEPTED the dial
// asking the node that made it.
func TestAcceptedSessionReachesThePool(t *testing.T) {
	const id = "6666666666666666666666666666666666666666666666666666666666666666"
	body := []byte(`{"id":"` + id + `","content":"asked for in the accepted direction"}`)
	dialer, server := dialPair(t, body)

	// The same call production makes from Deps.Peers.Pool, rather than a test's own
	// copy of the wrapper: a fixture that reimplements the line it is testing proves
	// the fixture.
	pool := network.NewPeerManager()
	installAcceptHook(server.peers, pool)

	d := peerDialer{l: dialer}
	if _, err := d.Dial(network.PeerAddr{
		Peer:      legOther,
		Transport: network.TransportWebRTC,
	}); err != nil {
		t.Fatalf("the pair did not dial: %v", err)
	}

	// The hook fires when the accepted side's channel opens, which is the same event
	// the dial returns on but not the same goroutine, so this waits rather than
	// assuming the two are ordered.
	deadline := time.Now().Add(5 * time.Second)
	conn, ok := pool.Connected(network.PeerID(legSelf))
	for !ok && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		conn, ok = pool.Connected(network.PeerID(legSelf))
	}
	if !ok {
		t.Fatal("the peer who dialled us never reached the pool, so our own fetches would never think to ask them")
	}

	rc, err := conn.Fetch(id)
	if err != nil {
		t.Fatalf("the registered session could not be fetched over: %v", err)
	}
	got, rerr := io.ReadAll(rc)
	rc.Close()
	if rerr != nil || !bytes.Equal(got, body) {
		t.Fatalf("got %q (%v), want the dialler's bytes verbatim", got, rerr)
	}
}

func TestSubscriptionKindsIsolatesThePeerPlane(t *testing.T) {
	// The claim a stranger can act on: a node that runs no peer plane is not merely
	// uninterested in these events, it is not LISTENING for them — the REQ it sends
	// does not name the kind, so an offer cannot reach it, summon anything on it, or
	// cost it a byte. This is the half of that a relay can see.
	if got := standLeg(false).subscriptionKinds(); !slices.Equal(got, []int{network.KindMediaSignal}) {
		t.Fatalf("a media-only leg subscribes %v, want 21006 alone", got)
	}
	got := standLeg(true).subscriptionKinds()
	if !slices.Contains(got, network.KindMediaSignal) || !slices.Contains(got, network.KindPeerSignal) {
		t.Fatalf("a peer-plane leg subscribes %v, want both kinds on one subscription", got)
	}
}

// TestDispatchRoutesByKindOnly is the routing table: the kind decides the parser, the
// parser decides the service, and nothing else gets to summon the peer plane.
func TestDispatchRoutesByKindOnly(t *testing.T) {
	offer := network.Note{
		Kind:     network.KindPeerSignal,
		Content:  `{"op":"offer","from":"` + legOther + `","handle":"h1","sdp":"v=0"}`,
		Mentions: []string{legSelf},
		Author:   social.Contact{Node: social.NewNode(legOther, "")},
	}

	// A peer plane that exists accepts an offer: this is the assertion that the
	// router hands the note to the service rather than parsing it and forgetting it.
	withPlane := standLeg(true)
	withPlane.dispatch(offer)
	if _, ok := withPlane.peers.Session(legOther); !ok {
		t.Fatal("a valid 21008 offer reached no PeerService — inbound routing is broken")
	}

	// A peer plane that does not exist is not sent anything, and does not fall over
	// when one arrives anyway: a relay is free to hand a node whatever it asked for,
	// so the defensive drop is what makes the media-only posture safe rather than
	// merely unwired.
	standLeg(false).dispatch(offer)

	// And the same rule from the other side: a 21006 payload cannot reach the peer
	// service, because the two op vocabularies are disjoint and the kind is the only
	// thing consulted. Asserted as an absence on the peer side — whether the blob
	// plane took it is manager.go's test, not this package's.
	withPlane.dispatch(network.Note{
		Kind:     network.KindMediaSignal,
		Content:  `{"op":"who-has","from":"` + legOther + `","handle":"h2","sha256":"` + strings.Repeat("a", 64) + `"}`,
		Mentions: []string{legSelf},
		Author:   social.Contact{Node: social.NewNode(legOther, "")},
	})
	if n := len(withPlane.peerOut); n != 0 {
		t.Fatalf("the peer plane emitted %d signal(s) from inbound notes; emissions come from sessions, not routing", n)
	}

	// A kind this leg never asked for is dropped, not guessed at — the fallback that
	// makes adding a coordination kind to the fabric a no-op here rather than a
	// payload parsed under the wrong vocabulary.
	withPlane.dispatch(network.Note{
		Kind:     21007,
		Content:  `{"op":"offer","handle":"h3"}`,
		Mentions: []string{legSelf},
		Author:   social.Contact{Node: social.NewNode(legOther, "")},
	})
}

func TestPeerFallbackRelays(t *testing.T) {
	// Provenance always wins: the anti-reflection rule is the same on both planes, and
	// a reply published anywhere else is a node discussing a peer with bystanders.
	if got := peerFallbackRelays(rtc.Signal{SeenOn: []string{"wss://a"}, Op: rtc.OpAnswer}, []string{"wss://b"}); !slices.Equal(got, []string{"wss://a"}) {
		t.Fatalf("a reply left its provenance: %v", got)
	}
	// What differs from the blob plane is the empty-provenance case, and it differs
	// because this plane's signals are p-tagged to one pubkey: our own dial carries no
	// SeenOn by construction (nothing was seen yet), and dropping those candidates
	// would not refuse a fetch — it would prevent the session from ever connecting,
	// since trickle has no retransmit.
	if got := peerFallbackRelays(rtc.Signal{Op: rtc.OpOffer}, []string{"wss://mine"}); !slices.Equal(got, []string{"wss://mine"}) {
		t.Fatalf("an un-sourced offer was not fanned to the leg's own relays: %v", got)
	}
	// With neither, there is no honest answer to "where does this go".
	if got := peerFallbackRelays(rtc.Signal{Op: rtc.OpOffer}, nil); got != nil {
		t.Fatalf("an emission with nowhere to go produced %v", got)
	}
}

func TestPeerSignalConversionRoundTrip(t *testing.T) {
	// A pointer because "no media id" and "media id 0" are different answers to pion,
	// and a conversion that collapsed the first into the second would connect anyway
	// on a single-mline offer — which is how such a bug survives to a renegotiation.
	mid := "0"
	in := rtc.Signal{
		Op:     rtc.OpIce,
		From:   legOther,
		To:     []string{legSelf},
		Handle: "h7",
		SDP:    "v=0\r\n",
		Reason: "because",
		Ice:    &rtc.IceCandidate{Candidate: "candidate:1 1 udp 2130706431 10.0.0.1 5000 typ host", SDPMid: &mid},
		SeenOn: []string{"wss://heard-on"},
	}
	ps := peerSignalTo(in)
	if ps.Op != in.Op || ps.Handle != in.Handle || ps.SDP != in.SDP || ps.Reason != in.Reason {
		t.Fatalf("outbound conversion lost a field: %+v", ps)
	}
	if len(ps.Recipients) != 1 || ps.Recipients[0] != legSelf {
		t.Fatalf("recipients = %v, want the one p tag this plane speaks", ps.Recipients)
	}
	if ps.Candidate == nil || ps.Candidate.Candidate != in.Ice.Candidate {
		t.Fatalf("a trickle candidate lost a field on the way out: %+v", ps.Candidate)
	}
	if ps.Candidate.SDPMid == nil || *ps.Candidate.SDPMid != mid {
		t.Fatalf("the media id was lost or invented on the way out: %+v", ps.Candidate)
	}
	// The absent case, because it is the one a conversion gets wrong silently: an
	// empty candidate must stay absent rather than become a zero-value one, and a
	// present candidate with no media id must not gain one.
	if peerSignalTo(rtc.Signal{Op: rtc.OpIce, Handle: "h"}).Candidate != nil {
		t.Fatal("a signal with no candidate grew one")
	}
	if noMid := peerSignalTo(rtc.Signal{Op: rtc.OpIce, Handle: "h", Ice: &rtc.IceCandidate{Candidate: "x"}}); noMid.Candidate == nil || noMid.Candidate.SDPMid != nil {
		t.Fatalf("a candidate with no media id gained one: %+v", noMid.Candidate)
	}

	back := peerSignalFrom(ps, []string{"wss://heard-on"})
	if back.Op != in.Op || back.Handle != in.Handle || back.SDP != in.SDP || back.Reason != in.Reason {
		t.Fatalf("inbound conversion lost a field: %+v", back)
	}
	if back.Ice == nil || back.Ice.Candidate != in.Ice.Candidate || back.Ice.SDPMid != in.Ice.SDPMid {
		t.Fatalf("a trickle candidate lost a field on the way in: %+v", back.Ice)
	}
	if !slices.Equal(back.SeenOn, in.SeenOn) {
		t.Fatalf("provenance = %v, want it carried from the note and never the payload", back.SeenOn)
	}
	// The claim that this plane names no blob, stated as an assertion so it stays
	// true: a 21008 payload that grew a sha256 would be a field asserting a fact the
	// kind cannot state, and a conversion is exactly where it would slip in unnoticed.
	if back.SHA256 != "" || back.CID != "" || back.Size != 0 {
		t.Fatalf("a peer-plane signal carried blob fields: %+v", back)
	}
	// Copies, not aliases: the pump fans one signal out to several relays, and a slice
	// edited by one fan-out would change what the next one publishes.
	if len(back.To) == 1 {
		back.To[0] = "mutated"
		if ps.Recipients[0] == "mutated" {
			t.Fatal("recipients alias the source slice")
		}
	}
}
