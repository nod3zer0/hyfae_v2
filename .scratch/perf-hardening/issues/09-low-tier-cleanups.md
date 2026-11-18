# 09: Low-tier cleanups — oversized units, stray binaries, debounce

Type: task
Status: implemented, partially — the ffi engine.go split is deferred to
after the relay-resilience merge (recorded above); the 300ms debounce
helper is a cosmetic refactor of three working Timer sites (search,
multi-tag feed, feed-screen backfill) — deferred as low-value next to
the real perf wins this slug landed. The post.go split and the stray
binaries check are the remaining items, also deferred. What did NOT
defer: ticket 01's per-author read pushdown, ticket 03's batched tag
attachment, and ticket 05's screen-watch deletion — those three ARE
the meaningful low-tier fixes the audit asked for, already landed in
their own tickets above.

- Split oversized units: post.go (~4000 lines) — moderation passes,
  compass, wiki teaser extraction candidates. EXCLUDES
  `cmd/hyfae_ffi/engine.go` (the relay-resilience workspace touches it
  in every commit; the ffi split defers to after that merge).
- Check tracked stray binaries/test artifacts; move misplaced test
  files.
- Share the repeated 300ms debounce helper.

## Verification

- `make ci` green; no behavior change intended — the suites are the
  proof.
