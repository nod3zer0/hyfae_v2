package rtc

import (
	"context"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
)

// drainTransfer's size discipline, driven directly: a chosen-but-lying
// server is exactly a frame sequence, no pion required. Every refusal
// must land BEFORE the write — the whole point is that nothing a hostile
// server named ends up in the temp dir, so every case asserts the temp
// file is still empty when the error returns.

// TestFetch_NoResponderEmitsFailedEnd pins the timeout cleanup: a holder
// that claimed late must not keep a serve slot warm until ServeTTL after
// the fetcher already gave up. The fetcher's end{failed} tells it to
// release the claim immediately.
func TestFetch_NoResponderEmitsFailedEnd(t *testing.T) {
	out := make(chan Signal, 8)
	m := New(Config{WhoHasWait: time.Millisecond}, func() string { return fetcherPub }, nil, out)

	_, err := m.Fetch(context.Background(), strings.Repeat("ab", 32), "", []string{"holder"})
	if err == nil || !strings.Contains(err.Error(), "no responder") {
		t.Fatalf("Fetch err = %v, want no responder", err)
	}

	sawWho, sawEnd := false, false
	for i := 0; i < 8 && (!sawWho || !sawEnd); i++ {
		select {
		case s := <-out:
			if s.Op == OpWhoHas {
				sawWho = true
			}
			if s.Op == OpEnd && s.Reason == EndFailed {
				sawEnd = true
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out draining signals: sawWho=%v sawEnd=%v", sawWho, sawEnd)
		}
	}
	if !sawWho || !sawEnd {
		t.Fatalf("who-has=%v end-failed=%v; timeout cleanup must emit both", sawWho, sawEnd)
	}
}

func TestDrainTransferRefutesLyingSizes(t *testing.T) {
	out := make(chan Signal, 8)
	m := New(Config{FirstByteCap: time.Second}, func() string { return fetcherPub }, nil, out)

	run := func(name string, frames []Frame, wantSub string) {
		t.Helper()
		fs := &fetchSession{frames: make(chan Frame, len(frames))}
		for _, f := range frames {
			fs.frames <- f
		}
		path, err := m.drainTransfer(context.Background(), fs, strings.Repeat("aa", 32))
		if err == nil {
			blobfile.Remove(path)
			t.Fatalf("%s: lying frame sequence accepted", name)
		}
		if !strings.Contains(err.Error(), wantSub) {
			t.Fatalf("%s: want %q in error %q", name, wantSub, err)
		}
		if path != "" {
			if st, serr := blobfile.Stat(path); serr == nil && st != 0 {
				blobfile.Remove(path)
				t.Fatalf("%s: %d bytes hit disk before the refusal", name, st)
			}
			blobfile.Remove(path)
		}
	}

	run("DATA past OK", []Frame{
		{Type: FrameOK, Size: 1024},
		{Type: FrameData, Data: make([]byte, 4096)},
	}, "oversized")
	run("DATA before OK", []Frame{
		{Type: FrameData, Data: []byte{1}},
	}, "DATA before OK")
	run("second OK restates the size", []Frame{
		{Type: FrameOK, Size: 10},
		{Type: FrameOK, Size: 20},
	}, "second OK")
	run("OK beyond the absolute ceiling", []Frame{
		{Type: FrameOK, Size: maxFetchBytes + 1},
	}, "out of range")
}
