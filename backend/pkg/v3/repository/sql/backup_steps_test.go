//go:build js

package sql

import (
	"context"
	"testing"
	"time"
)

// The stepped checkpoint's contract under the js build constraints (the
// 16:29 freeze-log fix): the OPFS copy must run in bounded page batches
// with an event-loop breath between steps, never as one whole-file
// Step(-1) — a single synchronous wasm call blocks the worker for its
// whole duration, which is the one store holder no foreground mechanism
// can see (handleRequest cannot even enter to raise foregroundOps, and
// every Dart-side timer expires while the worker answers nothing).
// Node is the runner, per the Makefile's wasmtest note; the OPFS VFS
// itself needs a Worker host, so a fake drives the policy here and the
// real copy is the app's e2e.

// fakeBackup records the batches driveBackupSteps drives and ends when
// stepsLeft runs out (each Step consumes one unit regardless of nPage).
type fakeBackup struct {
	stepsLeft int
	pages     []int // the nPage of each Step call, in order
	closed    bool
}

func (f *fakeBackup) Step(nPage int) (bool, error) {
	f.pages = append(f.pages, nPage)
	f.stepsLeft--
	return f.stepsLeft <= 0, nil
}

func (f *fakeBackup) Close() error {
	f.closed = true
	return nil
}

// TestMirrorBackupStepsBreathe pins the batch shape: every Step gets
// exactly mirrorBackupStepPages (never -1, the whole-file call), the
// breaths actually happen between steps (six steps cost at least five
// breaths of wall time), and the backup is closed on the way out.
func TestMirrorBackupStepsBreathe(t *testing.T) {
	f := &fakeBackup{stepsLeft: 6}
	start := time.Now()
	if err := driveBackupSteps(context.Background(), f); err != nil {
		t.Fatalf("driveBackupSteps: %v", err)
	}
	elapsed := time.Since(start)
	if len(f.pages) != 6 {
		t.Fatalf("expected 6 steps, got %d", len(f.pages))
	}
	for i, n := range f.pages {
		if n != mirrorBackupStepPages {
			t.Fatalf("step %d got nPage %d, want %d (never the whole-file -1)", i, n, mirrorBackupStepPages)
		}
	}
	// Five inter-step breaths: the last step's completion returns
	// immediately (Step first, breathe only when more pages remain).
	if min := 5 * mirrorBackupBreath; elapsed < min {
		t.Fatalf("six steps took %v; the breaths did not happen (want >= %v)", elapsed, min)
	}
	if !f.closed {
		t.Fatal("the backup was not closed")
	}
}

// TestMirrorBackupStepsDeadlineAborts pins the deadline half: a copy
// that never finishes answers the caller's context instead of parking
// the beat forever, and still closes the backup (the unfinished
// backup's destination transaction rolls back — the previous snapshot
// stands).
func TestMirrorCheckpointForegroundInterrupt(t *testing.T) {
	m := &mirrorPlane{foregroundWait: func() bool { return true }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.cancelCheckpointOnForeground(ctx, cancel, 20*time.Millisecond)
		close(done)
	}()
	select {
	case <-ctx.Done():
		if ctx.Err() != context.Canceled {
			t.Fatalf("checkpoint interruption = %v, want context.Canceled", ctx.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("foreground work did not interrupt the checkpoint watcher")
	}
	<-done
}

func TestMirrorCheckpointForegroundInterruptLeavesIdleCopyAlive(t *testing.T) {
	m := &mirrorPlane{foregroundWait: func() bool { return false }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.cancelCheckpointOnForeground(ctx, cancel, 20*time.Millisecond)
		close(done)
	}()
	time.Sleep(75 * time.Millisecond)
	select {
	case <-ctx.Done():
		t.Fatal("an idle checkpoint was cancelled without foreground work")
	default:
	}
	cancel()
	<-done
}

func TestMirrorBackupStepsDeadlineAborts(t *testing.T) {
	f := &fakeBackup{stepsLeft: 1 << 30}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := driveBackupSteps(ctx, f)
	if err == nil {
		t.Fatal("a never-finishing copy must answer the context's deadline")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("the abort ran past the deadline: %v", elapsed)
	}
	if !f.closed {
		t.Fatal("the aborted backup was not closed")
	}
}
