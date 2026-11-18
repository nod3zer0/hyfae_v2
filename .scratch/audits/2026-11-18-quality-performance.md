# Hyfae v2 quality/performance audit — 2026-11-18

Scope: read-only audit of `backend/` and `frontend/`, plus the fixes that were
small and safe enough to land now. Backend commit `06aae3cc` also fixes DM
delivery; commits after it are audit-driven.

## High

### H1 — Unbounded raw-note cache and hot-path snapshots
- `netNotes` was `network.NewNoteStore(0)` (`cap <= 0` = unbounded) and retained
  every delivered note's raw signed bytes forever.
- Several services call `Snapshot()`; `countShelf` in shelf readiness polling is
  the worst case, copying the whole cache up to 10×/s for 30 s.
- Landed: bound the production cache to 10,000 notes
  (`netNoteCacheCapacity`). Persistence through `repobridge` remains the source
  of truth; the cache is only recent raw bytes for serving/backfill.
- Remaining: replace `Snapshot()` in `countShelf`/`checkRepliesReady` with a
  counted/predicate read; consider a `Count(filter)`-style `ContentSource`
  method. Verify with a long relay soak/memory profile.

### H2 — Feed read path is N+1 and unbounded
- `listAuthorFeedNotes` issues one SQL query per followed author, then filters
  kind 1 in Go, then truncates in Go.
- `ListNotesByAuthor`/`ByKind`/`ByTag` have no SQL limit; tags are fetched once
  per returned note.
- Impact: home-feed refresh scales with follows × rows and pulls raw event BLOBs
  before the UI limit is applied. One SQLite connection serializes all requests.
- Recommendation: push kind and limit/cursor into the author query; batch tag
  attachment with the existing `json_each` precedents; eventually one
  `author IN (...)` query. Measure `post.feed` latency in hyfsim before/after.

### H3 — Browser media cache and boot model
- The same 2 GiB cache budget was wired on every tier. On wasm the cache lives
  in the wasm heap, so the budget behaved like "unbounded" to a browser tab.
- Landed: default the browser tier to 256 MiB (`browserMediaCacheBudget`); an
  explicit config override still wins.
- Remaining: the boot suggestion model (~12 MB) is re-base64ed every boot.
  Persist/lazily read it instead.

### H4 — Retired wiki/community still queried by live UI
- `wiki.trending` was issued on every home/All feed build even though the
  backend permanently removes both modules, creating a guaranteed
  unknown-module error.
- Landed: `WikiTeaserController` gates on `moduleVisibilityProvider
  .factChecksAvailable`; regression test proves no query for a retired module.

## Medium

- **Malformed boot config silently ignored**: landed. `InitEngine` now reports
  `stage=config` through the normal boot-failure ABI/test.
- **Hand-rolled request waiters**: landed. `post.delete`/`post.create` now use
  `EngineHelper.sendRequest`, avoiding the known broadcast-listener leak on
  timeout.
- **Whole-screen rebuild on profile patches**: watch
  `authorProfilesVersionProvider` in the card/avatar scope instead of the entire
  feed screen; delete the screen-level watch.
- **Browser event pump is fixed 50 ms `setInterval`**: back off when polls are
  empty; wake immediately on new engine output.
- **Per-event subscription candidate rebuild**: cache evaluated filters and
  invalidate on module collect/restart.
- **Tokenization on ingest bursts**: bound `embedNote` input and route bulk
  catch-up through the batched worker path.
- **Uncoordinated boot fan-out**: gate early component starts on a shared
  network-readiness signal or shared dial budget.
- Landed (small): avatars decode at display resolution instead of full source
  resolution for network, memory, and file images.

## Low

- Split oversized review units (`post.go`, FFI `engine.go`, feed screen).
- Check tracked stray binaries/test artifacts and move misplaced test files.
- Share the repeated 300 ms debounce helper.
- Remove `hy_poll_event_json` when the ABI allows.

## Device-demand summary

- Startup: multiple components independently dial relays; KDF account open
  measured ~0.42 s and create ~0.56 s with ~67 MB allocation on the audit
  machine (Argon2id 64 MiB, t=2).
- Steady state: bounded note cache now caps the raw-byte memory trend; feed
  reads remain the dominant SQLite/CPU churn; browser tabs get a 256 MiB media
  ceiling instead of a nominal 2 GiB disk-class ceiling.
- Background: a 50 ms browser worker timer runs even idle; native is event
  driven.

## Verification

- `make ci` passed backend Go/vet/tests and frontend tests except an
  ERD-notes duplicate that is fixed in `c04dbed2`.
- New tests: malformed config failure, gift-wrap REQ without `Since`, relay-mode
  DM delivery, retired-wiki no-query, plus existing avatar/provider suites.
