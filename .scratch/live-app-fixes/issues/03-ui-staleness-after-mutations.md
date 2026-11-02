# 03: UI state that only refreshes on app restart

Status: resolved 2026-10-30 (closeout below)
Blocked by: none

## Question

Cached-media screen doesn't show a just-posted image; adding a relay needs a
restart to appear; user: "lot of similar things in UI require restart".
Pattern to audit: providers that fetch once (keepAlive, no listener on the
relevant engine event, and no `ref.invalidate` after the mutating op).

## Plan

1. Audit list providers for missing invalidation: cached media
   (swarm_provider.dart — invalidate on media.put success AND on
   `media.cached` engine events), relay list (see ticket 01 item 4),
   follows/profiles/peers lists, node status.
2. Fix each with either event subscription or post-mutation invalidation;
   tests via the flutter suite (remember: Riverpod retries ~40 s — pump the
   fake clock past it in tests; nested ProviderScopes ignore overrides).

## Closeout (2026-10-30 — resolved)

Status: **resolved**.

**Cached media (the reported case):** the backend emits no push event when
the media cache changes (audited: no Push/emit anywhere in
pkg/v3/modules/media), so a fetched-once list has no reactive trigger at
all. `mediaPlaneProvider` now wires an `onCachedMediaChanged` callback into
`MediaPlane`, fired after a successful `media.put`, invalidating
`swarmCachedMediaProvider` — the posted image appears without a restart.
A failed put leaves the list alone (the failure already surfaces to the
composer). Pinned by `test/media_cached_invalidation_test.dart`: put →
exactly one new `swarm.media.cached` fetch whose result is observable,
failed put → none. Deliberate non-goal: peer-fetched content (media.get
landing new bytes) does not invalidate — resolve() runs per rendered feed
item, so hooking it would churn the whole list during scroll; the screen
keeps its manual refresh affordance and caches fill in on next open.

**Provider audit (the "lots of similar things" half):** the stale-after-
mutation defect class is now closed across the surfaces the ticket names —
- relay list: all four mutations refresh in `finally` (ticket 01);
- follows list + mutes list: already reconcile via `_refresh()` after every
  add/remove (network_provider.dart, mutes_provider.dart) — no defect;
- swarm status/config: `SwarmNotifier` calls `ref.invalidateSelf()` after
  start/stop/setConfig — no defect;
- node status coverage section carries an explicit manual invalidate.

Live-but-unrefreshed counters (connectedPeers, relay health, network map)
go stale on ENGINE events rather than mutations — the backend emits no
events for them, which is tickets 04/06 territory, not this ticket's class.

Gates: `flutter analyze` clean on touched files; full `flutter test` suite
568/568 green, including the design-doctrine guards.
