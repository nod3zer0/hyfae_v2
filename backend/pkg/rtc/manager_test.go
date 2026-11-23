package rtc

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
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
	if runtime.GOOS == "js" {
		t.Skip("pion's js shim drives the browser's RTCPeerConnection and Node has none; " +
			"wasmtest runs this package's logic minus real sessions on purpose")
	}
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
	if runtime.GOOS == "js" {
		t.Skip("pion's js shim drives the browser's RTCPeerConnection and Node has none; " +
			"wasmtest runs this package's logic minus real sessions on purpose")
	}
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

// TestIngestRoutesOnWinnerOnly: a handle names a session, not a peer —
// every candidate learned it from the same who-has, so routing on the
// handle alone let any candidate abort or steer a transfer it lost.
// After choose only the winner's answer/ice/end may steer the fetch;
// late claimants get end{cancelled} out loud; before choose (winner
// unset) any answer to our who-has is still fair game. The serve side
// is symmetric: only the fetcher a claim names may address its session.
func TestIngestRoutesOnWinnerOnly(t *testing.T) {
	out := make(chan Signal, 16)
	m := New(Config{ServeTTL: 5 * time.Second}, func() string { return fetcherPub }, nil, out)

	const winnerPub = "w1111111111111111111111111111111111111111111111111111111111111111"
	const malloryPub = "m2222222222222222222222222222222222222222222222222222222222222222"
	winner := winnerPub

	fs := &fetchSession{
		haves:  make(chan Signal, 8),
		answer: make(chan Signal, 1),
		cands:  make(chan Signal, 8),
		frames: make(chan Frame, 8),
		opened: make(chan struct{}, 1),
	}
	fs.winner.Store(&winner)
	m.mu.Lock()
	m.fetches["h1"] = fs
	m.mu.Unlock()

	m.Ingest(Signal{Op: OpAnswer, From: malloryPub, Handle: "h1"})
	m.Ingest(Signal{Op: OpIce, From: malloryPub, Handle: "h1", Ices: []IceCandidate{{Candidate: "candidate:x"}}})
	m.Ingest(Signal{Op: OpEnd, From: malloryPub, Handle: "h1", Reason: EndFailed})
	if n := len(fs.answer) + len(fs.cands) + len(fs.frames); n != 0 {
		t.Fatalf("non-winner steered a chosen session (%d signals queued)", n)
	}

	// A claim that arrives after the choose is answered out loud — the
	// Ingest-side cancel is how late jittered claimants get released,
	// since the Fetch goroutine's drain loop may already be behind them.
	m.Ingest(Signal{Op: OpHave, From: malloryPub, Handle: "h1", SHA256: "aa"})
	sawCancel := false
	for len(out) > 0 {
		s := <-out
		if s.Op == OpEnd && s.Reason == EndCancelled && len(s.To) == 1 && s.To[0] == malloryPub {
			sawCancel = true
		}
	}
	if !sawCancel {
		t.Fatal("late claimant never received end{cancelled}")
	}

	m.Ingest(Signal{Op: OpAnswer, From: winnerPub, Handle: "h1", SDP: "sdp"})
	if len(fs.answer) != 1 {
		t.Fatal("winner's answer was dropped")
	}

	ss := &serveSession{
		claim:  serveClaim{handle: "h2", fetcher: fetcherPub, at: time.Now()},
		offer:  make(chan Signal, 1),
		cands:  make(chan Signal, 4),
		end:    make(chan Signal, 1),
		closed: make(chan struct{}),
	}
	m2 := New(Config{ServeTTL: 5 * time.Second}, func() string { return serverPub }, nil, make(chan Signal, 4))
	m2.mu.Lock()
	m2.sessions["h2"] = ss
	m2.mu.Unlock()
	m2.Ingest(Signal{Op: OpOffer, From: malloryPub, Handle: "h2", SDP: "junk"})
	m2.Ingest(Signal{Op: OpEnd, From: malloryPub, Handle: "h2", Reason: EndCancelled})
	if len(ss.offer)+len(ss.end) != 0 {
		t.Fatal("stranger addressed a serve session")
	}
	m2.Ingest(Signal{Op: OpOffer, From: fetcherPub, Handle: "h2", SDP: "real"})
	if len(ss.offer) != 1 {
		t.Fatal("the claim's own fetcher's offer was dropped")
	}
}

// TestClaimGateCountsClaims: MAX_SESSIONS must cover accepted claims,
// not just live sessions — a sessions-only gate is one N who-haves walk
// through with zero sessions in flight, and the re-check at choose
// exists for exactly the window this closes.
func TestClaimGateCountsClaims(t *testing.T) {
	data, sum := blob(1 << 10)
	out := make(chan Signal, 16)
	m := New(Config{MaxSessions: 2, JitterMax: time.Millisecond, ServeTTL: 5 * time.Second},
		func() string { return serverPub }, memoryOpener(map[string][]byte{sum: data}), out)

	for _, h := range []string{"h1", "h2", "h3"} {
		m.Ingest(Signal{Op: OpWhoHas, From: fetcherPub, Handle: h, SHA256: sum})
	}
	time.Sleep(200 * time.Millisecond) // jitter is 1 ms; every claim is decided by now

	m.mu.Lock()
	claims := len(m.claims)
	m.mu.Unlock()
	if claims > 2 {
		t.Fatalf("claim gate counted only sessions: %d claims for a MaxSessions=2 peer", claims)
	}
	haves := 0
	for len(out) > 0 {
		if s := <-out; s.Op == OpHave {
			haves++
		}
	}
	if haves != claims {
		t.Fatalf("%d claims emitted %d haves — the gate and the wire disagree", claims, haves)
	}
}

// TestIntakeBudgetSparesMeaningfulEnd: the per-sender intake budget
// bounds flood damage, and an end that maps to serve state we hold
// REDUCES damage — dropping it leaks the claim until ServeTTL and
// deadlocks the fetcher whose retry storm tripped the budget in the
// first place (live 2026-11-22: dropped ends held "peer serve load
// full" shut while the storm kept cycling). So: over-budget sender, a
// who-has drops at the door, an end for a held claim still retires it,
// and an end that maps to nothing still drops.
func TestIntakeBudgetSparesMeaningfulEnd(t *testing.T) {
	out := make(chan Signal, 8)
	m := New(Config{ServeTTL: 5 * time.Second}, func() string { return serverPub }, nil, out)
	m.mu.Lock()
	m.claims["h1"] = &serveClaim{handle: "h1", fetcher: fetcherPub, sha256: "aa", at: time.Now()}
	m.mu.Unlock()

	// Burn the fetcher's whole signal budget on noise ends — ends for
	// handles we hold nothing for. Each consumes one budget slot.
	for i := range network.BudgetSignalPerSenderMinute {
		m.Ingest(Signal{Op: OpEnd, From: fetcherPub, Handle: fmt.Sprintf("noise%d", i)})
	}

	// Budget spent: a who-has drops at the door.
	m.Ingest(Signal{Op: OpWhoHas, From: fetcherPub, Handle: "h2", SHA256: "bb"})
	m.mu.Lock()
	_, h2Claim := m.claims["h2"]
	m.mu.Unlock()
	if h2Claim {
		t.Fatal("over-budget who-has formed a claim — the budget does not bind")
	}

	// But the meaningful end still retires its claim.
	m.Ingest(Signal{Op: OpEnd, From: fetcherPub, Handle: "h1"})
	m.mu.Lock()
	_, h1Claim := m.claims["h1"]
	m.mu.Unlock()
	if h1Claim {
		t.Fatal("over-budget end left its claim squatting the serve slot")
	}
}

// TestChooseOverCapRefuses: seeding three claims for one fetcher
// simulates the overshoot the claim-time gate cannot see past (two
// concurrent considerClaim passes both fit). The choose that would
// breach the cap must refuse out loud — an unmet promise the fetcher
// waits on silently is worse than a failed source — and clear its claim
// so a later choose can still land.
func TestChooseOverCapRefuses(t *testing.T) {
	out := make(chan Signal, 8)
	m := New(Config{MaxSessions: 2, ServeTTL: 5 * time.Second}, func() string { return serverPub }, nil, out)
	seed := func(h string) {
		m.mu.Lock()
		m.claims[h] = &serveClaim{handle: h, fetcher: fetcherPub, sha256: "aa", at: time.Now()}
		m.mu.Unlock()
	}
	seed("h1")
	seed("h2")
	seed("h3")

	m.Ingest(Signal{Op: OpChoose, From: fetcherPub, Handle: "h1", SHA256: "aa"})

	refused := false
	for len(out) > 0 {
		s := <-out
		if s.Op == OpEnd && s.Reason == EndFailed && s.Handle == "h1" {
			refused = true
		}
	}
	if !refused {
		t.Fatal("over-cap choose neither served nor refused")
	}
	m.mu.Lock()
	_, h1Still := m.claims["h1"]
	_, h1Session := m.sessions["h1"]
	m.mu.Unlock()
	if h1Still || h1Session {
		t.Fatalf("refused choose left claim=%v session=%v", h1Still, h1Session)
	}

	// The deletion made room: load is now two claims, within the cap.
	m.Ingest(Signal{Op: OpChoose, From: fetcherPub, Handle: "h2", SHA256: "aa"})
	m.mu.Lock()
	_, promoted := m.sessions["h2"]
	m.mu.Unlock()
	if !promoted {
		t.Fatal("choose after the refusal failed to promote")
	}
}

// TestPruneMakesRoomForNewClaim: fetch.go's comment promised unseen
// claims expire on their own ServeTTL — for a while that comment was
// false, nothing expired anything. pruneClaimsLocked at the gate is what
// makes it true: a stale claim must not squat its handle, its
// claimsSeen set, or the per-peer load.
func TestPruneMakesRoomForNewClaim(t *testing.T) {
	data, sum := blob(1 << 10)
	stale := time.Now().Add(-time.Hour)
	out := make(chan Signal, 8)
	m := New(Config{ServeTTL: 100 * time.Millisecond, JitterMax: time.Millisecond},
		func() string { return serverPub }, memoryOpener(map[string][]byte{sum: data}), out)
	m.mu.Lock()
	m.claims["h1"] = &serveClaim{handle: "h1", fetcher: fetcherPub, sha256: sum, at: stale}
	m.claimsSeen["h1"] = map[string]time.Time{serverPub: stale}
	m.mu.Unlock()

	m.Ingest(Signal{Op: OpWhoHas, From: fetcherPub, Handle: "h1", SHA256: sum})
	time.Sleep(300 * time.Millisecond)

	m.mu.Lock()
	cl := m.claims["h1"]
	m.mu.Unlock()
	if cl == nil || !cl.at.After(stale) {
		t.Fatalf("stale claim was not reaped and replaced (claim = %+v)", cl)
	}
}

// TestChooseReplacesHandleSession: one session per handle. A choose for
// a reused handle replaces the live record — the old pion session must
// close rather than stream alongside the new one, and closeSession's
// identity guard must keep the NEW record mapped while the old drains.
func TestChooseReplacesHandleSession(t *testing.T) {
	out := make(chan Signal, 8)
	m := New(Config{ServeTTL: 5 * time.Second}, func() string { return serverPub }, nil, out)
	stale := &serveSession{
		claim:  serveClaim{handle: "h1", fetcher: fetcherPub, at: time.Now()},
		offer:  make(chan Signal, 1),
		cands:  make(chan Signal, 1),
		end:    make(chan Signal, 1),
		closed: make(chan struct{}),
	}
	m.mu.Lock()
	m.sessions["h1"] = stale
	m.claims["h1"] = &serveClaim{handle: "h1", fetcher: fetcherPub, at: time.Now()}
	m.mu.Unlock()

	m.Ingest(Signal{Op: OpChoose, From: fetcherPub, Handle: "h1", SHA256: "aa"})

	m.mu.Lock()
	cur := m.sessions["h1"]
	m.mu.Unlock()
	if cur == nil || cur == stale {
		t.Fatal("reused handle's session was not replaced")
	}
	select {
	case <-stale.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("superseded session never closed")
	}
	m.mu.Lock()
	after := m.sessions["h1"]
	m.mu.Unlock()
	if after != cur {
		t.Fatal("closing the old session unmapped the new one")
	}
}

// TestDrainServerCandidatesRunsForSessionLife: the drainer is not a
// one-shot flush at SetRemoteDescription. Server-side srflx candidates
// gather after the offer, always arrive past any single drain, and the
// one-shot went deaf exactly where the fetcher-side lesson said that
// hurts. This pins "still consuming candidates long after the first".
func TestDrainServerCandidatesRunsForSessionLife(t *testing.T) {
	m := New(Config{ServeTTL: 5 * time.Second}, func() string { return serverPub }, nil, make(chan Signal, 4))
	ss := &serveSession{
		claim:  serveClaim{handle: "h1", fetcher: fetcherPub},
		cands:  make(chan Signal, 8),
		closed: make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	go m.drainServerCandidates(ss, ctx)

	ice := func() {
		ss.cands <- Signal{Op: OpIce, Handle: "h1", Ices: []IceCandidate{{Candidate: "candidate:1 1 udp 1 1.2.3.4 5 typ srflx"}}}
	}
	ice()
	time.Sleep(50 * time.Millisecond) // the "later trickle" a one-shot would strand
	ice()

	deadline := time.Now().Add(2 * time.Second)
	for len(ss.cands) > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(ss.cands) != 0 {
		t.Fatalf("drainer went deaf again: %d candidates stranded", len(ss.cands))
	}
	cancel() // session end ends the goroutine; later trickle must not panic it
	ice()
	time.Sleep(50 * time.Millisecond)
}
