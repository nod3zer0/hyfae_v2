# error-triage

The three runtime errors and two feed-content complaints reported against
the ui-rework build (2026-09). One fix-ticket per report plus a diagnosis
record for the one that resisted a root cause.

## Tickets

- 01 firehose scoping (resolved)
- 02 unmodifiable-list error handler (resolved)
- 03 feed polish open questions (resolved — recorded, answered)
- 04 compass agreement read-back (resolved)

## Notes

- The user's DB at `~/Documents/hyfae_v3.db` is the live one (not
  `~/.local/share/.../hyfae.db`); all counts below were measured there.

## Decisions-so-far

- **04 compass read-back**: storage was precise all along (live DB
  floats, float64 JSON, REAL columns); the loss was display-side —
  toggleRatingPanel always reset compassX to 0 and seeded Y from the
  community average, and no surface showed agreement. New `rating.get`
  op returns self's own stored (agreement, quality); the compass
  re-opens at the exact position; history rows render both axes.
  `.scratch/error-triage/issues/04-compass-readback.md`

- **01 firehose (and the PC freeze)**: measured `kind:1` census at
  24,011 notes, 2,933 distinct authors, ~1,300/day arrival rate, ~8%
  (1,931) from followed authors; sampled contents are bot JSON spam.
  Root cause chain: the startup pump's kinds-only REQ has no authors
  and no tags, so `GetOptimalRelays` plans nothing, so
  `ConnectionManager.Subscribe` falls back to pinned +
  `DefaultBootstrapRelays` (public relays) and live-tails the global
  kind-1 firehose; the post module's subscription filter is kinds-only,
  so it ingests everything; the All feed's no-filter path is
  `ListByKind` over everything ingested. Fixed on both legs: the posts
  REQ is now follow-scoped (authors = self + followed, replanned on
  follow.add/remove via `OnFollowsChanged`), a one-time purge clears
  the already-ingested spam (settings-keyed), and `FeedRequest.Limit`
  bounds every feed path — the freeze's payload leg was the All feed
  answering with all 24k posts as one FFI JSON while the frontend's
  `{'limit': 40}` was silently ignored (no such field existed).
  ADR 0024's inbound paragraph records the wire split.
  `.scratch/error-triage/issues/01-follow-scoped-firehose.md`
- **"articles are shown in twitter feed"**: all 14 wiki_revisions in
  the live DB are FFI test fixtures (`ffi-group-a-article`,
  `merge-inbox-basics`, `self-merge-loop`, `test`) — the wiki teaser
  rail (ui-rework 03, `wiki.trending`) rendering test junk from the
  DB, NOT firehose spam and not a regression. Recorded as an open
  question in ticket 03: the rail is by-design, but the user's report
  may mean they want it gone or want local test data purged.
- **8821 kind "collision" (dm rumor vs wiki merge-response)**: not a
  defect — ADR 0023's own rule is that sealed-message kinds need
  uniqueness only across this node's sealed kinds; dm's 8821 never
  appears unwrapped on the wire (NIP-59 only exposes the gift wrap's
  kind 1059), wiki's 8821 is a public kind. The two never meet. Closed
  with no code change.
- **02 unmodifiable list**: root cause was a conditional-expression
  cascade in `twitter_feed_screen.dart`'s build — `cond ? a : b..sort()`
  binds the cascade to the ternary result, so the neutral-filter
  default sorted the provider's own `const []` (unmodifiable). The
  media_kit timing correlation was coincidence (same rebuild batch).
  Fixed with a plain if/else; every other cascade site in the codebase
  audited safe (statement position, local lists). The stack-trace
  printing in FlutterError.onError is what identified it.
  `.scratch/error-triage/issues/02-unmodifiable-list-stack-trace.md`
- **revision-context provider error**: fixed in change `xllysxrp`
  (build() returning empty state + scheduleMicrotask deferral);
  dart analyze clean, 126/126 frontend tests pass.
