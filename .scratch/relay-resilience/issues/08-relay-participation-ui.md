# 08: Relay and participation UI

## Problem

Route failover and participation are invisible, so users cannot understand
connectivity or block a bad relay.

## Scope

- Network map: reachable follows, relay coverage, learned routes, route source,
  freshness, and health.
- Diagnostics: participation counters, ratios, serving/decline reasons, and
  non-cooperative HTTP/Blossom transport separately.
- Profile: per-peer participation summary.
- Relay settings: candidates, current, recently used, manual block, and pins.
- Show temporary fallback relays as temporary, not pins.
- Show route source and freshness.
- Keep all values local; no publishing of participation data.

## Acceptance

- A dead home relay is visible as unhealthy with its replacement shown.
- A user can block a relay and it disappears from all sources.
- HTTP/Blossom never appears as peer participation.
- Screens render empty state honestly on a fresh account.
