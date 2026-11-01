package network

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// TestPeerSignalWireShape pins what a relay — and a thesis reader — may
// see of a peer-plane signaling event: {p, h, expiration} and nothing
// else. The absence of the x tag is the point: the blob plane's sha256 is
// what a dial has no honest value for, and this kind exists so it never
// has to invent one. SDP lives only in Content, so p-tag scoping is what
// keeps it private.
func TestPeerSignalWireShape(t *testing.T) {
	signer, author, pub := signalFixture(t)
	at := time.Now()

	note, err := (PeerSignal{
		Op: "offer", Handle: "p1", SDP: "v=0…",
		Recipients: []string{pub},
	}).SignedNote(signer, author, at)
	if err != nil {
		t.Fatalf("SignedNote: %v", err)
	}
	var evt nostr.Event
	if err := json.Unmarshal(note.Raw, &evt); err != nil {
		t.Fatalf("unmarshal raw: %v", err)
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		t.Fatalf("raw does not verify: ok=%v err=%v", ok, err)
	}
	if !evt.CheckID() || evt.ID != note.ID {
		t.Fatalf("id drift: raw %v note %s", evt.CheckID(), note.ID)
	}
	if evt.Kind != KindPeerSignal {
		t.Fatalf("kind %d, want %d", evt.Kind, KindPeerSignal)
	}
	var ps, hs, exps int
	for _, tag := range evt.Tags {
		switch tag[0] {
		case "p":
			ps++
			if tag[1] != pub {
				t.Fatalf("p tag: %v", tag)
			}
		case "h":
			hs++
			if tag[1] != "p1" {
				t.Fatalf("h tag: %v", tag)
			}
		case "expiration":
			exps++
			ts, err := strconv.ParseInt(tag[1], 10, 64)
			if err != nil {
				t.Fatalf("expiration tag %q: %v", tag[1], err)
			}
			want := at.Add(SignalExpirationTTL).Unix()
			if ts < want-1 || ts > want+1 {
				t.Fatalf("expiration %d, want ~%d", ts, want)
			}
		case "x":
			t.Fatal("x tag on a peer signal — a dial names no blob")
		default:
			t.Fatalf("unexpected public tag %q — the relay-visible surface is p/h/expiration only", tag[0])
		}
	}
	if ps != 1 || hs != 1 || exps != 1 {
		t.Fatalf("tag census p=%d h=%d exp=%d", ps, hs, exps)
	}
	var payload PeerSignal
	if err := json.Unmarshal([]byte(note.Content), &payload); err != nil {
		t.Fatalf("content: %v", err)
	}
	if payload.From != pub {
		t.Fatalf("payload From %q, want author %q", payload.From, pub)
	}
	if !slices.Equal(note.Mentions, []string{pub}) {
		t.Fatalf("Mentions not carried on the Note: %v", note.Mentions)
	}
}

// TestPeerSignalRoundTripsEveryOp walks the four ops through the exact
// bytes a leg would hand back, so the trickiest payload of the family —
// the ice candidate, with its two optional pointers — is proven to survive
// JSON rather than assumed to. The order of the rows is the dial's order.
func TestPeerSignalRoundTripsEveryOp(t *testing.T) {
	signer, author, peer := signalFixture(t)
	at := time.Now()
	mid := "0"
	idx := uint16(1)

	rows := []struct {
		name string
		sig  PeerSignal
	}{
		{"offer", PeerSignal{Op: "offer", Handle: "hh", SDP: "v=0 offer"}},
		{"answer", PeerSignal{Op: "answer", Handle: "hh", SDP: "v=0 answer"}},
		{"ice", PeerSignal{Op: "ice", Handle: "hh", Candidate: &SignalCandidate{
			Candidate: "candidate:1 1 udp 2122260223 127.0.0.1 50000 typ host",
			SDPMid:    &mid, SDPMLineIndex: &idx,
		}}},
		{"end", PeerSignal{Op: "end", Handle: "hh", Reason: "done"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			in := row.sig
			in.Recipients = []string{peer}
			note, err := in.SignedNote(signer, author, at)
			if err != nil {
				t.Fatalf("SignedNote: %v", err)
			}
			got, ok := ParsePeerSignal(note)
			if !ok {
				t.Fatalf("own note does not parse: %s", note.Content)
			}
			if got.Op != in.Op || got.Handle != in.Handle || got.SDP != in.SDP || got.Reason != in.Reason {
				t.Fatalf("fields drifted: %+v", got)
			}
			if (got.Candidate == nil) != (in.Candidate == nil) {
				t.Fatalf("candidate presence: %+v", got.Candidate)
			}
			if in.Candidate != nil {
				// Field by field: SignalCandidate holds *string and
				// *uint16, so comparing the structs would compare
				// addresses and fail on every round trip.
				gc, ic := *got.Candidate, *in.Candidate
				if gc.Candidate != ic.Candidate {
					t.Fatalf("candidate line: %q want %q", gc.Candidate, ic.Candidate)
				}
				if (gc.SDPMid == nil) != (ic.SDPMid == nil) ||
					(gc.SDPMid != nil && *gc.SDPMid != *ic.SDPMid) {
					t.Fatalf("sdpMid: %v want %v", gc.SDPMid, ic.SDPMid)
				}
				if (gc.SDPMLineIndex == nil) != (ic.SDPMLineIndex == nil) ||
					(gc.SDPMLineIndex != nil && *gc.SDPMLineIndex != *ic.SDPMLineIndex) {
					t.Fatalf("sdpMLineIndex: %v want %v", gc.SDPMLineIndex, ic.SDPMLineIndex)
				}
			}
			if !slices.Equal(got.Recipients, []string{peer}) {
				t.Fatalf("recipients: %v", got.Recipients)
			}
		})
	}
}

// TestPeerSignalNamesExactlyOneRecipientEveryOp: on this plane there is no
// broadcast op at all, not even a lenient one, because a dial always knows
// the peer it wants. Both directions of the rule are checked — zero
// recipients (would be a broadcast) and two (would let a peer learn a third
// party's SDP).
func TestPeerSignalNamesExactlyOneRecipientEveryOp(t *testing.T) {
	signer, author, peer := signalFixture(t)
	at := time.Now()

	for _, op := range peerSignalOps {
		for _, caseName := range []string{"none", "two"} {
			recips := []string(nil)
			if caseName == "two" {
				recips = []string{peer, peer}
			}
			sig := PeerSignal{Op: op, Handle: "h", SDP: "v=0", Recipients: recips}
			if _, err := sig.SignedNote(signer, author, at); err == nil {
				t.Fatalf("%s with %s recipients was built", op, caseName)
			}
		}
	}
	one := PeerSignal{Op: "offer", Handle: "h", SDP: "v=0", Recipients: []string{peer}}
	if _, err := one.SignedNote(signer, author, at); err != nil {
		t.Fatalf("one recipient refused: %v", err)
	}
}

// TestPeerSignalVocabularyIsClosed is the two-planes-one-fabric rule. The
// blob ops must not parse here and the peer ops must not parse there: the
// closed vocabularies are what let one relay subscription carry two
// protocols without either reading the other's messages, and relays cannot
// be configured for these kinds, so parse-time strictness is the only gate.
func TestPeerSignalVocabularyIsClosed(t *testing.T) {
	signer, author, peer := signalFixture(t)
	at := time.Now()

	for _, op := range []string{"who-has", "have", "choose", "ping"} {
		sig := PeerSignal{Op: op, Handle: "h", SDP: "v=0", Recipients: []string{peer}}
		if _, err := sig.SignedNote(signer, author, at); err == nil {
			t.Fatalf("blob-plane/unknown op %q built on the peer kind", op)
		}
		body, _ := json.Marshal(PeerSignal{Op: op, Handle: "h"})
		if _, ok := ParsePeerSignal(Note{Kind: KindPeerSignal, Content: string(body), Author: author}); ok {
			t.Fatalf("blob-plane/unknown op %q parsed on the peer kind", op)
		}
	}

	// The same note, kind-guarded in both directions: a signed media
	// signal is never a peer signal, and a signed peer signal is never a
	// media signal (which also proves the sha256 requirement did not
	// silently migrate onto the peer plane).
	media, err := (MediaSignal{Op: "offer", Handle: "h", SHA256: strings.Repeat("ab", 32),
		Recipients: []string{peer}}).SignedNote(signer, author, at)
	if err != nil {
		t.Fatalf("media SignedNote: %v", err)
	}
	if _, ok := ParsePeerSignal(media); ok {
		t.Fatal("media signal parsed as a peer signal")
	}
	peerNote, err := (PeerSignal{Op: "offer", Handle: "h", SDP: "v=0",
		Recipients: []string{peer}}).SignedNote(signer, author, at)
	if err != nil {
		t.Fatalf("peer SignedNote: %v", err)
	}
	if _, ok := ParseMediaSignal(peerNote); ok {
		t.Fatal("peer signal parsed as a media signal")
	}
}

// TestParsePeerSignalFromFromAuthor: a payload claiming a different sender
// is display noise; identity is the event author, always. This is the
// invariant every serve decision on the peer plane is going to rest on —
// ticket 05's policy asks "who requested", and that question is only
// answerable because parse refuses to believe the payload.
func TestParsePeerSignalFromFromAuthor(t *testing.T) {
	_, author, pub := signalFixture(t)
	lie := "0000000000000000000000000000000000000000000000000000000000000000"
	body, _ := json.Marshal(PeerSignal{Op: "offer", From: lie, Handle: "h", SDP: "v=0"})
	note := Note{
		Kind: KindPeerSignal, Content: string(body), Author: author,
		Mentions: []string{pub}, Timestamp: time.Now(),
	}
	got, ok := ParsePeerSignal(note)
	if !ok {
		t.Fatal("valid offer rejected")
	}
	if got.From != pub {
		t.Fatalf("From %q, want author %q — the payload lie was believed", got.From, pub)
	}
	if !slices.Equal(got.Recipients, []string{pub}) {
		t.Fatalf("recipients: %v", got.Recipients)
	}

	// A handle-less payload is not decodable as a session message either:
	// without a handle there is no session to route it to.
	noHandle, _ := json.Marshal(PeerSignal{Op: "answer", SDP: "v=0"})
	if _, ok := ParsePeerSignal(Note{Kind: KindPeerSignal, Content: string(noHandle), Author: author}); ok {
		t.Fatal("handle-less answer parsed")
	}
}

// TestPeerSignalIsNotACoordinationKind pins a deliberate absence. The
// coordination lists drive the responder leg's subscription and the
// Mirror's no-re-broadcast rule; the rtc leg stands its own p-tagged
// subscription over 21006 and 21008 instead, so listing either kind there
// would hand the same events to two consumers. If someone adds 21008 to
// those lists on purpose, they must delete this test with a reason.
func TestPeerSignalIsNotACoordinationKind(t *testing.T) {
	kinds := CoordinationKinds()
	for _, k := range []int{KindPeerSignal, KindMediaSignal} {
		if IsCoordinationKind(k) {
			t.Fatalf("kind %d listed as coordination — the rtc leg subscribes it itself", k)
		}
		if slices.Contains(kinds, k) {
			t.Fatalf("kind %d in CoordinationKinds() — the responder leg would double-subscribe", k)
		}
	}
}
