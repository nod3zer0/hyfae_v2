# 07 — the backfill's first live run was the freeze; serialized, paced, foreground-yielding

Date: 2026-12-10 ~21:31. Build `vztyvlqt+c1d04e32` — the first live run
of the tag-history backfill approved by the owner the same evening.

## Report

"Also still there is issue with long loadings when subscribing to tags
(news, nostr, programming, etc...). Then when I click through other
parts of app (e.g. network coverage, my profile) it loads really long."
The log: 11 accounts, boot at 21:31:53, backfill 1489 events at
21:32:03, then an unbroken 4s-timeout storm across `notification.list`,
`post.feed`, `interest.set`, `alias.*`, `tagPeople`, `profile.get`,
`network.graph`, `net.state`, `relay.map` — every screen the user
touched for the following minutes.

## Root cause (three stacked)

1. **Five concurrent backfills.** The interest picker's multi-pin
   (`interest.set` with 5 tags) fired the interests-changed hook once
   with 5 fresh tags; the hook spawned **one goroutine per tag** — five
   relay fetches plus up to 5×100 back-to-back store saves, all racing
   the single connection.
2. **No pacing in the backfill save loop.** Each burst held the
   connection continuously; the firehose fix's per-note yield exists
   only on the pump loops, not here.
3. **A dead, unwired hazard resurfaced.** The ticket-04 self-deadlock
   seam (`post.ForegroundYield` + two `maybeYieldForForeground()` call
   sites inside the foreground widen loops) had survived an earlier
   rollback *inside committed code* — unwired (nil ⇒ no-op, so no live
   deadlock — why every e2e still passed), but carrying a comment
   claiming a fix that wasn't running, one wire-up away from
   re-deadlocking every widen with results.

## Fixes

- `backfillSem` (capacity 1): per-tag backfills serialize. A slow hub
  delays the next tag's fetch, never the UI.
- The backfill save loop (`widenThinLiteralTagFeed` with the new
  caller-declared `background` flag) yields while a foreground op runs
  (`yieldBackfill` → the engine's `maybeYieldForForeground`, wired at
  init) and breathes 10 ms between saves. Safe on the background path:
  the backfill is never inside a foreground handler, so the yield waits
  on genuinely OTHER ops — the exact shape that deadlocked the
  foreground variant. The foreground widen loops keep their old shape.
- The dead seam removed wholesale; the only yield hook left is the
  background-safe one, wired once at init.

## Also observed (follow-up)

The backfills consulted the real bootstrap relays
(damus/nos.lol/primal/...) — `RelaysByTagActivity` is empty on a fresh
account, so the backfill's plan fell back to seeds. Bounded now
(4 s AnswerBudget × serialized), but the backfill should prefer
pinned/observed relays like the widen's planner does once tag activity
exists.

## Verification

`make wasmtest` exit 0; store suite PASS (sqlite_fts5); `widen_saves`
PASS on the rebuilt bundle; `web/hyfae.wasm` synced. The 21:31 log's
own timestamps (all five backfills completing at 21:32:38) pin the
concurrency diagnosis.
