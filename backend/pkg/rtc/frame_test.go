package rtc

import (
	"bytes"
	"errors"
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
