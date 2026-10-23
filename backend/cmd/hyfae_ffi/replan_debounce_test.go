package main

import (
	"sync"
	"testing"
	"time"
)

// TestPumpReplanDebouncerCoalescesAGainRun pins ADR 0036's cost control.
// Convergence reports once per pass that added a relay and such passes come
// in runs (a batch of followed authors' kind:10002s arriving on the live
// tail), while every rebuild cancels the three standing subscriptions and
// re-dials their plan. A run must cost one rebuild now plus one trailing,
// and the quiet period must actually expire so a later run rebuilds again.
func TestPumpReplanDebouncerCoalescesAGainRun(t *testing.T) {
	var mu sync.Mutex
	fires := 0
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return fires
	}
	d := &pumpReplanDebouncer{
		quiet:  60 * time.Millisecond,
		replan: func() { mu.Lock(); fires++; mu.Unlock() },
	}

	d.schedule()
	if got := count(); got != 1 {
		t.Fatalf("rebuilds after the first gain = %d, want 1: the new hub is readable the moment it is dialled", got)
	}

	for i := 0; i < 5; i++ {
		d.schedule()
	}
	if got := count(); got != 1 {
		t.Fatalf("rebuilds during a gain run = %d, want 1: a five-hub run must not cost five pump teardowns", got)
	}

	deadline := time.Now().Add(2 * time.Second)
	for count() != 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := count(); got != 2 {
		t.Fatalf("rebuilds after the run = %d, want 2: the gains folded into one trailing rebuild", got)
	}

	// A later gain is a later run, not a permanently suppressed signal.
	d.schedule()
	time.Sleep(200 * time.Millisecond)
	if got := count(); got != 3 {
		t.Fatalf("rebuilds after the quiet period expired = %d, want 3", got)
	}
}

// TestPumpReplanDebouncerIgnoresADeadCycle is why the debouncer is per Init
// cycle rather than package state: a trailing timer armed before shutdown
// fires 30 seconds later, into whichever cycle happens to be live then, and a
// rebuild there throws away a pump that was standing just fine.
func TestPumpReplanDebouncerIgnoresADeadCycle(t *testing.T) {
	var mu sync.Mutex
	fires := 0
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return fires
	}
	done := make(chan struct{})
	d := &pumpReplanDebouncer{
		done:   done,
		quiet:  20 * time.Millisecond,
		replan: func() { mu.Lock(); fires++; mu.Unlock() },
	}

	d.schedule() // the cycle's own, immediate rebuild
	close(done)  // and then this cycle is over

	for i := 0; i < 3; i++ {
		d.schedule() // arms a trailing rebuild that outlives the cycle
	}
	time.Sleep(200 * time.Millisecond) // well past the window: the timer fired

	if got := count(); got != 1 {
		t.Fatalf("rebuilds after shutdown = %d, want 1: a dead cycle's timer churned its successor's pump", got)
	}
}
