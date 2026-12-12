# 18 — the scroll's history fill: load-more re-enqueues its fetch

Date: 2026-12-11 ~17:10. Report: "each tag I open has 0 or 1 post and
wont load more" + the log pair `post: feed read tags= 1 local= 6` vs
`tags= 7 local= 624` (Home's SEVEN-tag union, not gaming's count).

## Diagnosis from the log

- The tag slice's `local= 6` is honest: it is the count of held rows
  under that one tag. Home's 624 spans its seven tags plus the
  authors branch — not 624 gaming posts. The 99+ chips are the tag
  census over the pre-erase store and are stale for this rebuilt
  account (the malformed-snapshot boot went empty; this session
  re-ingested from zero).
- The round-trip probe (a kind-1 event with `["t","gaming"]` saved
  through NoteFromEvent, then the tag feed read) PASSES in the unit
  store — normalization and the junction are sound; nothing to fix
  there.
- The stop-after-one-scroll: the widen that fills a thin tag ran
  once (its 5-minute cooldown is the STALENESS cadence), the
  ingested batch merged in, and the scroll's next page had no
  re-queue — the session-budget design's "scroll's wantlist backfill
  fills older history" had no wire to the load-more read.

## Fix

A load-more read (a `before` cursor over a tag set) re-enqueues the
widen past its own cursor, off the read path like every widen.
Cooldown applies per (tag, cursor) — a slow scroller gets each next
page, a fast scroller waits out one fetch; the worker's AnswerBudget
and save-breath bounds are unchanged. Also removed the duplicated
AfterFunc enqueue ticket 14's edit left in the tag path (harmless —
the cooldown absorbed it — but dead weight).

## Environment notes from the same log (not app bugs)

- `wss://nos.lol` and `wss://relay.damus.io` dial failures/deaths, a
  522 from verified-nostr — relay-side, the convergence loop already
  degrades and re-anchors.
- media blob resolution failures (`lookup blossom.primal.net on
  [::1]:53 ... Connection reset`) — the machine's own DNS resolver
  rejecting the worker's loopback DNS; environment, not the app.

## Verification

post suite green after both edits; wasm rebuilt. Full flutter suite
at write time.

## Follow-up — measured end to end (2026-12-12)

The first change named the cursor but did not carry it into `WidenJob` or
the relay filter, and a completed held page returned `nextCursor=null`
while its history fetch was still pending. `WidenJob` now carries the
boundary into `QueryHistorical.Until`; load-more no longer also queues a
redundant newest-page fetch; recency and composed responses keep the
request boundary alive only while that history job is pending. Failed
history jobs clear their per-cursor cooldown for immediate retry.

The benchmark itself needed three corrections: subscribe to `bench` and
page with returned cursors, raise only the test account's 100-person /
200-tag retention ceilings, and count held rows through `post.tagCounts`
(`search.query` caps each section at 100 and made continued progress look
like a stall). `TestPost_OlderTagPageQueuesHistoricalWiden` pins the actual
relay mode/Until plus the pending continuation, using the app's composed
feed path.

Real Chrome/WASM, 300 seeded notes: **300/300 in 62s (4.83 notes/s)**;
interest/subscription ops **1–5ms** during and after the burst. The same
run failed at 52/100 after 45s before the fix. `widen_saves` and
`compose_image` remain green (compose chain 341ms in the scaled check).
