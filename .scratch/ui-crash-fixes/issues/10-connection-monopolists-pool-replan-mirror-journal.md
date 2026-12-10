# 10 — the freeze cascade, part three: the connection monopolists (pool pass, retention replan, hot mirror journal)

Date: 2026-12-11 ~00:30. Build `zkvqutlm+bc41ea11` verified live in a
driven Chrome (managed Chromium, fresh profile, real account
`npub12ji…qn6p`, passphrase custody flow, tag browser, joins,
backfills, reloads).

## What the live run proved

- Ticket 07 (serialized backfill) + 09 (resync rollbacks) hold: during
  the two-join burst the pinned row STAYED (the old code reverted it),
  timeouts dropped from the user's unending storm to a handful, and
  the UI recovered every time.
- The user's "tags go missing" had a SECOND layer: `retention.interest.set`
  was never a small write. It runs `executeCurrent` → `evaluate` → the
  FULL storage-accounting snapshot (every logical object, wiki, alias,
  orphan, rebuildable) plus the synchronous pump replan and tag-history
  hooks — seconds on the single connection per join, past the 4s
  ladder, with NO error surfaced (the handler just ran long). The join
  looked fine in the UI and silently never persisted.

## Fixes (backend)

1. **Feed-pool projection demoted off the foreground paths**
   (`feed_pools.go`): writes only mark dirty + kick a single drain
   goroutine; `List` serves last-built rows and kicks — no inline
   full-scan on the read path. The drain waits out the 2s debounce,
   stands down while a foreground op is in flight (the same waitGate
   the mirror checkpoint uses) for a bounded 2s, requires 400ms of
   foreground quiet (the counter dips to zero between two queued UI
   ops — a bare check let the pass slip into the gap), and the pass is
   PREEMPTIBLE: it aborts without writing at phase boundaries
   (`errPoolPassDeferred`) when an op shows up mid-pass. Freshness
   rides `Provisional` — batched per-id projection for notes the table
   has not caught up with, merged in `composedFeed`
   (TestPost_CreateThenFeedFindsItByTag still passes). Boot `Rebuild`
   stays synchronous as the baseline.
2. **`interest.set` / `subscription.set|remove` replan off the op path**
   (`retention.go`): the interest rows persist synchronously (the
   caller's answer), the eviction-plan evaluation and the pump/want
   hooks run on a background goroutine.
3. **`temp_store(2)` on both js DSNs** (`dsn_js.go`, `dsn_mirror_js.go`):
   the wasm process has no filesystem (syscall/js answers ENOSYS); a
   sorter spill resolving `/tmp/<n>.db` died mid-query with "disk I/O
   error … not implemented on js". In-memory temp storage removes the
   path.
4. **Mirror recovery gate before restore** (`mirror_js.go`): a
   checkpoint killed mid-copy (tab close during the storm) leaves a
   HOT journal on the snapshot; the next boot's `Restore` opens the
   mirror READONLY and cannot roll it back — "attempt to write a
   readonly database" bricked every boot (repro'd twice live), and an
   `immutable=1` first attempt then read torn pages as "database disk
   image is malformed". The gate opens the snapshot through one
   transient READWRITE connection first (rolling the hot journal
   back), runs `PRAGMA quick_check`, and boots empty on a malformed
   snapshot — the mirror is a durability aid, never a boot-bricker
   (the sealed key lives in IndexedDB).

## Live verification

Fresh profile → account create → onboarding tags → join #bluesky (40
backfilled) → join two more back-to-back: 2 timeouts total (vs the
user's unending storm), pinned rows stayed through a reload, boot
after a mid-copy kill recovered (tag data intact), account gate showed
the picker without minting an account (ticket 08 holds).

## Known residual

The subscriptions sheet's "All held tags" rows lag the Subscribed list
by one rebuild (the sheet reads the same provider); a burned join shows
Join until the outbox confirms. The remaining 4s timeouts during a
backfill burst are the ladder's own burns (each retried), not UI
freezes.

## Pre-existing (not this change)

`pkg/erddoc` TestERD_IsUpToDate/MermaidShape fail on the clean base:
the materialized-pools cutover (2026-12-09) never added
`feed_pool_posts`/`feed_asks` to `docs/ERD-notes.md`. Follow-up.
