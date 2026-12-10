# 04 — checkpoint copy blocks the wasm worker: the storm that survives the gate

Date: 2026-12-10. Engine build `nvqkxkuy+50d1c2e8` (fix), evidence from the
user's 16:29 console log on `prkvwmxo+34c9cbec` — the build that already had
the foreground gate and the full retry adoption.

## Report

"Still there is lot of freezes of features that work on native." The 16:29
log: a broad `TimeoutException after 0:00:04.000000` storm (10s for author
profiles) across home feed, DM, notifications, notice subscriptions, post
labels/wiki context, alias prompts, tag people — every one of those call
sites already carries `retries: 2`, so ladders burned 12s+ and still died.
`home relay anchors degraded ... context deadline exceeded` rides the same
window. Recurs through the whole session while backfill + relay churn run.

## Root cause

`mirrorPlane.checkpoint` ran ncruces' `Conn.Backup` = `BackupInit` +
`Step(-1)`: ONE synchronous wasm call for the whole OPFS copy. On this tier
a synchronous call holds the worker's JS event loop for its whole duration,
so a copy running for seconds blocks the worker entirely:

- `handleRequest` cannot even enter — the request's postMessage sits in the
  worker queue — so `foregroundOps` reads 0 and the ingest loops'
  `maybeYieldForForeground` never sees a reason to pause (it watches a
  counter that cannot move).
- Every Dart-side timer in flight expires: the 4s `EngineHelper` timeout,
  every retry attempt's fresh 4s window, `profile.get`'s 10s. A retry
  re-issue queues behind the same blocked loop and burns the same way —
  which is why the retry adoption changed nothing here.
- The beat re-fires every 10s while writes accrue; backfill+relay churn
  keep the plane dirty nearly continuously, so the monolithic copy repeats.

The pre-acquisition gate (ticket 03) only prevents a copy from *starting*
under a foreground op; the monolithic *copy* itself was the uncovered
holder. It is the one store holder with no yield window at all.

## Fix

`mirror_js.go`: the copy now steps in `mirrorBackupStepPages` (128-page)
batches via `BackupInit` + `Step(batch)` + `Close` (ncruces' incremental
backup API), with a `mirrorBackupBreath` (15ms) event-loop breath between
steps (`runtime.Gosched` + bounded park, deadline-bounded by the caller's
ctx). Step-then-breathe: a store that fits one batch pays no sleep.

Deliberately NO foreground stand-down inside the loop: the copy holds the
pool's single connection for its whole duration no matter how it is
stepped, so pausing for a foreground op would deadlock the copy against
its own gate until the deadline aborts it. The copy's job is to stay short
(tens of steps, sub-second) and keep the event loop turning; the
pre-acquisition gate owns the stand-down.

An interrupted backup aborts its destination transaction (SQLite's backup
API leaves the previous snapshot standing), so a deadline mid-copy is the
existing "retry next beat" failure, not a torn snapshot.

Dart side: `EngineHelper.sendRequest` gains the same TimeoutException-only
retry ladder `sendQuery` has (body split into `_sendRequestOnce`; each
attempt records its own diagnostics line), the `HyfaeEngineOps.request`
extension forwards `retries`, and `AuthorProfiles.fetch`'s two 10s
`profile.get` reads take `retries: 2` — the storm's one un-retried family.

`backend/Makefile`: `STORE_MIRROR_RUN` had been tail-anchored
(`^(TestMirror|...)$`), which exact-matches nothing — `TestMirrorSnapshotName`
and the `TestCheckpointWaitLoop*` gate tests never actually ran; the suite
passed green while zero js contract tests executed. Now prefix-matched and
widened to `TestCheckpointWait` (comment in the Makefile explains the
deliberate non-anchor).

## Tests

- `pkg/v3/repository/sql/backup_steps_test.go` (js): fake stepper pins
  every-step-is-128-pages (never -1), breaths actually elapse between
  steps, deadline aborts and still closes (rollback semantics), Close on
  the way out.
- `TestMirrorBackupStepsBreathe`, `TestMirrorBackupStepsDeadlineAborts`,
  plus the previously-skipped `TestMirrorSnapshotName`,
  `TestMirrorDSNNeeded`, `TestMirrorDSNCarriesPragmas`,
  `TestMirrorNilPlaneNoOps`, `TestCheckpointWaitLoopReleasesWithForeground`,
  `TestCheckpointWaitLoopDeadlineBoundsTheGate` all PASS under wasmtest.

## Verification

`make wasmtest` all PASS; `flutter analyze` 0 errors; `flutter test` +889
all passed (5 skips); all six e2e flows PASS in real Chromium on the
rebuilt bundle (`transport_defaults,avatar_reload,compose_image,cors_image,
p2p_two_tabs,unlock_twice`, built twice green); `web/hyfae.wasm` byte-identical
with `build/web-e2e`, stamp `nvqkxkuy+50d1c2e8`.

## Open — the DB question ("could we use some other database for wasm?")

Premise correction first: ingest does NOT starve the UI between yields —
the pump and the backfill yield per note, and post-fix ingest is
note-at-a-time. What starved everything was the checkpoint copy, now
stepped. A second engine would not have prevented it either: every wasm
sqlite (wa-sqlite, sql.js) has the same one-connection/one-worker shape
(the VFS is the constraint, not the wrapper), while an async-only engine
(IndexedDB, PGlite, duckdb-wasm) forfeits the synchronous Go codebase —
a rewrite, not a swap.

Splitting notes into a second OPFS-backed store doesn't cut the storm
surface either: five schema sites reference `notes(id)` (post_labels,
editions root_id, comment-thread rootId, mentions, reposts) plus six
`JOIN notes` sites (feed pools, FTS ×2, notes.go ×3), and cross-store
queries become manual joins in Go with no cross-database transactions —
checkpoint consistency for two snapshot files becomes a new failure mode
the single-file story doesn't have.

The residual honest gap: with one connection, one long synchronous op
(stretching Exec, not just the copy) still queues everything behind it.
That is inherent to the in-memory-live design's read speed win; if it ever
bites again, the next lever is auditing which single ops exceed ~100ms,
not a second database.
