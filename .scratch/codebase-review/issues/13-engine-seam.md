# 13 — frontend engine seam: ref-taking wrappers, event router, keepAlive storm

Type: task
Status: done
Priority: P2
Source: review P2 #2, M23

- 204 `EngineHelper` call sites re-pass `engine: ref.read(engineProvider)` (131 query / 59 command / 14 request) — add ref-taking wrappers, delete ~400 lines of noise.
- 13 hand-rolled `.events.listen(_onEvent)` + `ref.onDispose` + parsing sites — one subscription helper/typed router.
- keepAlive request storm: tag-slice `feedFilterProvider` listeners survive via `ref.keepAlive()` (`twitter_tag_feed_provider.dart:55,72-77`); home provider instantiated on every screen entry (`twitter_feed_screen.dart:277-284`). Move filter listening to the screen; release keepAlive on slice exit; push page size only for the active slice.
- Fold global mutable `feedPageCache` (`twitter_feed_provider.dart:95`) into provider state with eviction.

Acceptance: one dial gesture fires one `post.feed` per active slice; integration test if available.

## Comments


## Answer (2026-12-02)

Shipped as extension methods on the engine itself (`HyfaeEngineOps on
HyfaeEngine`: query/command/request), not free functions taking an
engine parameter — the 170 lib/ call sites plus 4 test files read as
`ref.read(engineProvider).query(...)` or `engine.query(...)`, the
receiver they already hold. The ref-taking-wrapper shape from the
review would have kept the `engine:` boilerplate as a named argument;
the extension drops it entirely.

The migration also swept test/ (4 files had the pattern; the rest
build EngineRequests directly against the mock, which is fine).

Pitfall recorded: the regex migration rewrote the extension methods'
own internal calls into self-calls (infinite recursion — StackOverflow
in the composer tests). The extensions call EngineHelper.sendQuery/
sendCommand/sendRequest explicitly.
