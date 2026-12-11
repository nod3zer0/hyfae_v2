# 11 — widen off the op path (the priority doctrine): DONE

Date: 2026-12-11 ~11:40. Owner's direction: "the user's active screen
should focus the app's effort, but it should not freeze the whole app
to load thousands of notes. There needs to be priorities. The user
doesn't care that we weren't able to discover x relays — reply with
what we have and fill it in as they scroll with what loaded in the
meantime."

## The shipped contract

- **`post.feed` never networks** (tag and author paths): the read
  answers purely from local data — inside its ladder whatever the
  relays are doing. An empty-or-stale set ENQUEUES the widen; an
  explicit `Widen: true` (pull-to-refresh, a join's widening) runs
  inline — the caller asked for the network round trip — still
  semaphore-guarded so two gestures never stack fetches.
- **The sweep worker** (`QueuedWidenState`): one worker widens queued
  sets on its own cadence — fetches bounded (1.5s AnswerBudget, 10s
  job bound), save loops yielding to foreground ops (the 21:31
  pacing) — and fires the throttled `post.ingested` signal on
  completion, so the feed's quiet re-read fills the screen while the
  user reads. The enqueuing read's planner plan rides the job and is
  reported back through `LastConsulted` — the next read of the set
  carries the routing observable.
- **Per-tag cooldown** (5min) keeps an outage from burning the budget
  in a loop; per-set dedup keeps a shared relay reported once.
- **`HyfaeModule` returns the receiver** (the debugging find): the
  engine's `New` was manufacturing a fresh `&Post{}` and discarding
  every pre-built instance — pre-wired state (`QueuedWiden`, the
  gate) was silently nil on the object the handlers ran on. The
  pre-made-instance pattern the composition root uses requires the
  receiver; modules without pre-built state are unaffected.
- **`json_each` is gone from the pool queries** (the empty-feed
  root): its temp b-tree was the "disk I/O error: open /tmp/….db"
  family on the wasm tier — a silent failure left the materialized
  table empty and every read provisional forever. Provisional filters
  the rebuild's recency window in Go; tags/ratings lookups are plain
  bounded parameter IN-lists.
- **The drain backs off**: 8s debounce (reads bridge the lag through
  Provisional), the same 400ms post-op quiet window the retention
  gate holds, and its write transaction yields-and-retries on
  SQLITE_BUSY — on multi-connection tiers the user's write wins, the
  derived side retries (the fake-bus boot race's locked-database
  failure).

## Live verification (driven Chrome, fresh profile)

- Home feed renders posts with images, tags, authors; scrolls load
  new pages smoothly; the pull-to-refresh (Widen:true) consults the
  healthy relays inline and reports them.
- `post.feed` timeouts: ZERO across the settled windows (vs the
  unending storm of the 00:52 log). Residual burns are
  profile/labels/notification reads — separate op family, next
  ticket.
- Boot → sweep widens stale tags in the background → posts land →
  the feed fills while reading. Beat checkpoints capture; reload
  restores everything.

## Verification

Native: full `./pkg/...` green (including the fake-bus boot race
after the busy-retry fix). `flutter test` +896 (5 skips), analyze 0.
wasm build green.
