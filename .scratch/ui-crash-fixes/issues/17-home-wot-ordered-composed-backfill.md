# 17 — Home is WoT-ordered everywhere; the composed page backfills

Date: 2026-12-11 ~16:45. Owner: "That's mistake that keeps returning,
home should be wot ordered. Also that thing should not happen in tags
as when we don't have enough posts in one pool it gets supplemented
from others (benefit of doubt backfill)."

Report that triggered it: "Home is now really fast great. But when I
open tag like gaming its empty" — on a build where Home renders the
gaming posts fine.

## Why the two reads diverged (root cause)

One `post.feed` op, two pipelines:

- **Home's authors branch** sends `rank` → composed. **Home's tags
  branch did NOT** → backend recency path. Every tag *slice* sends
  `rank` → composed. So Home's tag contribution ordered recency while
  the gaming slice composed — same held posts, different assembly.
  `toRankParams()`'s doc documents the previous form of exactly this
  regression ("neutral is the default composition, NOT unranked" —
  "Rank by trust disabled in most feeds" had shipped before). The
  omission lived in the tags branch only; now every Home branch sends
  the composition params.

- **The composed page never backfills outside the projection.**
  `composedFeed` composes ONLY from the pool table's rows; a candidate
  the projection missed (the drain defers during foreground ops, the
  write-time classification dropped the row) never entered the pools,
  and a quota mix under-serving the surviving classes thins the page.
  The owner's "pools supplement each other" contract holds WITHIN the
  pool table (`nextPool`'s richest fallback, the derived AgreeSplit's
  clamp) — the hole was the boundary. Fix: whatever the composition
  left unserved of the read's own candidate set backfills the page in
  recency order, deduped against the served set — ADR 0032's
  "full feed beats pure composition", which `SoftFloorBackfills`
  already pins for the thin-rated shape. Composed members lead; the
  gap trails in recency order; the cursor/Read flags ride unchanged.

## Pins (both sides, so neither regresses again)

- `home_feed_provider_test.dart` — "Home's tag branch sends the
  composition params": every recorded tag-branch payload must carry a
  rank map. `_HomeEngine.feedPayloads` records payloads in order.
- `feed_composed_internal_test.go` — `stubPoolStore` (rows for two
  candidates, third absent): the composed page must serve all three,
  backfilled candidate trailing in recency order.

## Verification

post suite green; Home provider tests 5/5; analyze 0; wasm rebuilt.
Full flutter suite at write time.
