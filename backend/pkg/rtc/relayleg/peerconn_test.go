package relayleg

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestFetchErrorKeepsBothWrappingsOfASessionDeath is the eviction rule's load-bearing
// case: the pool matches on network.ErrSessionGone and a human reads the rest, so a
// mapping that flattens either one costs either a needless handshake or a log line
// that says only "closed".
func TestFetchErrorKeepsBothWrappingsOfASessionDeath(t *testing.T) {
	cause := io.ErrUnexpectedEOF
	in := fmt.Errorf("%w: %w", rtc.ErrSessionClosed, cause)

	got := fetchError(in)
	if !errors.Is(got, network.ErrSessionGone) {
		t.Fatalf("a dead session must match ErrSessionGone or the pool keeps it and every later fetch re-pays the hop: %v", got)
	}
	if !errors.Is(got, rtc.ErrSessionClosed) {
		t.Fatalf("the rtc half of the wrapping was lost: %v", got)
	}
	if !errors.Is(got, cause) {
		t.Fatalf("the reason the session died was lost: %v", got)
	}
}

// TestFetchErrorSeparatesADeathFromADecline is the other direction, and the expensive
// one: a healthy session that was refused must not look dead, or every refused fetch
// costs the pool a handshake to rediscover a peer that was perfectly reachable. That
// is why network.ErrSessionGone is a wrapper target an implementation states rather
// than something a caller infers from "Fetch returned an error".
func TestFetchErrorSeparatesADeathFromADecline(t *testing.T) {
	for _, code := range []string{rtc.RefusalDeclined, rtc.RefusalUnavailable, ""} {
		got := fetchError(&rtc.Refusal{Code: code, Reason: "window spent"})
		if errors.Is(got, network.ErrSessionGone) {
			t.Fatalf("a %q refusal was reported as a session death", code)
		}
		var declined *network.ServeDeclined
		if !errors.As(got, &declined) {
			t.Fatalf("code %q: want a serving decline the fetcher can back off from, got %T (%v)", code, got, got)
		}
		// The verdict stays unknown on purpose: this side ran no policy, and writing
		// one here would put a trust judgement in a log that only the serving peer is
		// entitled to make.
		if declined.Verdict != network.VerdictUnknown {
			t.Fatalf("code %q: verdict = %v, want the honest unknown", code, declined.Verdict)
		}
		if declined.Reason != "window spent" {
			t.Fatalf("code %q: reason = %q, want the peer's own words", code, declined.Reason)
		}
	}
}

// TestFetchErrorCarriesASuggestionAsItsOwnType is why the mapping must produce that
// exact type: the direct fetcher selects it with errors.As and its whole
// suggestion-jump (ADR 0017) is unreachable otherwise. A refusal that arrived as a
// formatted string would behave like a plain miss, which is a silent loss — the
// fetcher still works, just worse, and nothing fails.
func TestFetchErrorCarriesASuggestionAsItsOwnType(t *testing.T) {
	const suggest = "c0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ffee"

	got := fetchError(&rtc.Refusal{Code: rtc.RefusalNotHeld, Reason: "not here", Suggest: suggest})
	var notHeld *network.NotHeldError
	if !errors.As(got, &notHeld) {
		t.Fatalf("a not_held refusal must arrive as *network.NotHeldError, got %T (%v)", got, got)
	}
	if notHeld.Suggest != network.PeerID(suggest) {
		t.Fatalf("suggestion = %q, want it to reach the fetcher's queue-jump intact", notHeld.Suggest)
	}
	if errors.Is(got, network.ErrSessionGone) {
		t.Fatal("a peer that declined is not a dead session")
	}
}

// TestFetchErrorPassesAnUnrecognisedFailureThrough pins the least visible rule in the
// adapter: a deadline or a pion failure is neither a refusal nor a death, and the
// fetcher's own answer to an unknown fetch error — try the next candidate — is already
// right. Wrapping it in either mapped type would teach the fetcher something untrue.
func TestFetchErrorPassesAnUnrecognisedFailureThrough(t *testing.T) {
	in := errors.New("rtc: no data frame before the deadline")
	got := fetchError(in)
	if got != in {
		t.Fatalf("want the error itself, got %T (%v)", got, got)
	}
	var notHeld *network.NotHeldError
	var declined *network.ServeDeclined
	if errors.As(got, &notHeld) || errors.As(got, &declined) || errors.Is(got, network.ErrSessionGone) {
		t.Fatalf("a timeout was classified as a refusal or a death: %v", got)
	}
}

// TestPeerDialerIsAbsentRatherThanFailing keeps the two ways a leg can lack a peer
// plane apart: handing out nil says "this node does not dial peers", which a
// composition root checks once, while handing out a dialer that always errors would
// look like a node that tries and fails — and would panic inside PeerManager.Register
// before either could be noticed.
func TestPeerDialerIsAbsentRatherThanFailing(t *testing.T) {
	if d := (&Leg{}).PeerDialer(); d != nil {
		t.Fatalf("a leg with no peer plane handed out %v, want nil", d)
	}
}

// TestPeerDialerReportsAMissingPlane states what this fixture can prove, which is less
// than it used to claim. The comment here once argued that a dialer reaching for
// addr.Addr "would have a string to try here and would try it" — it would not: dialPeer
// returns ErrNoPeerPlane before any field of the addr is read, so an implementation
// dialling the address fails here for the wrong reason and this test still passes. The
// proof that the pubkey is the rendezvous is TestPeerDialerStandsAUsableSession, which
// dials a real peer with a decoy address in the same addr.
func TestPeerDialerReportsAMissingPlane(t *testing.T) {
	d := peerDialer{l: &Leg{}}
	_, err := d.Dial(network.PeerAddr{
		Peer:      "aabbcc",
		Transport: network.TransportWebRTC,
		Addr:      "/ip4/203.0.113.9/tcp/4001", // somebody else's bookkeeping
	})
	if !errors.Is(err, ErrNoPeerPlane) {
		t.Fatalf("want ErrNoPeerPlane, got %v", err)
	}

	// An empty peer is a caller bug with nothing upstream catching it — PeerManager hands
	// the addr over verbatim and CanDial checks only the transport — so it is refused here
	// rather than dialled as "". Stated plainly, because the assertion is weaker than it
	// looks: rtc.PeerService.Dial refuses an empty pubkey too, so deleting this check would
	// move the refusal one layer down rather than making this line fail. What is pinned is
	// the outcome, not which layer produced it.
	if _, err := d.Dial(network.PeerAddr{Transport: network.TransportWebRTC}); err == nil {
		t.Fatal("a dial naming no peer was accepted")
	}

	if got := d.Transport(); got != network.TransportWebRTC {
		t.Fatalf("transport = %v, want the relay-signaled peer path", got)
	}
}

// TestPeerDialerStandsAUsableSession is the success path the adapter shipped without: the
// dial, the fetch over the session it opened, and the answer this plane owes a caller
// that asks it to push a note.
//
// The address in the addr is a decoy on purpose. This transport's rendezvous is the
// pubkey — a WebRTC peer is reached by publishing signaling addressed to a key, not by
// dialling a host — and a stale address carried in from another transport's bookkeeping
// is a real thing that arrives at a dialer, so reaching the peer with that string present
// proves Dial did not need it. What it cannot prove is that the address is never opened:
// a dialer that tried the address AND the pubkey would pass this as well. That would show
// up in the shape of the dial, not in its outcome, which is why the sentence here says so
// instead of claiming the stronger thing.
func TestPeerDialerStandsAUsableSession(t *testing.T) {
	const id = "5555555555555555555555555555555555555555555555555555555555555555"
	body := []byte(`{"id":"` + id + `","content":"served over a data channel"}`)
	dialer, _ := dialPair(t, body)

	conn, err := peerDialer{l: dialer}.Dial(network.PeerAddr{
		Peer:      legOther,
		Transport: network.TransportWebRTC,
		Addr:      "/ip4/203.0.113.9/tcp/4001", // somebody else's bookkeeping
	})
	if err != nil {
		t.Fatalf("a dial naming a reachable peer failed: %v", err)
	}
	if conn.Peer() != network.PeerID(legOther) {
		t.Fatalf("Peer() = %q, want the key the pool files this session under", conn.Peer())
	}

	rc, err := conn.Fetch(id)
	if err != nil {
		t.Fatalf("fetch over the session the dialer opened: %v", err)
	}
	got, rerr := io.ReadAll(rc)
	rc.Close()
	if rerr != nil || !bytes.Equal(got, body) {
		t.Fatalf("got %q (%v), want the peer's bytes verbatim", got, rerr)
	}

	// The leg this plane does not have, asserted rather than left to a doc comment: a
	// caller that believed a note had been handed over is worse off than one told the
	// rung is missing, and the fetcher's rules about what to retry turn on that
	// difference.
	if err := conn.Deliver([]network.Note{{ID: id}}); !errors.Is(err, ErrNoDirectDelivery) {
		t.Fatalf("Deliver = %v, want the stated absence", err)
	}
}
