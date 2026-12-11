# 11 — widen off the op path (the priority doctrine): design + research notes

Date: 2026-12-11 ~02:30. Owner's direction: "the user's active screen
should focus the app's effort, but it should not freeze the whole app
to load thousands of notes. There needs to be priorities. The user
doesn't care that we weren't able to discover x relays — reply with
what we have and fill it in as they scroll with what loaded in the
meantime."

## The contract to build

- `post.feed` (tag and author paths) answers **purely from local
  data** — inside its ladder whatever the relays are doing.
- An empty-or-stale set **marks itself stale** (the queue below).
- The **sweep worker** widens queued sets on its own cadence: one
  worker, fetches bounded (AnswerBudget), save loops yielding to
  foreground ops (the 21:31 pacing), completion firing the throttled
  `post.ingested` signal so the feed's quiet re-read fills the screen
  while the user reads.
- Explicit `Widen: true` (pull-to-refresh, a join's widening) may run
  inline — the caller asked for the network round trip — still
  semaphore-guarded so two gestures never stack fetches.
- Per-tag cooldown (5min) keeps an outage from burning the budget in a
  loop.

## What tonight's attempt established (vromwxnl is the shipped state)

The queue machinery itself is straightforward (a previous draft built
it: `QueuedWidenState` + `WidenJob` + one-worker drain + cooldowns).
It is NOT committed because the contract tests exposed a real unknown
that must be solved first:

**The test-engine Save from a widen goroutine never reaches the sql
repo.** Probes (kept out of the final diff): the queue worker entered,
`p.notes != nil`, `p.conn != nil`, the widen's `conn.Query` returned
the fixture note, the save probe printed "save probe" — and the probe
inside `sqlNoteRepo.Save` never printed. The goroutine never
completed. A bounded `ctx` (10s) did not change it. Meanwhile the SAME
save path inline (under `handle`) completes and the old tests passed.
So something about the **engine-wired `p.notes` repo under a
non-handle goroutine** differs — candidates: an engine-scoped ctx
dependency (`module.Context`'s embedded `context.Context` wiring), an
enginetest store indirection, or the pool's single-connection handoff
to a goroutine the engine's wrapper is not bookkeeping.

**Research next steps (in order):**
1. Instrument `sqlNoteRepo.Save` + `withTx` with timing prints and
   run ONE cold-tag test with the queue wired: establish whether the
   goroutine's Save blocks in `BeginTx` (pool handoff), in a gate
   (`blockedTagFor`'s queries), or never enters (nil-repo defer).
2. Check `Post.Provision`'s `p.notes` wiring vs what the engine
   delivers to a background goroutine — the engine may resolve module
   stores per-request (a request-scoped store indirection the queue
   goroutine cannot see).
3. If the pool handoff is the cause: the drain/checkpoint precedent
   (they take `pool.Conn` on their own goroutines successfully)
   shows the shape that works — mirror it.

## The frontend half (independent, safe to build now)

The home feed's re-read loop already implements the consumer half:
the throttled `post.ingested` signal + the 8s backoff after a failed
read. When the backend's reads go purely local, the same signal fills
the feed as the sweep lands posts — no frontend change needed beyond
what shipped in `ktkqnxop`.

## Interim behavior (current shipped state, vromwxnl)

Reads stay inline but bounded (1.5s consult budget, global semaphore,
2 stale tags per read, provisional merge capped at two pages,
one-shot rehydrate). With healthy relays the ladder holds. With
relays down, the home feed burns its ladder — the honest interim
limitation until this ticket lands.
