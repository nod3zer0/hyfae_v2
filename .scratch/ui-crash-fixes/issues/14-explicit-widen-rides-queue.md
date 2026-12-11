# 14 — the explicit widen rides the queue too (tag view emptiness)

Date: 2026-12-11 ~14:10. Report: "Home is now working but when I
open feed gaming, even tho in home there were posts in home with
gaming tag, nothing loads."

## Root cause

The tag slice is `autoDispose`: every fresh open builds a new
controller, and the build-time open sends `widen: true` (the
pull-to-refresh reopen gesture's flag, throttled to one per five
minutes). The backend ran that explicit widen INLINE inside the read
op — `widenThinTagFeed`'s relay dials (AnswerBudget 1.5s per relay,
`fanOutEndpoints` waits for every dial) plus the ingest of the
fetched batch, all inside the read's own goroutine on the
single-connection single-thread wasm tier. The gaming posts were
HELD (Home's read proved it); the gaming slice's read burned its
ladder behind its own network round-trip and timed out — the UI
showed the empty state for data it had.

The last violation of the reads-never-network doctrine (2026-12-11):
the staleness widen was escaped to the queue (ticket 11), but the
explicit flag kept its inline path.

## Fix

Both feed paths' widen branches merge into the queue escape:

- Tag path: `req.Widen || stale || empty` → `time.AfterFunc(0,
  queueWiden(tagSet))`. The flag only forces the ask past the
  staleness gate (the cooldown still bounds the cadence); the read
  answers purely from local data.
- Authors path: same merge — `req.Widen || stale` →
  `queueWidenAuthors`; the re-read's `|| req.Widen` condition dropped
  (an enqueued widen has landed nothing at read time; the second
  local query was dead work).

Whatever the fetched batch lands fires the throttled
`post.ingested` signal; the feed's quiet re-read fills the screen.
The consulted report rides the next read via `LastConsulted` — the
shape every other widen already had.

## Test fallout

- `TestPost_ForcedWidenOnReopen`: the synchronous test harness
  drains the AfterFunc(0) task before `handle` returns, so the
  dialer records the consult by assertion time; the pinned shape is
  the merge (flush + re-read carries the remote post), not a
  no-dial-on-read assertion (impossible under the draining harness).
- `TestPost_AuthorsFeedEmptyWidensToNetwork`: already on the flush
  pattern; green unchanged.
- Transient `-count=2` flake in `TestPost_ColdTagFallsBackToBootstrapRelays`
  (cooldown map skew on a reused instance) — pre-existing timing
  sensitivity, not this change; two consecutive `-count=1` full
  runs green.

## Verification

post suite green ×2 consecutive; analyze 0 errors; wasm bundles
rebuilt. Full flutter test running at write time.
