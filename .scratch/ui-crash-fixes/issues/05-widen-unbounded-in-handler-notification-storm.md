# 05 — the feed's in-handler widen held everything: budget the fetch, index the list, debounce the refresh

Date: 2026-12-10 evening. Evidence: the user's second console log on the
stepped-copy build (`sendRequest`/`_sendRequestOnce` line frames), plus a
throwaway store bench (removed; numbers below).

## Report

"Still I created account subscribed to 5 default tags and everything keeps
loading like forever." Every visible timeout: `NotificationCenterController
._refresh` → `notificationList`, triggered by `_onNotification` — events
kept ARRIVING while queries timed out 4s later, every time.

## What the bench ruled out

Sequential and concurrent pool load do NOT reproduce the storm on a fast
machine: 200 creates (59ms each), 35s of read probes across beat
checkpoints (p95 55ms), 25s of write-then-read pairs (rMax 257ms), and
100 concurrent `notification.list` completing in 100ms wall (p50 47ms).
The storm was never generic single-connection queueing. What the bench
lacked: real relays, an armed tag set, and a notification flood.

## Root causes (stacked)

1. **The widen runs unbounded inside the foreground handler.**
   `post.feed`'s tags branch calls `widenThinLiteralTagFeed` per tag when
   the feed is empty/stale/forced. Its `conn.Query` (non-empty relay plan)
   gets `seedsOnly=false` → `budget=0` → `queryOne` waits for the WSS
   dialer's full 10s ceiling per silent relay; five tags run serially. Then
   up to `maxFeedLimit` (100) back-to-back `notes.Save` calls with no
   yield between them. One feed request could not answer inside any
   deadline; every retry re-widened. "Loading forever."
2. **`ListNotifications` had no index for its shape.** `WHERE for_pubkey =
   ? ORDER BY created_at DESC, id DESC LIMIT ?` with only
   `idx_notifications_unread(for_pubkey, read_at)` — full scan+sort per
   call. Zero rows hide it (the bench's 53ms); a backfilled account's
   thousands turn it into seconds per read.
3. **Refresh-per-event amplification.** Every ingested note emits a
   notification event; the center (and DM) refresh per event — one
   concurrent unindexed scan per ingest, racing the store work that
   produced them. N ingested → N scans, each O(N).

The checkpoint connection-discipline comment also now records why the
connection cannot be released mid-copy (the ncruces backup handle carries
the source conn's raw state; releasing it would race foreground Execs onto
the same connection) — the release variant was attempted and abandoned.

## Fixes

- `network.Filter.AnswerBudget`: the caller's own per-relay round-trip
  bound, honored by `queryAll` ahead of the seed rule. A silent relay is
  abandoned and reported ("gave no answer within…"), the same treatment a
  seed round already got. Both widen fetches set 4s.
- `post.ForegroundYield`: the engine's `maybeYieldForForeground` injected
  into the post module (package main is not importable; nil in tests).
  The tag and author widen save loops call it per note — the firehose
  fix's per-note window, applied to the one in-handler ingest loop that
  lacked it.
- `idx_notifications_list ON notifications(for_pubkey, created_at DESC)`
  in schema.sql (the schema re-run's `IF NOT EXISTS` reaches restored
  stores; sqlc needs no regen for an index). Plan-probe test
  `TestNotificationListIsIndexed` pins the indexed walk (native-only:
  the mattn driver double-registers under js).
- `_refreshDebounce` in NotificationCenterController and
  DmConversationsController: a 500ms trailing timer coalesces an event
  burst into one refresh; `markRead` and app-resume still refresh at
  once. Tests pin one-refresh-per-burst and latest-state delivery.

## Bench numbers (this machine, for the record)

- 200 post.create: 59ms each (write path healthy).
- 35s idle-dirty probes: p50 53ms, p95 55ms (beat checkpoints invisible).
- 25s write-contention: rMed 53ms, rMax 257ms.
- 100 concurrent notification.list: p50 47ms, max 78ms, wall 100ms.

## Verification

`make wasmtest` all PASS; `flutter analyze` 0 errors; `flutter test` +889
all passed (5 skips, incl. the two new debounce tests); all six e2e flows
PASS on the rebuilt bundle (boot-bearing flows re-verified after the final
Dart rebuild); `web/hyfae.wasm` byte-identical with `build/web-e2e`.

## Residual

On the wasm tier one long synchronous op still queues everything behind
it — inherent to the in-memory-live design. The known long ops are now
bounded: the copy (page-stepped, sub-second), the widen fetch (4s
AnswerBudget), the widen saves (per-note yield). If freezes recur, the
next lever is measuring which single op still exceeds ~100ms, not a
second database.
