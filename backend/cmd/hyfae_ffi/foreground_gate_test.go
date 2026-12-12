package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The admission gate's contract (ticket 22): at most
// foregroundConcurrentCap ops run concurrently; an overflow answer
// arrives quickly with the busy error (never burning the caller's
// ladder); a waiter inside the reap window is admitted the moment a
// slot frees; and a completed op always releases its slot — a leaked
// count would reject every future op forever.

func TestAdmissionCapBoundsConcurrency(t *testing.T) {
	before := foregroundOps.Load()
	if before != 0 {
		t.Fatalf("precondition: counter = %d, want 0", before)
	}
	const burst = foregroundConcurrentCap + 6
	var running atomic.Int64
	var peak atomic.Int64
	var refused atomic.Int64
	var wg sync.WaitGroup
	for range burst {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !admitForeground(context.Background(), foregroundWaitReapAge) {
				refused.Add(1)
				return // refused at the door; no counter was touched
			}
			defer func() {
				running.Add(-1)
				foregroundOps.Add(-1)
			}()
			cur := running.Add(1)
			for {
				old := peak.Load()
				if cur <= old || peak.CompareAndSwap(old, cur) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
		}()
	}
	wg.Wait()
	t.Logf("refused=%d peak=%d", refused.Load(), peak.Load())
	if p := peak.Load(); p > foregroundConcurrentCap {
		t.Fatalf("peak concurrency = %d, want <= %d", p, foregroundConcurrentCap)
	}
	if after := foregroundOps.Load(); after != 0 {
		t.Fatalf("counter after the burst = %d, want 0 (a leaked slot rejects forever)", after)
	}
}

func TestAdmissionOverflowFailsFast(t *testing.T) {
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("precondition: counter = %d, want 0", got)
	}
	// Hold every slot.
	for range foregroundConcurrentCap {
		foregroundOps.Add(1)
	}
	defer func() {
		for range foregroundConcurrentCap {
			foregroundOps.Add(-1)
		}
	}()
	// Test-short reap age: the failure must be prompt, not the 3s
	// production window.
	start := time.Now()
	if admitForeground(context.Background(), 50*time.Millisecond) {
		t.Fatal("admitted while the cap was saturated")
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("overflow took %v to refuse, want prompt", d)
	}
}

func TestAdmissionWaitsForSlotThenAdmits(t *testing.T) {
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("precondition: counter = %d, want 0", got)
	}
	// The saturating adds are this test's; release exactly 8 at the
	// end (whatever raced in between nets out: the sleeper releases
	// one, the waiter takes one — the total raised by the test is 8,
	// so the release is 8).
	foregroundOps.Add(foregroundConcurrentCap)
	released := make(chan struct{})
	go func() {
		defer close(released)
		time.Sleep(30 * time.Millisecond)
		foregroundOps.Add(-1) // one slot frees
	}()
	admitted := make(chan bool, 1)
	go func() {
		admitted <- admitForeground(context.Background(), 2*time.Second)
	}()
	select {
	case ok := <-admitted:
		if !ok {
			t.Fatal("waiter was refused while a slot freed in time")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("admission never returned")
	}
	// 8 raised; the sleeper released 1; the waiter took 1 (ours to
	// release); so release 1 (ours) + 7 (the raised ones the sleeper
	// did NOT release). Net: 8 raised - 1 (sleeper) - 8 (here) + 1
	// (waiter's take) = 0.
	foregroundOps.Add(-foregroundConcurrentCap)
	<-released
}

// The burst-aware yield contract: queued-but-unadmitted asks must not
// pause ingest. The waiters here never touch the counter (they are
// waiting IN admitForeground, not executing), so a yield loop with the
// counter at zero must pass through instantly even while a full
// admission storm is waiting.
func TestQueuedWaitersDoNotStarveYield(t *testing.T) {
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("precondition: counter = %d, want 0", got)
	}
	// Simulate the queued storm: 40 goroutines all inside
	// admitForeground's wait. They hold no counter while WAITING;
	// any that WINS a slot releases it (the test's release discipline,
	// the same leak the slot test had).
	for range 40 {
		go func() {
			if admitForeground(context.Background(), 80*time.Millisecond) {
				foregroundOps.Add(-1)
			}
		}()
	}
	start := time.Now()
	maybeYieldForForeground()
	if d := time.Since(start); d > 5*time.Millisecond {
		t.Fatalf("yield paused %v behind queued-only waiters, want zero", d)
	}
	// Let the waiters drain before the next test.
	time.Sleep(150 * time.Millisecond)
}

func TestYieldAlwaysLeavesEventLoopBreath(t *testing.T) {
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("precondition: counter = %d, want 0", got)
	}
	start := time.Now()
	maybeYieldForForeground()
	if d := time.Since(start); d < ingestEventLoopBreath/2 {
		t.Fatalf("yield paused %v, want an unconditional event-loop breath", d)
	}
}

// The reap age bound holds: an admission wait never outlives the age
// by more than the poll step.
func TestAdmissionWaitBoundedByReapAge(t *testing.T) {
	if got := foregroundOps.Load(); got != 0 {
		t.Fatalf("precondition: counter = %d, want 0", got)
	}
	foregroundOps.Add(foregroundConcurrentCap)
	defer foregroundOps.Add(-foregroundConcurrentCap)
	start := time.Now()
	if admitForeground(context.Background(), 60*time.Millisecond) {
		t.Fatal("admitted with the cap saturated for the whole window")
	}
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Fatalf("wait ran %v, want ~the 60ms window", d)
	}
}
