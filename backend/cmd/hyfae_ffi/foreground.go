package main

// The foreground-wait primitive (the firehose-priority fix, 2026-12-09):
// ingest-side delivery loops consult it between notes and pause while a
// foreground operation is in flight, so a user action's store reads
// never queue behind an ingest storm's writes on the single-connection
// pool (the wasm tier's whole store shares one OPFS connection;
// database/sql gives no fairness guarantee, so a back-to-back burst can
// starve a request that arrived first past its whole deadline — the
// live shape behind "sometimes when setting name it times out" and the
// boot-window TimeoutException family).
//
// The counter is only about the ENGINE'S OP PATH (Handle): every
// request the UI sends goes through EnqueueRequest → handleRequest →
// e.Handle, many concurrently across the request pump's goroutines.
// handleRequest's wrapper books itself with
// foregroundOps.Add(1)/Done around the whole e.Handle call — one wrap
// site for every tier, because every UI request rides it.
//
// Why a sleep between notes rather than a queue reordering: the store's
// pool already serializes; what is missing is a moment for the waiting
// foreground op to WIN the pool when the current holder releases. A
// yield while foreground > 0 creates exactly that moment at every
// note boundary, and the backpressure it adds to ingest is bounded by
// the foreground op's own duration — the storm resumes the moment the
// reader's ask is answered.

import (
	"sync/atomic"
	"time"
)

// foregroundOps counts engine Handle calls in flight on the
// request/foreground path. Written by handleRequest's wrapper (every
// tier's UI→engine path) and read by the ingest loops' yield helper.
// Atomic because the count is advisory: a lost race costs one extra
// note delivered before the yield, never correctness.
var foregroundOps atomic.Int64

// lastForegroundOpEnd is when the most recent foreground op finished.
// Background derived work (the retention replans) reads it to hold a
// quiet window after the last op before starting: the counter alone
// dips to zero between two queued UI ops, and a replan slipping into
// that gap is what the next op then queues behind.
var lastForegroundOpEnd atomic.Value // time.Time

// poolForegroundQuietWindow is how long the background gate stays
// closed after the last foreground op finished. Mirrors the pool
// drain's quiet requirement (feed_pools.go's poolForegroundQuiet).
const poolForegroundQuietWindow = 400 * time.Millisecond

// ingestYieldPause is how long an ingest loop sleeps per note while a
// foreground op is in flight. One pool-release window per note is what
// lets the waiter win; the value bounds the storm's added latency at
// (pause × notes) worst case while a reader waits, and 10 ms per note
// turns a 500-event boot burst into at most ~5 s of added spread —
// comparable to the network the events came over, invisible to a
// backfill whose only deadline is its own sweep.
const ingestYieldPause = 10 * time.Millisecond

// ingestEventLoopBreath unconditionally lets the worker dispatch queued JS
// messages. foregroundOps cannot rise until that dispatch happens, so a yield
// gated only on the counter can never notice new work during a busy burst.
const ingestEventLoopBreath = 100 * time.Microsecond

// maybeYieldForForeground pauses the calling ingest loop while any
// foreground engine op is EXECUTING. Called between notes by the
// ingest-side delivery loops (the pump's per-note body and the boot
// backfill's deliver loop); never by module handlers themselves.
//
// Burst-aware (the owner's direction, the 16:31 log): the counter
// counts ops actually running e.Handle — an op waiting at the
// admission gate holds no connection and must not pause ingest.
// Pausing on waiters was the shape that let 47 queued reads starve
// the widen's yield loop while serving nobody.
//
// The check-then-sleep race is benign by design: the counter can rise
// after the check (the op just passed the gate) or fall before the
// sleep ends (the op is done) — either way the next note boundary
// re-checks, and a foreground op that started mid-sleep still gets
// every subsequent boundary.
func maybeYieldForForeground() {
	// Always give the JS worker one macrotask opportunity. Without this, a
	// busy ingest burst can block the very postMessage that would raise
	// foregroundOps and ask for the longer priority pause below.
	time.Sleep(ingestEventLoopBreath)
	for foregroundOps.Load() > 0 {
		time.Sleep(ingestYieldPause)
	}
}
