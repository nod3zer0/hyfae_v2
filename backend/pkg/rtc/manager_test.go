package rtc

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The tests here pair two Managers inside one process over an in-memory
// signal bus — the relay's stand-in — with pion ICE pinned to loopback
// (Config.LoopbackOnlyICE, whose docblock carries the ticket-01 reason).
// Everything above pion is the real production path: real claims, real
// offers, real data-channel frames, real sha256 verification.

const (
	fetcherPub = "f00df00df00df00df00df00df00df00df00df00df00df00df00df00df00df00d"
	serverPub  = "5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e"
)

func memoryOpener(blobs map[string][]byte) BlobOpener {
	return func(_ context.Context, sha string) (io.ReadCloser, int64, error) {
		b, ok := blobs[sha]
		if !ok {
			return nil, 0, errors.New("media: not held")
		}
		return io.NopCloser(bytes.NewReader(b)), int64(len(b)), nil
	}
}

type testPair struct {
	fetcher *Manager
	server  *Manager
	whoHas  atomic.Int64
}

// newTestPair wires fetcher.out → server.Ingest and back. blobs is the
// server's media store by sha256; the fetcher serves nothing (its
// opener is nil — the announce-only posture).
func newTestPair(t *testing.T, blobs map[string][]byte, tune func(*Config)) *testPair {
	t.Helper()
	cfg := Config{
		WhoHasWait:      2 * time.Second,
		JitterMax:       30 * time.Millisecond,
		ServeTTL:        20 * time.Second,
		FetchCap:        20 * time.Second,
		FirstByteCap:    8 * time.Second,
		ChunkSize:       16 << 10,
		LoopbackOnlyICE: true,
	}
	if tune != nil {
		tune(&cfg)
	}
	p := &testPair{}
	fetchOut := make(chan Signal, 256)
	serverOut := make(chan Signal, 256)
	p.fetcher = New(cfg, func() string { return fetcherPub }, nil, fetchOut)
	p.server = New(cfg, func() string { return serverPub }, memoryOpener(blobs), serverOut)
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		for {
			select {
			case s := <-fetchOut:
				if s.Op == OpWhoHas {
					p.whoHas.Add(1)
				}
				p.server.Ingest(s)
			case <-stop:
				return
			}
		}
	}()
	go func() {
		for {
			select {
			case s := <-serverOut:
				p.fetcher.Ingest(s)
			case <-stop:
				return
			}
		}
	}()
	return p
}

func blob(n int) ([]byte, string) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

// TestFetchServeLoopback is the shape of the whole feature in one
// assertion: a who-has crosses the bus, a claim comes back, the SDP pair
// completes over loopback ICE, frames stream on the data channel, and
// the bytes land hashed-correct in a temp file — ADR 0038's entire
// native promise, minus only the relays themselves.
func TestFetchServeLoopback(t *testing.T) {
	data, sum := blob(300 << 10) // straddles ChunkSize: multi-frame transfer
	p := newTestPair(t, map[string][]byte{sum: data}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	path, err := p.fetcher.Fetch(ctx, sum, "", []string{serverPub})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer os.Remove(path)

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read temp: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("served bytes differ: %d vs %d bytes", len(got), len(data))
	}
	if p.whoHas.Load() != 1 {
		t.Fatalf("answered early but re-issued anyway (%d who-has)", p.whoHas.Load())
	}
}

// TestWhoHasReissueThenNoResponder pins the ephemeral-fan-out posture:
// one re-issue at the halfway mark, then ErrNoResponder — the decline
// the media ladder turns into "try HTTP", not an error the user sees.
func TestWhoHasReissueThenNoResponder(t *testing.T) {
	p := newTestPair(t, map[string][]byte{}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := p.fetcher.Fetch(ctx, "aa"+string(make([]byte, 62)), "", []string{serverPub})
	if !errors.Is(err, ErrNoResponder) {
		t.Fatalf("want ErrNoResponder, got %v", err)
	}
	// Give the bus goroutine a moment to have counted the last forward.
	time.Sleep(50 * time.Millisecond)
	if n := p.whoHas.Load(); n != 2 {
		t.Fatalf("want 2 who-has (initial + half-window re-issue), got %d", n)
	}
}

// TestLyingServerFailsHashGate: the sha256 check inside Fetch is the
// transport's own belt — a peer streaming the wrong bytes must fail the
// attempt, unlink the partial file, and leave the ladder free to walk
// on (ticket 01 asserted the same at the ladder gate; this covers the
// tier-internal one).
func TestLyingServerFailsHashGate(t *testing.T) {
	_, sum := blob(64 << 10)
	lie, _ := blob(64 << 10) // right size, wrong bytes, under the honest sha
	p := newTestPair(t, map[string][]byte{sum: lie}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	path, err := p.fetcher.Fetch(ctx, sum, "", []string{serverPub})
	if err == nil {
		os.Remove(path)
		t.Fatal("lying server passed the hash gate")
	}
	if want := "sha256 mismatch"; !strings.Contains(err.Error(), want) {
		t.Fatalf("want %q failure, got %v", want, err)
	}
	if path != "" {
		if _, statErr := os.Stat(path); statErr == nil {
			t.Fatalf("partial file %s survived a failed fetch", path)
		}
	}
}

// TestNoCandidatesDeclinesImmediately: policy says nobody is reachable —
// no wire traffic, instant decline.
func TestNoCandidatesDeclinesImmediately(t *testing.T) {
	p := newTestPair(t, map[string][]byte{}, nil)
	if _, err := p.fetcher.Fetch(context.Background(), "aa", "", nil); err == nil {
		t.Fatal("empty candidate list must decline")
	}
	if n := p.whoHas.Load(); n != 0 {
		t.Fatalf("asked the bus with no candidates (%d who-has)", n)
	}
}

// TestServeConcurrencyCap: with MaxSessions live sessions already held
// for a fetcher, the next who-has from that fetcher goes unanswered even
// though we hold the blob — the served side bounds its own blast radius
// without being asked to.
func TestServeConcurrencyCap(t *testing.T) {
	data, sum := blob(1 << 10)
	p := newTestPair(t, map[string][]byte{sum: data}, func(c *Config) { c.MaxSessions = 1 })
	p.server.mu.Lock()
	p.server.sessions["live"] = &serveSession{
		claim:  serveClaim{handle: "live", fetcher: fetcherPub},
		offer:  make(chan Signal, 1),
		cands:  make(chan Signal, 1),
		end:    make(chan Signal, 1),
		closed: make(chan struct{}),
	}
	p.server.mu.Unlock()

	p.server.Ingest(Signal{Op: OpWhoHas, From: fetcherPub, To: []string{serverPub}, Handle: "h2", SHA256: sum})
	// JitterMax is 30 ms here; a claim — suppressed or not — is decided
	// by then, so sleeping past it and finding no claim is the verdict.
	time.Sleep(300 * time.Millisecond)

	p.server.mu.Lock()
	claims := len(p.server.claims)
	p.server.mu.Unlock()
	if claims != 0 {
		t.Fatalf("capped server still claimed %d handles", claims)
	}
}
