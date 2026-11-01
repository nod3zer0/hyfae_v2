package rtc

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	open, err := DecodeFrame(EncodeOpen("ab12", "bafyQ"))
	if err != nil {
		t.Fatalf("OPEN: %v", err)
	}
	if open.Type != FrameOpen || open.SHA256 != "ab12" || open.CID != "bafyQ" {
		t.Fatalf("OPEN round trip: %+v", open)
	}
	// cid is optional
	bare, err := DecodeFrame(EncodeOpen("cd34", ""))
	if err != nil || bare.CID != "" {
		t.Fatalf("OPEN without cid: %+v %v", bare, err)
	}

	ok, err := DecodeFrame(EncodeOK(5 << 20))
	if err != nil || ok.Type != FrameOK || ok.Size != 5<<20 {
		t.Fatalf("OK round trip: %+v %v", ok, err)
	}

	payload := bytes.Repeat([]byte{0xde, 0xad, 0x00, 0x01}, 4)
	data, err := DecodeFrame(EncodeData(payload))
	if err != nil || data.Type != FrameData || !bytes.Equal(data.Data, payload) {
		t.Fatalf("DATA round trip: %+v %v", data, err)
	}

	end, err := DecodeFrame(EncodeEnd("ef56"))
	if err != nil || end.Type != FrameEnd || end.SHA256 != "ef56" {
		t.Fatalf("END round trip: %+v %v", end, err)
	}

	e, err := DecodeFrame(EncodeErr("nope"))
	if err != nil || e.Type != FrameErr || e.Reason != "nope" {
		t.Fatalf("ERR round trip: %+v %v", e, err)
	}
	if e.Code != "" {
		t.Fatalf("EncodeErr stated code %q, want none — the blob plane draws no kind distinction and must not claim one", e.Code)
	}
}

// TestRefusalCodeRoundTrips is the peer plane's ERR payload in both
// directions, including the two edges that matter: an unknown code survives
// decoding rather than killing the session (a newer peer naming a newer kind is
// still stating a refusal), and a frame with no code at all decodes as "" —
// which is what a peer built before the field existed sends.
func TestRefusalCodeRoundTrips(t *testing.T) {
	for _, code := range []string{RefusalNotHeld, RefusalDeclined, RefusalUnavailable, "from-a-newer-build"} {
		f, err := DecodeFrame(EncodeRefusal(code, "", "trust-gate"))
		if err != nil {
			t.Fatalf("decode %q: %v", code, err)
		}
		if f.Type != FrameErr || f.Code != code || f.Reason != "trust-gate" {
			t.Fatalf("ERR round trip = %+v, want code %q and the reason verbatim", f, code)
		}
	}

	// The wire shape a pre-code peer sends: no key at all, not an empty one.
	// Decoding it must not invent a kind, because "no kind" and "some kind"
	// are different answers to the asker.
	f, err := DecodeFrame(append([]byte{FrameErr}, `{"reason":"held but corrupt"}`...))
	if err != nil {
		t.Fatalf("a pre-code ERR frame must still decode: %v", err)
	}
	if f.Code != "" || f.Reason != "held but corrupt" {
		t.Fatalf("pre-code ERR decoded to %+v, want an empty code and the words intact", f)
	}
}

// TestRefusalSuggestIsShapedBeforeAnyoneDialsIt is the guard on the only inbound
// field in this protocol that a node acts on by opening a session to it.
//
// Both directions are asserted because they guard different failures: the encode
// gate stops THIS node emitting a suggestion its own peer table could never match,
// and the decode gate is the one that decides whether a stranger's bytes reach a
// peer-id slot. The decode cases are written as raw JSON on purpose — EncodeRefusal
// sanitises first, so encoding a bad value could never show what decoding does with
// one that arrives from elsewhere.
func TestRefusalSuggestIsShapedBeforeAnyoneDialsIt(t *testing.T) {
	const hex64 = "0f3a91c2b8de47651ae0c93f74b2d86105ea7cc93614bd8f2a70e6d5b190c4f3"

	f, err := DecodeFrame(EncodeRefusal(RefusalNotHeld, hex64, "not here"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f.Suggest != hex64 {
		t.Fatalf("a well-shaped suggestion was lost: %+v", f)
	}

	// Uppercase is real hex and still useless: every peer id it would be compared
	// against is lowercase, so accepting it means a fetcher that asks a stranger
	// nobody named and reports a miss.
	for _, bad := range []string{
		strings.ToUpper(hex64), // real hex, unmatchable: every peer id is lowercase
		hex64[:63],             // one character short
		hex64 + "0",            // one character long
		"carol",                // a label, the shape a human would type
		hex64[:63] + "g",       // right length, not hex
	} {
		dec, err := DecodeFrame(append([]byte{FrameErr}, `{"reason":"x","suggest":"`+bad+`"}`...))
		if err != nil {
			t.Fatalf("decode suggest %q: %v", bad, err)
		}
		if dec.Suggest != "" {
			t.Fatalf("suggest %q survived as %q — a value nothing can match must arrive as nobody named", bad, dec.Suggest)
		}
		if out := EncodeRefusal(RefusalNotHeld, bad, "x"); bytes.Contains(out, []byte("suggest")) {
			t.Fatalf("EncodeRefusal emitted a suggestion it should have dropped: %s", out[1:])
		}
	}
}

func TestFrameRejectsGarbage(t *testing.T) {
	if _, err := DecodeFrame(nil); err == nil {
		t.Fatal("empty frame must error")
	}
	if _, err := DecodeFrame([]byte{99, 'x'}); !errors.Is(err, ErrUnknownFrame) {
		t.Fatalf("unknown type must be ErrUnknownFrame, got %v", err)
	}
	// Control frames carry JSON; malformed bodies are protocol failures,
	// not things to serve bytes to.
	if _, err := DecodeFrame([]byte{FrameOpen, 'n', 'o', 't', 'j', 's', 'o', 'n'}); err == nil {
		t.Fatal("malformed OPEN must error")
	}
	if _, err := DecodeFrame(encodeJSON(FrameOpen, openPayload{})); err == nil {
		t.Fatal("OPEN without sha256 must error")
	}
	if _, err := DecodeFrame(encodeJSON(FrameOK, okPayload{Size: -1})); err == nil {
		t.Fatal("negative-size OK must error")
	}
	// Empty DATA is legal (a zero-length blob's whole body); an empty
	// DATA frame is not a reason to kill a session.
	d, err := DecodeFrame(EncodeData(nil))
	if err != nil || len(d.Data) != 0 {
		t.Fatalf("empty DATA: %+v %v", d, err)
	}
}
