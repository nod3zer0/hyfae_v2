# 03: Dead-relay failover and friend-route recovery

## Problem

A dead pinned/home relay can leave a node unable to publish or read even when
friends know healthy relays.

## Scope

- Trigger degradation after 2 failures in 30s.
- Prefer remaining healthy relays before changing the whole plan.
- If the whole plan is unreachable, build a temporary fallback set:
  1. fresh peer relay lists,
  2. topic-signal relays,
  3. bootstrap.
- Foreground automatic budget: 4 total relays.
- Mobile background automatic budget: 2 total relays.
- Topic-signal cap: 2 foreground, 1 background.
- Probe up to 4 candidates every 60s.
- Rank learned routes 80% health / 15% freshness / 5% participation.
- Mark fallback relays temporary; only the user can pin.
- Re-stand subscriptions and backfill missed content after failover.
- If no learned route exists, bootstrap immediately.

## Acceptance

- A hyfsim test with a dead home relay succeeds through a friend route.
- Partial relay failure does not discard healthy relays.
- Bootstrap is used only after learned sources fail.
- Route/participation tables stay bounded.
