//go:build js

package sql

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// The foreground stand-down contract (the name-save freeze fix,
// 2026-12-10): a mirror checkpoint whose foregroundWait gate answers
// "busy" must NOT take the pool's connection while the op runs, and
// must complete once the gate clears. The wait loop's shape is
// asserted here directly (the real pool's Exec blocks the Node event
// loop while it runs, which starves a concurrent goroutine — the one
// thing this harness cannot schedule, so the pool assertion lives in
// the browser e2e instead). js-only: the native twin's mirrorPlane is
// field-less by design (mirror_native.go).

// foregroundBusy is the tests' gate signal (atomic so the checkpoint
// goroutine reads it live).
var foregroundBusy atomic.Int64

// waitLoop runs the same poll shape checkpoint() waits with, isolated
// from the pool so the Node harness can schedule both sides.
func waitLoop(ctx context.Context, wait func() bool) error {
	for wait() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return nil
}

// TestCheckpointWaitLoopReleasesWithForeground pins the release half:
// while the gate answers busy the loop waits, and once the foreground
// op clears the loop returns nil — a beat-started copy must not sit on
// the connection across a foreground op's whole retry budget (the live
// shape: profile.set timed out three times into a beat checkpoint that
// started while the reader waited on the name screen).
func TestCheckpointWaitLoopReleasesWithForeground(t *testing.T) {
	foregroundBusy.Store(1)
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		done <- waitLoop(ctx, func() bool { return foregroundBusy.Load() > 0 })
	}()
	// Release a beat later, the way a UI op's Done lands.
	go func() {
		time.Sleep(150 * time.Millisecond)
		foregroundBusy.Store(0)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the wait loop never observed the release: %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the wait loop never finished after the gate cleared")
	}
}

// TestCheckpointWaitLoopDeadlineBoundsTheGate pins the other half: a
// gate that never clears cannot park the loop forever — the context
// deadline releases the beat (it retries next interval), so one stuck
// op cannot retire the durability loop.
func TestCheckpointWaitLoopDeadlineBoundsTheGate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := waitLoop(ctx, func() bool { return true })
	if err == nil {
		t.Fatal("a never-clearing gate must answer the context's deadline")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("the stand-down ran past the deadline: %v", elapsed)
	}
}
