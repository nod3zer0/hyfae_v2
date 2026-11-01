package network_test

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The responder side of the peer plane: who may take bytes, how many, and what
// the welcome window records when the transfer stops early. The relay plane's
// half of this is serve_gate_test.go; these are the same gate and the same
// meter answering on the other rung (relays-as-trackers ticket 04, finding
// four — the direct path used to bypass it entirely).

// policyFunc is a ServePolicy whose answer the test writes down, plus a count
// of how often it was asked: the count is what lets a test assert the *order*
// of the serving decision, which is the difference between "a declined peer
// costs its window nothing" and a comment claiming so.
type policyFunc struct {
	fn    func(requester string, what network.RequestClass) network.Decision
	asked int
}

func (p *policyFunc) Decide(requester string, what network.RequestClass) network.Decision {
	p.asked++
	if p.fn == nil {
		return network.Decision{}
	}
	return p.fn(requester, what)
}

// spyMeter wraps a meter to record whether it was touched at all, which is the
// only way to assert "no bookkeeping happened" — a real meter reports its own
// usage and nothing about who asked it to change.
type spyMeter struct {
	inner    network.ContentMeter
	reserves int
	released int64
}

func (s *spyMeter) Reserve(requester string, items int, bytes int64) network.Allowance {
	s.reserves++
	return s.inner.Reserve(requester, items, bytes)
}

func (s *spyMeter) Release(requester string, items int, bytes int64) {
	s.released += bytes
	s.inner.Release(requester, items, bytes)
}

// spent reads one pubkey's window usage, reporting zeros for a peer with no
// row (a meter that never booked anything has no row to show).
func spent(t *testing.T, w *network.WelcomeAllowance, peer string) (int, int64) {
	t.Helper()
	for _, row := range w.Readout() {
		if row.Pubkey == peer {
			return row.ItemsUsed, row.BytesUsed
		}
	}
	return 0, 0
}

func TestDirectServer_ServesTheVerbatimEventAndNamesItsSize(t *testing.T) {
	_, raw := signedEvent(t, "hello")
	src := fakeSource{notes: map[string]network.Note{"n1": {ID: "n1", Raw: raw}}}
	srv := &network.DirectServer{Source: src}

	rc, size, err := srv.ServeFetch("requester", "n1")
	if err != nil {
		t.Fatalf("ServeFetch: %v", err)
	}
	defer rc.Close()
	if size != int64(len(raw)) {
		t.Fatalf("size = %d, want the wire length %d — a framed transport promises this number before a byte moves", size, len(raw))
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatal("served bytes differ from Note.Raw — direct delivery is verbatim or it is a re-encode")
	}
}

// TestDirectServer_ANoGatePostureServesAndBooksNothing tests the nil-Policy
// half: a DirectServer wired with a source and a meter but no policy behaves
// exactly as AnswerFetch always did — bytes out, bookkeeping untouched.
func TestDirectServer_ANoGatePostureServesAndBooksNothing(t *testing.T) {
	_, raw := signedEvent(t, "hello")
	src := fakeSource{notes: map[string]network.Note{"n1": {ID: "n1", Raw: raw}}}
	meter := &spyMeter{inner: network.NewWelcomeAllowance(nil)}
	srv := &network.DirectServer{Source: src, Meter: meter} // no Policy: the pre-gate posture

	rc, _, err := srv.ServeFetch("stranger", "n1")
	if err != nil {
		t.Fatalf("ServeFetch: %v", err)
	}
	rc.Close()
	if meter.reserves != 0 {
		t.Fatalf("Reserve called %d time(s) with no policy installed — an uncapped answer must not book anything", meter.reserves)
	}
}

// TestDirectServer_TheGateSpeaksOnlyForContentItHolds: a peer asking for
// something we do not have is answered by the source, not the policy — and the
// policy is never consulted, so a stranger probing for absent content cannot
// spend a single byte of its welcome window or learn anything about the gate.
func TestDirectServer_TheGateSpeaksOnlyForContentItHolds(t *testing.T) {
	_, raw := signedEvent(t, "hello")
	src := fakeSource{notes: map[string]network.Note{"held": {ID: "held", Raw: raw}}}
	peers := network.NewPeerManager()
	peers.Register(&scriptedPeerConn{peer: "carol"})
	gate := &policyFunc{fn: func(string, network.RequestClass) network.Decision {
		return network.Decision{Verdict: network.VerdictTrusted, Reason: "test", Content: network.NoLimit}
	}}
	srv := &network.DirectServer{Policy: gate, Source: src, Peers: peers}

	_, _, err := srv.ServeFetch("requester", "absent")
	var notHeld *network.NotHeldError
	if !errors.As(err, &notHeld) {
		t.Fatalf("err = %v, want NotHeldError", err)
	}
	if notHeld.Suggest != "carol" {
		t.Fatalf("suggest = %q, want the one other connected peer", notHeld.Suggest)
	}
	if gate.asked != 0 {
		t.Fatalf("policy consulted %d time(s) for content we do not hold", gate.asked)
	}
}

func TestDirectServer_TheGateOwnsTheAnswer(t *testing.T) {
	_, raw := signedEvent(t, "hello")
	src := fakeSource{notes: map[string]network.Note{"n1": {ID: "n1", Raw: raw}}}

	rows := []struct {
		name    string
		content network.Allowance
		verdict network.Verdict
		reason  string
		wantErr bool
	}{
		{"trusted", network.NoLimit, network.VerdictTrusted, "test", false},
		{"window-left", network.Allowance{Items: 32, Bytes: int64(len(raw))}, network.VerdictUnknown, "unknown-requester", false},
		{"distrusted", network.Allowance{}, network.VerdictDistrusted, "wot-distrusted", true},
		// The cap the policy wrote, honoured: 8 bytes is a decision, and an
		// implementation that read any nonzero cap as "yes" would serve 10 KiB
		// past it.
		{"cap-smaller-than-the-event", network.Allowance{Items: 32, Bytes: 8}, network.VerdictUnknown, "unknown-requester", true},
		// An unset Content is "nothing", per Decision's own contract — the
		// fail-closed reading a policy this package has never seen gets.
		{"policy-forgot-to-cap", network.Allowance{}, network.VerdictTrusted, "some-new-gate", true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			gate := &policyFunc{fn: func(string, network.RequestClass) network.Decision {
				return network.Decision{Verdict: row.verdict, Reason: row.reason, Content: row.content}
			}}
			srv := &network.DirectServer{Policy: gate, Source: src}

			rc, size, err := srv.ServeFetch("requester", "n1")
			if !row.wantErr {
				if err != nil {
					t.Fatalf("ServeFetch: %v", err)
				}
				rc.Close()
				return
			}
			if err == nil {
				rc.Close()
				t.Fatalf("served %d bytes after a %s verdict with content %v", size, row.verdict, row.content)
			}
			var declined *network.ServeDeclined
			if !errors.As(err, &declined) {
				t.Fatalf("err = %v, want *ServeDeclined", err)
			}
			// The policy's own strings, verbatim: ticket 08 renders these, and
			// a label invented in the serve path would be a second vocabulary
			// for one decision.
			if declined.Reason != row.reason || declined.Verdict != row.verdict {
				t.Fatalf("declined as %s/%q, want %s/%q", declined.Verdict, declined.Reason, row.verdict, row.reason)
			}
			var notHeld *network.NotHeldError
			if errors.As(err, &notHeld) {
				t.Fatal("a gate refusal reported as \"not held\" — the two are different answers to different questions")
			}
		})
	}
}

// TestDirectServer_BooksWhatActuallyLeft is doctrine 3 on this plane: the
// window records the transfer this node made. The puller here is a session that
// can stop halfway — a peer that reads 1 KiB of a 2 KiB event and hangs up must
// have paid 1 KiB, and the other half has to go back.
func TestDirectServer_BooksWhatActuallyLeft(t *testing.T) {
	note := network.Note{ID: "n1", Raw: bytes.Repeat([]byte("a"), 2000)}
	window := network.NewWelcomeAllowance(func() time.Time { return time.Unix(1700000000, 0) })
	srv := &network.DirectServer{
		Policy: &policyFunc{fn: func(string, network.RequestClass) network.Decision {
			return network.Decision{Verdict: network.VerdictUnknown, Reason: "unknown-requester", Content: network.Allowance{Items: 32, Bytes: network.BudgetWelcomeBytes}}
		}},
		Meter:  window,
		Source: fakeSource{notes: map[string]network.Note{"n1": note}},
	}

	rc, _, err := srv.ServeFetch("stranger", "n1")
	if err != nil {
		t.Fatalf("ServeFetch: %v", err)
	}
	half := make([]byte, 1000)
	if _, err := io.ReadFull(rc, half); err != nil {
		t.Fatalf("ReadFull: %v", err)
	}
	if items, b := spent(t, window, "stranger"); items != 1 || b != 2000 {
		t.Fatalf("window holds %d items/%d B mid-transfer, want the whole reservation booked until Close", items, b)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if items, b := spent(t, window, "stranger"); items != 1 || b != 1000 {
		t.Fatalf("window holds %d items/%d B, want 1 item/1000 B — the unread half must return", items, b)
	}
	// Idempotent: a framing layer that closes on both its success and its error
	// path must not hand back more window than was ever spent.
	rc.Close()
	if items, b := spent(t, window, "stranger"); items != 1 || b != 1000 {
		t.Fatalf("after a second Close the window holds %d items/%d B, want 1 item/1000 B", items, b)
	}
}

// TestDirectServer_ABodyClosedUnreadRefundsTheWholeItem covers the case the
// peer plane actually hits first: the transport refuses the size (rtc caps one
// ask below what a trusted peer may be handed), so the body is closed with
// nothing read and the requester's window must be exactly what it was.
func TestDirectServer_ABodyClosedUnreadRefundsTheWholeItem(t *testing.T) {
	note := network.Note{ID: "n1", Raw: bytes.Repeat([]byte("a"), 2000)}
	window := network.NewWelcomeAllowance(nil)
	srv := &network.DirectServer{
		Policy: &policyFunc{fn: func(string, network.RequestClass) network.Decision {
			return network.Decision{Verdict: network.VerdictUnknown, Reason: "unknown-requester", Content: network.Allowance{Items: 32, Bytes: 4096}}
		}},
		Meter:  window,
		Source: fakeSource{notes: map[string]network.Note{"n1": note}},
	}

	rc, _, err := srv.ServeFetch("stranger", "n1")
	if err != nil {
		t.Fatalf("ServeFetch: %v", err)
	}
	rc.Close()
	if items, b := spent(t, window, "stranger"); items != 0 || b != 0 {
		t.Fatalf("a never-read body left %d items/%d B charged, want 0/0", items, b)
	}
}

// TestDirectServer_UncappedServingTouchesNoBookkeeping: a trusted requester
// takes the first branch, so the meter never runs — and the meter is where a
// bug would live, so its absence is asserted rather than assumed.
func TestDirectServer_UncappedServingTouchesNoBookkeeping(t *testing.T) {
	_, raw := signedEvent(t, "hello")
	meter := &spyMeter{inner: network.NewWelcomeAllowance(nil)}
	srv := &network.DirectServer{
		Policy: &policyFunc{fn: func(string, network.RequestClass) network.Decision {
			return network.Decision{Verdict: network.VerdictTrusted, Reason: "served-us", Content: network.NoLimit}
		}},
		Meter:  meter,
		Source: fakeSource{notes: map[string]network.Note{"n1": {ID: "n1", Raw: raw}}},
	}

	rc, _, err := srv.ServeFetch("friend", "n1")
	if err != nil {
		t.Fatalf("ServeFetch: %v", err)
	}
	if _, err := io.ReadAll(rc); err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	rc.Close()
	if meter.reserves != 0 || meter.released != 0 {
		t.Fatalf("meter saw %d reserves and %d B released for an uncapped answer, want 0/0", meter.reserves, meter.released)
	}
}

// TestDirectServer_ASpentWindowIsAStatedRefusal: the policy said yes (its
// Decide had not been told otherwise) and the meter said no. The reason is the
// exhausted one, not the policy's, because that is what happened.
func TestDirectServer_ASpentWindowIsAStatedRefusal(t *testing.T) {
	_, raw := signedEvent(t, "hello")
	window := network.NewWelcomeAllowance(nil)
	window.Reserve("stranger", network.BudgetWelcomeItems, network.BudgetWelcomeBytes)
	srv := &network.DirectServer{
		Policy: &policyFunc{fn: func(string, network.RequestClass) network.Decision {
			return network.Decision{Verdict: network.VerdictUnknown, Reason: "unknown-requester", Content: network.Allowance{Items: 32, Bytes: 4096}}
		}},
		Meter:  window,
		Source: fakeSource{notes: map[string]network.Note{"n1": {ID: "n1", Raw: raw}}},
	}

	_, _, err := srv.ServeFetch("stranger", "n1")
	var declined *network.ServeDeclined
	if !errors.As(err, &declined) {
		t.Fatalf("err = %v, want a refusal once the window is spent", err)
	}
	if declined.Reason != network.ReasonExhausted {
		t.Fatalf("reason = %q, want %q", declined.Reason, network.ReasonExhausted)
	}
}

// TestDirectServer_ANilSourceDeclinesInsteadOfPanicking: a host that wires the
// server without a store is misconfigured, but the misconfiguration surfaces in
// a path a stranger drives, so it answers as a decline.
func TestDirectServer_ANilSourceDeclinesInsteadOfPanicking(t *testing.T) {
	srv := &network.DirectServer{}
	if _, _, err := srv.ServeFetch("requester", "n1"); err == nil {
		t.Fatal("a server with no source served something")
	} else {
		var notHeld *network.NotHeldError
		if !errors.As(err, &notHeld) {
			t.Fatalf("err = %v, want NotHeldError", err)
		}
	}
}
