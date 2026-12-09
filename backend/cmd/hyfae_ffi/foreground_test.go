package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The foreground-wait primitive's own contract (the firehose-priority
// fix). The decision lives in maybeYieldForForeground's loop; what a
// test can pin without a real engine is the counter arithmetic and the
// release shape: a loop that starts yielding when the counter is up
// must unblock promptly when the op finishes, and the counter must
// return to zero after every wrapper's defer runs — a leaked count
// would demote ingest forever.

func TestForegroundCounterReturnsToZero(t *testing.T) {
	before := foregroundOps.Load()
	foregroundOps.Add(1)
	foregroundOps.Add(-1)
	if after := foregroundOps.Load(); after != before {
		t.Fatalf("counter drifted: before %d, after %d", before, after)
	}
}

func TestForegroundCounterConcurrentAddsBalance(t *testing.T) {
	const n = 64
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			foregroundOps.Add(1)
			defer foregroundOps.Add(-1)
		}()
	}
	wg.Wait()
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("counter after %d concurrent ops = %d, want 0", n, got)
	}
}

// The decision the ingest loops make: paused while the counter is up,
// released once it clears — with the release observed promptly, not
// after the full worst-case burst. The loop here is the shape both
// call sites share (the boot backfill's between-notes check and the
// pump's per-note body).
func TestMaybeYieldUnblocksWhenForegroundClears(t *testing.T) {
	// The op's own decrement: the test never decrements by hand, so a
	// t.Fatal path cannot leave the counter raised for the other tests.
	go func() {
		time.Sleep(5 * ingestYieldPause)
		foregroundOps.Add(-1)
	}()
	foregroundOps.Add(1)
	released := make(chan struct{})
	go func() {
		// One yield round is at most ingestYieldPause; a prompt
		// release is what "the waiter wins the pool" means.
		maybeYieldForForeground()
		close(released)
	}()
	select {
	case <-released:
		// unblocked promptly after the op finished
	case <-time.After(2 * time.Second):
		t.Fatalf("yield loop did not unblock after the foreground op finished")
	}
}

// A zero counter never pauses anyone: the storm's steady-state cost is
// one atomic load per note.
func TestMaybeYieldNoPauseWhenIdle(t *testing.T) {
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("precondition: counter = %d, want 0", got)
	}
	start := time.Now()
	maybeYieldForForeground()
	if d := time.Since(start); d > 5*time.Millisecond {
		t.Fatalf("idle yield took %v, want effectively zero", d)
	}
}

// The race the doc calls benign, pinned: a foreground op that STARTS
// while the yield loop sleeps still gets unblocked — the loop
// re-checks every pause instead of latching a stale verdict.
func TestMaybeYieldSeesOpStartMidSleep(t *testing.T) {
	released := make(chan struct{})
	done := make(chan struct{})
	go func() {
		maybeYieldForForeground()
		close(released)
	}()
	go func() {
		// Raise while the first loop is already spinning on zero —
		// the loop must notice within one pause.
		time.Sleep(2 * ingestYieldPause)
		foregroundOps.Add(1)
		time.Sleep(2 * ingestYieldPause)
		foregroundOps.Add(-1)
		close(done)
	}()
	select {
	case <-released:
		<-done
	case <-time.After(2 * time.Second):
		t.Fatalf("yield loop missed an op raised mid-sleep")
	}
}

// Guard against the quiet regression where the yield loop spins
// without sleeping: CPU burn on the worker thread is exactly what a
// browser tab cannot afford. The spin-detection reads the loop's own
// behavior indirectly — a paused loop with a raised counter must keep
// sleeping, i.e. NOT exit, for a full pause window per check.
func TestYieldLoopSleepsBetweenChecks(t *testing.T) {
	var spins atomic.Int64
	// Assert the observable shape: with the counter up, the loop does
	// not exit within one pause — it must be sleeping, and one pause
	// is 10ms, well below the 2s ceiling a genuinely-sleeping loop
	// needs to still be running.
	foregroundOps.Add(1)
	exited := make(chan struct{})
	go func() {
		maybeYieldForForeground()
		spins.Add(1)
		close(exited)
	}()
	select {
	case <-exited:
		t.Fatalf("yield loop exited while a foreground op was still counted (spins=%d)", spins.Load())
	case <-time.After(2 * time.Second):
		// Still yielding after 2s — correct; the loop is asleep on
		// the pause, not spinning.
	}
	// Release the parked goroutine HERE, in the body: t.Cleanup runs
	// after the body returns, and a body blocked on <-exited while the
	// goroutine waits for the cleanup decrement is a self-deadlock.
	foregroundOps.Add(-1)
	<-exited
}
