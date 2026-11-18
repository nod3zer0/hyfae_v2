# 09: Low-tier cleanups — oversized units, stray binaries, debounce

Type: task
Status: open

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
