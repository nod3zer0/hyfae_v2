# 22 — the admission gate: cap, bounded wait, burst-aware yield

Date: 2026-12-11 ~18:20. Owner's direction: "on wasm we should more
aggressively kill blocking requests and up in priority the latest
user's request." The 16:31 log's evidence: fg=47 queued ops, post.feed
completions at 8.7/14/20s — ops WAITING, not executing; every 4s
ladder burned in the queue while the client's timeouts fired.

## What shipped (all engine-side, one counter)

**Admission cap (8)** — `handleRequest` takes a slot through
`admitForeground` before running `e.Handle`. A CAS loop on the
executing counter (`foregroundOps`) keeps the check-and-take atomic
(the first version's Load-then-Add race admitted 14 — the -race gate
test caught it). Overflow waits up to `foregroundWaitReapAge` (3s),
then answers `engine busy: queue full` itself — the client has burned
most of its ladder, the read's answer would be dead on arrival, and
freeing the goroutine is the "kill blocking requests" half. Kill the
WAITER, never the executor: a killed mid-flight read must re-run its
whole pipeline anyway.

**Burst-aware yield** — `foregroundOps` IS the executing count now
(admitted ops only). The old semantics counted every queued op, which
is what let 47 waiters starve the ingest yield loop while serving
nobody: `maybeYieldForForeground` and the mirror/retention gates now
see only ops actually on the connection. Queued waiters hold a
goroutine stack, not the store.

**Client marker** — `QueueFullException` in `engine_helper.dart`; both
retry ladders catch only `TimeoutException`, so the marker passes
through untouched, and the sendQuery conversion throws it before any
retry-adopting caller can re-issue. A retry would just start another
3s wait the newer asks win.

## Tests (foreground_gate_test.go, -race clean)

- `TestAdmissionCapBoundsConcurrency`: 14 concurrent aspirants, peak
  exactly 8, refused the rest, counter returns to zero (a leaked slot
  rejects forever). The test's own gauge bug (a running-total read as
  a concurrency measure, then a refused-path decrement) produced two
  false failures before the real contract went green — the engine's
  CAS was right all along.
- `TestAdmissionOverflowFailsFast`: saturated cap refuses in ~50ms.
- `TestAdmissionWaitsForSlotThenAdmits`: a slot freed at 30ms admits
  the waiter; full release accounting.
- `TestQueuedWaitersDoNotStarveYield`: 40 waiters inside
  `admitForeground` (the burst) leave the yield loop instant — the
  16:31 shape, inverted.
- `TestAdmissionWaitBoundedByReapAge`: the wait never outlives its
  window by more than a poll step.

Triple-run stable, -race clean; the 5 remaining ffi failures are the
pre-existing family (verified at the parent commit).

## Notes

- The cap is 8, not 6: the profile surface legitimately holds ~8
  concurrent reads on open (context + labels + profile + avatars);
  6 would reject visible content on first paint.
- The slow-op probe's `fg=N` now reports executing ops — the next
  log's numbers are the honest queue depth.
- Verification: post/ffi suites, analyze 0, flutter suite (at write
  time), wasm rebuilt.
