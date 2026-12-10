# 09 — the rollback itself desynced: timeout-kill writes reverted by stale snapshots

Date: 2026-12-10 ~22:40. Build `lqvmruzm+b54241a5` (ticket 07's fix in,
served bundle at 21:36) — the user re-ran the pin flow on their :8080
session and reported the freezes as still present, with pins clearing
again.

## Report

"still there is lot of freezes of features that work on native" — the
log shows the 21:31 storm's continuation (pins around :1x → 4s-timeout
storm from :18, the pinned-tags' `BackfillTagHistory` pattern) plus
pins vanishing again after ~20 seconds.

## Root cause

The resync doctrine (the timeout-rollbacks' replacement) had only been
applied to the **inventory** write in `pinTag`/`pinAll`/`unpinTag`.
Four paths still reverted to the pre-call snapshot, and the burn paths
skipped the subscribe's second leg entirely:

1. `NoticeSubscriptionsController.setPlan`/`remove` reverted to their
   stale ledger snapshots on failure — a plan write the backend took
   was silently undone by the ledger's own failure handler (and the
   burn made the caller's `planned=false` a *lie*, sending the caller
   into rollback for a write that landed).
2. The inventory-burn catch returned early — a pin the backend took
   **skipped the plan leg** (half-subscribe: pin without plan), an
   unpin the backend took **skipped the plan release** (the union view
   renders an orphaned plan as a live tag — the user's resurrected
   tags).
3. A plan-failure rollback (`pinTag`/`pinAll`) and an unpin
   release-failure rollback still wrote `previous` unguarded — a
   burned rollback write left the backend on a state the caller never
   recorded.

## Fixes

- `setPlan`/`remove` resync their ledger on failure and report the
  backend's truth (`_find(...) != null` / `== null`) — a landed op
  reports true, a refused one false; the ledger always matches the
  backend.
- The burn paths fall through to the shared plan/release legs when the
  resync shows the backend took the write (`pinTag`: pin held → plan
  leg; `pinAll`: every fresh tag held → per-tag plan loop, filtered to
  held tags so refused tags gain no orphan plans; `unpinTag`: pin gone
  → release leg), and report the miss otherwise.
- Every rollback write's catch resyncs instead of leaving a
  reverted-to state the backend never took.
- `MockHyfaeEngine.landThenFail`: ops that land their mutation on the
  fake backend and then answer the mapped failure — the timeout-kill
  shape is now replayable in tests.

## Tests

- `pinned_tags_provider_test`: a landed pin survives its burned ladder
  (state + backend + plan all pinned); a refused pin reports the miss
  with no half-subscribe; a landed unpin releases its plan; the
  settle-loop replaces the load-completer race.
- `notice_subscriptions_test`: landed setPlan/remove report true after
  resync; the refused-set test renamed to the resync semantics.

## Verification

`flutter analyze` 0 errors; `flutter test` +896 all passed (5 skips).
Dart-only change — the served `web/hyfae.wasm`
(`lqvmruzm+b54241a5`, already carrying ticket 07's backend fix) needs
no rebuild; the dev session picks the Dart change up on hot restart.
