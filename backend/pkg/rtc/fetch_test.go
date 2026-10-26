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
