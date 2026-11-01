package relayleg

import (
	"errors"
	"io"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestRefusalOfIsTheWholeMapping is the peer plane's serve-side vocabulary in one
// table. It is exhaustive over ServeFetch's reachable refusals on purpose: the
// failure this function exists to prevent is a refusal that ships with no code, and
// a code nobody emits is as much a bug as a code nobody sets.
func TestRefusalOfIsTheWholeMapping(t *testing.T) {
	const peer = "b0b1c2d3e4f5061728394a5b6c7d8e9f0123456789abcdef0123456789abcdef"

	cases := []struct {
		name string
		in   error
		// wantNoReason is the inverse assertion: a string that must NOT appear. It
		// exists for the not-held cases, where the suggested pubkey has exactly one
		// place to travel (the field) and printing it in the reason as well would ship
		// it twice — the reasoning Refusal.Error() already applies to the same key.
		wantNoReason string
		wantCode     string
		wantSuggest  string
		wantReason   string
	}{
		{
			name:     "a decline with nobody to name",
			in:       &network.NotHeldError{},
			wantCode: rtc.RefusalNotHeld,
			// A sentence, not the error's own text: what this plane states is the fact,
			// and the key that names a peer has a field of its own.
			wantReason:   "does not hold",
			wantNoReason: peer,
		},
		{
			name:        "a decline that names someone",
			in:          &network.NotHeldError{Suggest: network.PeerID(peer)},
			wantCode:    rtc.RefusalNotHeld,
			wantSuggest: peer,
			// The name travels in the field and nowhere else: notHeld.Error() ends with
			// "suggests <hex>", and the fetcher on the other end reads Suggest and drops
			// the reason, so prose there is a duplicate nobody parses.
			wantReason:   "does not hold",
			wantNoReason: peer,
		},
		{
			name:     "a policy refusal carries its verdict and its cause",
			in:       &network.ServeDeclined{Reason: "welcome window spent", Verdict: network.VerdictUnknown},
			wantCode: rtc.RefusalDeclined,
			// Both halves, because "declined" alone cannot tell an asker to wait from
			// an asker to give up.
			wantReason: "unknown: welcome window spent",
		},
		{
			name:       "an error outside the vocabulary gains no kind",
			in:         errors.New("source went away"),
			wantReason: "source went away",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := refusalOf(tc.in)
			refusal, ok := got.(*rtc.Refusal)
			if !ok {
				t.Fatalf("a serve refusal must arrive as *rtc.Refusal, got %T (%v)", got, got)
			}
			if refusal.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", refusal.Code, tc.wantCode)
			}
			if refusal.Suggest != tc.wantSuggest {
				t.Fatalf("suggest = %q, want %q", refusal.Suggest, tc.wantSuggest)
			}
			if !strings.Contains(refusal.Reason, tc.wantReason) {
				t.Fatalf("reason = %q, want it to carry %q", refusal.Reason, tc.wantReason)
			}
			if tc.wantNoReason != "" && strings.Contains(refusal.Reason, tc.wantNoReason) {
				t.Fatalf("reason = %q names the suggested peer as prose as well as in the field: %q",
					refusal.Reason, tc.wantNoReason)
			}
		})
	}
}

// heldSource is the smallest thing that can hold an event: the peer plane asks by id
// and expects the stored bytes verbatim, so a map is the whole fake. Has and
// Snapshot exist because ContentSource demands them and nothing on this path calls
// them — Snapshot in particular is the relay-facing verb, and a peer ask names an id.
type heldSource map[string][]byte

func (s heldSource) Get(id string) (network.Note, bool) {
	raw, ok := s[id]
	if !ok {
		return network.Note{}, false
	}
	return network.Note{ID: id, Raw: raw}, true
}

func (s heldSource) Has(id string) bool { _, ok := s[id]; return ok }

func (s heldSource) Snapshot() []network.Note { return nil }

// TestPeerServeAnswersFromTheSameServerTheFulfillerUses keeps the two rungs honest
// about one fact: PeerServe adds no policy of its own, so what a host grants over a
// direct session is what its ContentSource and (here absent) policy say, byte for
// byte, with the exact length the OK frame needs.
func TestPeerServeAnswersFromTheSameServerTheFulfillerUses(t *testing.T) {
	const id = "1111111111111111111111111111111111111111111111111111111111111111"
	body := []byte(`{"id":"` + id + `"}`)
	src := heldSource{id: body}

	ask := PeerServe(src, nil, nil, nil)
	rc, size, err := ask(t.Context(), "aabbcc", id)
	if err != nil {
		t.Fatalf("a held event with no policy is the pre-gate posture, got %v", err)
	}
	defer rc.Close()
	if size != int64(len(body)) {
		t.Fatalf("size = %d, want %d — the OK frame states this number before a byte moves", size, len(body))
	}
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != string(body) {
		t.Fatalf("served %q (%v), want the stored bytes verbatim", got, err)
	}

	// The miss has to come back as a refusal the frame encoder can read a kind from,
	// not as a bare error — which is the entire reason this file exists.
	if _, _, err := ask(t.Context(), "aabbcc", strings.Repeat("9", 64)); err == nil {
		t.Fatal("an unheld id was served")
	} else {
		var refusal *rtc.Refusal
		if !errors.As(err, &refusal) || refusal.Code != rtc.RefusalNotHeld {
			t.Fatalf("a miss must arrive as a not_held refusal, got %T (%v)", err, err)
		}
	}
}

// TestPeerServeRefusesWhatThePolicyRefuses is the one reason the policy is a
// parameter and not a constant: with a gate in hand, the same held event is declined
// with the gate's own words, and the asker sees a code it can back off from.
func TestPeerServeRefusesWhatThePolicyRefuses(t *testing.T) {
	const id = "2222222222222222222222222222222222222222222222222222222222222222"
	src := heldSource{id: []byte("body")}

	ask := PeerServe(src, denyPolicy{}, nil, nil)
	if _, _, err := ask(t.Context(), "aabbcc", id); err == nil {
		t.Fatal("a denying policy served the event")
	} else {
		var refusal *rtc.Refusal
		if !errors.As(err, &refusal) || refusal.Code != rtc.RefusalDeclined {
			t.Fatalf("a policy refusal must arrive as declined, got %T (%v)", err, err)
		}
		if !strings.Contains(refusal.Reason, "not friends") {
			t.Fatalf("reason = %q, want the policy's own words carried verbatim", refusal.Reason)
		}
	}
}

// denyPolicy is a ServePolicy that says no, which is all of the interface this
// package needs: the arithmetic over verdicts and request classes is
// pkg/v3/network's to test, and this file only needs one answer to be refused.
type denyPolicy struct{}

func (denyPolicy) Decide(string, network.RequestClass) network.Decision {
	return network.Decision{Verdict: network.VerdictDistrusted, Reason: "not friends"}
}
