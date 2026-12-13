package relayleg

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The wiring seam's own contract tests: the conversions must not lose
// fields across the rtc↔network boundary, and the config's three states
// must resolve the way the ship posture claims. (The leg itself —
// subscribe, sign, fan out — is what the hyfsim fabric proof exercises
// end to end; nothing here pretends to be that.)

func TestSignalConversionRoundTrip(t *testing.T) {
	mid := "0"
	idx := uint16(1)
	in := rtc.Signal{
		Op: "offer", From: "peerA", To: []string{"peerB", "peerC"},
		Handle: "h42", SHA256: strings.Repeat("ab", 32), CID: "bafyX", Size: 999,
		SDP: "v=0 fake", Reason: "done",
		Ices:   []rtc.IceCandidate{{Candidate: "candidate:1 1 udp 2130706431 127.0.0.1 50000 typ host", SDPMid: &mid, SDPMLineIndex: &idx}},
		SeenOn: []string{"relay1", "relay2"},
	}
	ms := signalTo(in)
	// The wire form must sign clean — the seam feeds SignedNote directly.
	if _, err := ms.SignedNote(nil, social.Contact{Node: social.NewNode(strings.Repeat("11", 32), "")}, time.Now()); err == nil {
		t.Fatal("SignedNote accepted a nil signer") // seam sanity, not the point
	} else if !strings.Contains(err.Error(), "signer") {
		t.Fatalf("unexpected refusal: %v", err)
	}
	// Field census through the round trip: the event drops nothing the
	// session needs (From rides the author on the wire, so it is absent
	// from the outbound struct by design).
	if ms.Op != in.Op || ms.Handle != in.Handle || ms.SHA256 != in.SHA256 || ms.CID != in.CID || ms.Size != in.Size || ms.SDP != in.SDP || ms.Reason != in.Reason {
		t.Fatalf("payload fields lost: %+v", ms)
	}
	if len(ms.Recipients) != 2 || ms.Recipients[0] != "peerB" {
		t.Fatalf("recipients: %v", ms.Recipients)
	}
	if len(ms.Candidates) != 1 || ms.Candidates[0].Candidate != in.Ices[0].Candidate || ms.Candidates[0].SDPMid == nil || *ms.Candidates[0].SDPMid != mid || ms.Candidates[0].SDPMLineIndex == nil || *ms.Candidates[0].SDPMLineIndex != idx {
		t.Fatalf("candidate lost: %+v", ms.Candidates)
	}
	out := signalFrom(ms, in.SeenOn)
	if out.From != "" {
		t.Fatalf("outbound carried a payload From %q — the wire stamps it from the author", out.From)
	}
	if out.Handle != in.Handle || out.SDP != in.SDP || len(out.Ices) != 1 || out.Ices[0].Candidate != in.Ices[0].Candidate {
		t.Fatalf("inbound conversion lost fields: %+v", out)
	}
	if len(out.SeenOn) != 2 || out.SeenOn[0] != "relay1" {
		t.Fatalf("SeenOn provenance not carried from the Note: %v", out.SeenOn)
	}
	// A candidate-less signal converts to a nil pointer both ways, not
	// a zero-valued one the engine would try to parse.
	bare := signalTo(rtc.Signal{Op: "end", To: []string{"x"}, Handle: "h", SHA256: strings.Repeat("cd", 32)})
	if len(bare.Candidates) != 0 {
		t.Fatal("candidate-less signal gained a candidate")
	}
	if n := signalFrom(network.MediaSignal{Op: "end", Handle: "h", SHA256: strings.Repeat("cd", 32)}, nil).Ices; len(n) != 0 {
		t.Fatal("inbound zero candidate became a pointer")
	}
}

func TestStandAfterConnectionTeardownDoesNotPanic(t *testing.T) {
	// The composition root can clear its connection manager while stand's
	// startup goroutine is settling. The old code dereferenced it here and
	// crashed the whole process during an otherwise ordinary shutdown.
	leg := Stand(Deps{
		Conn:   nil,
		Config: rtc.Config{LoopbackOnlyICE: true},
	})
	leg.Stop()
	select {
	case <-leg.doneCh:
	case <-time.After(time.Second):
		t.Fatal("nil-connection stand did not finish")
	}
}

func TestFailurePhaseClassification(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("rtc: no responder for who-has: deadbeef"), "signaling"},
		{errors.New("context deadline exceeded (rtc: waiting for answer)"), "signaling"},
		{errors.New("rtc: fetch with no candidates"), "signaling"},
		{errors.New("rtc: waiting for data channel"), "ice"},
		{errors.New("rtc: no data frame within 10s of the SDP exchange"), "ice"},
		{errors.New("rtc: sha256 mismatch: got aabb…, want ccdd…"), "verify"},
		{errors.New("rtc: truncated: OK promised 9 bytes, END after 4"), "verify"},
		{errors.New("rtc: server error: stream failed"), "transfer"},
		{errors.New("rtc: during transfer"), "transfer"},
		{errors.New("boom"), "transfer"},
	}
	for _, c := range cases {
		if got := FailurePhase(c.err); got != c.want {
			t.Errorf("phase(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}

// TestFallbackRelays pins the outbound publish-set rule: a reply
// answers where its request arrived, and a reply whose provenance is
// empty drops rather than fanning to the whole subscription — "where
// does this response go" has no honest answer then, and guessing is
// exactly the reflection hole SeenOn exists to close. Only the fetcher's
// own who-has, which saw nothing yet, may fall back to this leg's
// subscription relays.
func TestFallbackRelays(t *testing.T) {
	sub := []string{"wss://hub.example"}
	for _, tc := range []struct {
		name string
		sig  rtc.Signal
		want []string
	}{
		{"who-has falls back to the subscription", rtc.Signal{Op: rtc.OpWhoHas}, sub},
		{"fetcher timeout cleanup falls back to the subscription", rtc.Signal{Op: rtc.OpEnd, Reason: rtc.EndFailed}, sub},
		{"responder end without provenance still drops", rtc.Signal{Op: rtc.OpEnd, Reason: rtc.EndCancelled}, nil},
		{"reply without provenance drops", rtc.Signal{Op: rtc.OpAnswer}, nil},
		{"provenance wins for who-has", rtc.Signal{Op: rtc.OpWhoHas, SeenOn: []string{"wss/where-it-was-heard"}}, []string{"wss/where-it-was-heard"}},
		{"provenance wins for replies", rtc.Signal{Op: rtc.OpHave, SeenOn: []string{"wss/request-came-from"}}, []string{"wss/request-came-from"}},
	} {
		if got := fallbackRelays(tc.sig, sub); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
