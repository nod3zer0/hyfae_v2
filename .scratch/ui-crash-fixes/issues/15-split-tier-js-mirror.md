# 15 — split-tier wasm reads: the JS-native hot mirror (spec)

Date: 2026-12-11 ~14:30. Owner quoted the fork approvingly after the
13:40 fixes; this is the design to greenlight or shelve. Predecessor:
`.scratch/hyfae-release/materialized-pools/spec.md` (write-time SQL
projections — same instinct, kept inside the engine; this goes
outside it).

## The ceiling that motivates this

Tickets 08–14 removed the wasm tier's op waste: foreground yield,
checkpoint gate, retry adoption, ingest budget, epoch-cached trust,
batched profile.fetch, queued widens. What remains is structural:
one worker thread, one SQLite connection, no WAL. Two ops can start
concurrently but never EXECUTE concurrently — a 5ms read still queues
behind a 200ms one. No storage swap fixes that (Badger/Redis/MVCC
change lock behavior, not the thread); the browser's own storage
layer is the only thing in the tab that runs on other threads.

## Architecture

```
┌─ main thread (Dart/Flutter UI) ─────────────────────┐
│  Riverpod providers                                  │
│    read  ──────────────► JS MIRROR (IndexedDB)       │
│    │                     fresh: instant, parallel    │
│    └──── miss/stale ──► engine op (worker, queued)   │
└──────────────────────────────────────────────────────┘
┌─ worker thread (Go engine, authority) ──────────────┐
│  identity, signing, sync, trust, moderation, OPFS    │
│  every state change ──► change events (existing      │
│  post.ingested / profile.updated / signal stream)    │
└──────────────────────────┬───────────────────────────┘
                           ▼ patch the mirror (main thread)
```

- The engine stays the authority — nothing trusts the mirror for
  identity, signing, or sync decisions. The mirror holds ONLY the
  read projections: composed feed rows, post cards' enrichment
  (labels, engagement counts, author names/avatars), tag counts.
- Reads: the UI reads the mirror first (IndexedDB get, sub-millisecond,
  browser-threaded — genuinely parallel with any engine op in
  flight). Mirror miss or stale marker → the engine op as today.
- Patches: the existing event stream (post.ingested, profile.updated,
  the signal bus) writes the mirror on the main thread. No new wire
  format; the events already flow.
- Joins that need cross-store data (a feed row joining trust scores)
  are precomputed INTO the mirror by the same event handlers — the
  engine already materializes these shapes (materialized-pools); the
  mirror is their JS-side cache.

## What this buys

- Scroll, feed paging, and profile enrichment stop queueing behind
  ingest/widen/checkpoint entirely — the user-visible freeze class
  ends, not shrinks.
- Engine op load drops by the whole hot-read share, shrinking the
  queue that remains for genuinely-authoritative ops.

## Costs and open decisions

1. **Two stores, one consistency story.** The mirror is a cache with
   event-driven invalidation; a missed patch shows a stale row until
   the next signal. Mitigation: per-row freshness stamps + the
   existing quiet re-read cadence.
2. **No cross-store SQL.** Anything the engine composes via joins
   must arrive precomposed in the patch events. The materialized
   pools' projections already are that shape — the work is wiring
   them into the event payloads.
3. **Wasm e2e surface grows**: mirror hydration on boot (async,
   before first frame), mirror reset on account switch/logout
   (IndexedDB per-account database names), and a migration story is
   NOT needed (owner directive: no backward compatibility).
4. **Where the mirror lives**: `frontend/lib/src/core/ffi/` sibling
   (`mirror/`), one IndexedDB database per account pubkey, versioned
   object stores per projection.

## Phasing

- **P1 — read-through cache for the top storms**: profile enrichment
  (author_profiles_provider) + post labels + engagement counts. These
  were every storm's headline. Engine untouched except: the existing
  events gain the fields the mirror needs (many already carry them).
- **P2 — composed feed rows**: home/tag/friends pages served from the
  mirror; engine feed ops become the backfill path.
- **P3 — delete the duplicated engine-side projections** the mirror
  obsoletes (post.getContext's engagement leg, labels batching),
  per the no-compat directive.

P1 alone is small (one cache class, two providers rewired, event
payloads verified) and measurable on the 12:59 storm shape directly.

## Verification plan per phase

Existing suites green; for the wasm tier: the e2e flows
(tool/e2e) plus a new mirror-persistence flow (reload keeps the
mirror; account switch resets it). Burn-count measurement ONLY in an
environment with working DNS (the headless test browser has none —
ticket 12's caveat) or on the owner's own session.
