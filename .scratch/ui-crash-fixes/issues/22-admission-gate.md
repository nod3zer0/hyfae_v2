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

## Follow-up — intent-aware retirement (2026-12-12)

The request envelope stays unchanged; feed reads carry an optional
`_intent` payload key. A newer query with the same key supersedes older
outstanding reads in `requestRegistry`, with the existing context and
late-result suppression doing the retirement. Commands and unscoped
queries never supersede. Slow-op logs now split enqueue wait, admission
wait, execution, and total latency.

Feed controllers send `feed:<cacheKey>`. `WidenJob` carries the matching
attention context: a different visible owner cancels pending and running
derived work at enqueue, worker, relay-return, and per-note save
boundaries; durable subscription/maintenance jobs have no owner and keep
running. Retired jobs emit no relay report, completion notification, or
cooldown stamp. Same-scope reads reuse a live context; a canceled context
is never reused on reinitialization.

Tests cover matching-query supersession, unrelated scopes, command
preservation, games→news ownership, durable-job retention, and context
reuse. Real WASM with intent enabled: **100/100 history in 21s**, pin ops
**1–6ms**. Backend post + cancellation suites, frontend feed suites, and
E2E analysis all green.

The request pump now drains its arrival buffer before lane selection:
commands first, intent-scoped visible reads next, ordinary queries after
that, FIFO within each lane. Ordinary queries older than 250ms promote
ahead of visible reads, so continuous feed work cannot starve them.
`requestScheduler` is the only new type; it owns three slices and has no
wire, storage, or synchronization-protocol semantics. Deterministic tests
pin command → visible → normal and aged-normal → visible ordering; the
intent-enabled 100-note WASM run stays at 21s with 1–8ms pin ops.

Exact duplicate intent-scoped queries now coalesce instead of superseding:
`requestDedupeKey` hashes module, operation, and the raw payload, so a
cursor/filter change still supersedes. The leader executes once and
`deliverEvent` rewrites the shared result with each waiter's request ID;
commands never coalesce. Attachment closes on completion, cancellation of
a leader retires every waiter, and all registry entries are released.
Tests prove one execution produces both correlated results and leader
cancellation leaves no waiter behind. The 100-note WASM run stays at 21s
with 1–5ms pin ops.

Race-enabled scheduler/cancellation and post suites are green. The E2E
driver now resolves results event-first (no 50ms polling quantization),
records enqueue/result/total duration per op, groups p50/p95/p99 by
operation, and observes main-thread long tasks. Full 300-note result:
`post.feed` p95 **70.8ms**, `post.tagCounts` p95 **11.7ms**, one
87–90ms long task starting at 915ms (boot, not feed/ingest). No feed-path
long tasks over 50ms appeared in this run. These traces do not justify
adding `ConnectionManager.Query` cancellation; shared relay sockets stay
unchanged.
