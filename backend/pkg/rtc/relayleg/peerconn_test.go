package relayleg

import (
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

// TestPeerDialerNeverConsultsTheAddr is the half of the empty-Addr rule that needs no
// live session: a leg with no peer plane must report the missing plane even when the
// addr carries a plausible dial target, because an implementation that reached for
// addr.Addr would have a string to try here and would try it.
//
// The positive half — a dial that SUCCEEDS with a stale Addr present, and one that
// succeeds with the documented empty Addr — needs a session, so it belongs to the
// fabric proof where two legs stand. Naming it here rather than leaving it out: this
// change ships the adapter with its error table tested and its success path untested.
func TestPeerDialerNeverConsultsTheAddr(t *testing.T) {
	d := peerDialer{l: &Leg{}}
	_, err := d.Dial(network.PeerAddr{
		Peer:      "aabbcc",
		Transport: network.TransportWebRTC,
		Addr:      "/ip4/203.0.113.9/tcp/4001", // somebody else's bookkeeping
	})
	if !errors.Is(err, ErrNoPeerPlane) {
		t.Fatalf("want ErrNoPeerPlane, got %v", err)
	}

	// An empty peer is a caller bug with nothing upstream catching it —
	// PeerManager hands the addr over verbatim and CanDial checks only the transport —
	// so it has to be refused here rather than dialled as "".
	if _, err := d.Dial(network.PeerAddr{Transport: network.TransportWebRTC}); err == nil {
		t.Fatal("a dial naming no peer was accepted")
	}

	if got := d.Transport(); got != network.TransportWebRTC {
		t.Fatalf("transport = %v, want the relay-signaled peer path", got)
	}
}
