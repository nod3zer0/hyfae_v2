# 03: UI state that only refreshes on app restart

Status: open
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
