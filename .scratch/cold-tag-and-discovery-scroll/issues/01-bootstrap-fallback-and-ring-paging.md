# 01: A freshly pinned tag is empty; the Discovery feed does not page on scroll

## Status

done 2026-09-28

## Report

Two issues from the user's live test, verbatim:

> When I pin new tag its always empty unles me or my friends psted
> something. But I want it to search for posts on relays with tags,
> unknown users should have benefit of a doubt. Discover feed also has
> issue. when I scroll down its not updated with new posts.

## Diagnosis

**Issue 1 (pinned tag empty).** `widenThinTagFeed` (ticket 20's routing
half) only queried the relays adopted from trusted peers'
kind:30002 signals — `consultedRelayIDs(tag)` returned exactly what
`view.DiscoveredRelaysByTag` held. On a node with no trusted signals
for the tag, that set is empty, the gate short-circuits, and the feed
answers local-only. Day-zero node: nothing. The planner
(`GetOptimalRelays`) also unions in tag-activity relays, but a freshly
pinned tag has no observed activity either — an empty plan queried
nothing and the empty answer was indistinguishable from "the network
has nothing". `ConnectionManager.Publish` already solves the same
problem for writes: an empty plan falls back to `DefaultBootstrapRelays`.

**Issue 2 (Discovery scroll stale).** `handleDiscoveryFeed` read the
whole ring through `capFeed` (head-only limit, no cursor), and
`_maybeTriggerBackfill` in the feed screen only handled `_TagSlice`
(the wantlist backfill). Scrolling the Discovery slice triggered
nothing, so the feed stayed at the one head page fetched in `build()`.

## Fix

### Issue 1 — bootstrap fallback for cold tag reads

- `network.Filter` gains `FallbackToBootstrap bool`: an opt-in flag a
  caller sets when its read must ask the network even with no peer
  signals. `ConnectionManager.Query` honors it: when the planner
  returns an empty endpoint list and the flag is set, the endpoints
  become `rankEndpoints(DefaultBootstrapRelays)` — Publish's own
  day-zero rule (lvp-finishing ticket 02) applied to reads.
- `widenThinTagFeed` sets the flag on its Query call and, when
  `consultedRelayIDs(tag)` is empty, reports the bootstrap seeds in
  the response's `consultedRelays` so the routing decision stays
  observable (the same reporting rule as with signalled relays).
- The consulted report also widens to match what `GetOptimalRelays`
  actually plans for a tag read: observed tag-activity relays are
  reported alongside discovered ones. Before this, a tag routed via
  tag-activity reported zero consulted relays — the observable said
  "local-only" while the query had dialed a relay.

### Issue 2 — offset paging for the Discovery ring

- `DiscoveryFeedRequest` gains `Offset int`: applied to the
  newest-first ring before `capFeed`, so offset 0 is the head page and
  a growing offset walks toward older posts. A past-the-end offset
  answers the empty page (not an error).
- `TwitterDiscoveryFeedController` gains `loadMore()`: fetches at the
  current offset, appends the page (deduped by note id — the ring
  keeps sampling in the background so a later page's window can overlap
  the head page's), and marks the ring exhausted when a page comes
  back short of the requested limit. Refresh rewrites instead of
  appending (tracked per requestId: an in-flight loadMore's result must
  not append onto a refreshed state).
- `_maybeTriggerBackfill` in the feed screen routes `_DiscoverySlice`
  to `loadMore()` behind the same 300ms viewport-idle debounce the
  tag backfill uses; the controller's loading/exhausted guards keep it
  from firing per scroll tick.

## Deliberate semantic change

Ticket 20's "never-worse criterion 3" (a cold tag dials nothing) is
overruled by the user's call, recorded here: **a freshly pinned tag
with no peer signals must still ask the network — "unknown users
should have benefit of the doubt."** The narrowed never-worse rule
that survives: no learned relay (tag-activity, outbox) joins a cold
tag's routing, and the bootstrap seeds never pile on top of a
non-empty plan. Three tests that pinned the old semantics were
updated with the reasoning recorded in each: the Go
`FeedWithNoDiscoveredCandidatesIsLocalOnly`, the FFI
`TestFeedRoutingObservesTopicSignals` baseline, and the Dart
roundtrip's "local-only" baseline (which becomes "consults the
bootstrap seeds").

## Tests

- Go: `TestPost_ColdTagFallsBackToBootstrapRelays` (a cold tag dials
  all three seeds and merges the post),
  `TestPost_DiscoveryFeedPagesByOffset` (offset pages walk the ring
  with no overlap, past-the-end is the empty page); the two existing
  routing tests re-asserted against the new consulted-relays
  reporting.
- Dart: `_PagedEngine`-backed tests — the offset walk appends without
  overlap and stops at exhaustion, refresh rewrites rather than
  appends, and the walk resumes from the rewritten state.

Full backend suite green except `pkg/v3/modules/swarm` (two failures,
both `bind: address already in use` on port 4002 — the user's running
frontend app holds the port; unrelated to this change, passes with
the app closed). 135 frontend tests green, analyze clean,
libhyfae.so rebuilt.

## Post-review notes

Self-review pass over the commit, one fix:

- The initial `consultedRelayIDs` widening (tag-activity relays
  reported) ran unconditionally, but `p.view` can be nil in
  module-level tests that wire the post module without a relayhost —
  guarded with the same `p.view != nil` check `consultedRelayIDs`
  itself uses.
