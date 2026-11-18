# Fix continuation and network resilience spec — locked 2026-11-18

This is the implementation-ready continuation spec for Hyfae v2. It records the
grilling decisions, the fix queue, and the ticket map. The implementation
workspace is `hyfae-relay-resilience`.

Related audit notes:

- `.scratch/audits/2026-11-18-quality-performance.md`
- `.scratch/audits/2026-11-18-protocols.md`

## Repo rules

- Use `jj`, not `git`.
- Do not run `dart format` across whole trees; format only edited files.
- Backend tests need `-tags=sqlite_fts5`.
- Local CI: `make ci`.
- No invented default Blossom server.

## Locked participation model

### Scope and storage

- Participation is local-only.
- Participation covers signed events, media blobs, and relay/coordination help.
- Relay-plane participation means verified relay-list and coordination help, not
  ordinary relay traffic.
- Any peer with observed exchange is measured, not only follows.
- Store durable per-account aggregate rows, not raw traffic logs.
- Windows: 24h, 7d, and 30d. Retain aggregates for 30 days.
- Keep relay-list facts and route-table rows durable; keep live route health in
  memory.
- All routing and participation state is per local account. There are no
  device-wide account settings.
- Diagnostics JSON export is allowed but must remain payload-free.

### Counters and score

- Count both bytes and items.
- Score combines:
  - 70% event-plane participation,
  - 20% blob-plane participation,
  - 10% relay/coordination help.
- The score uses 70% 24h behavior and 30% 7d behavior.
- Volume is damped with log/sqrt-style diminishing returns.
- Minimum evidence before classification: 64 KiB or 16 items.
- Seed/leech thresholds:
  - seed/balanced boundary: 1.25,
  - balanced/leech boundary: 0.8.
- A peer becomes a contributor at ratio >= 1.25 plus minimum volume.
- Unknown peers with little evidence remain neutral.
- Credit only requested deliveries plus verified coordination help.
- Coordination-help bonus is capped at 25%.
- Repeated coordination help may earn credit per response, but only within a
  per-request/window rate cap.
- Repeated junk or unwanted traffic lowers queue priority.
- HTTP/Blossom traffic is visible as separate non-cooperative transport
  diagnostics but never enters seed/leech participation.

### Display

- Show participation in network map, diagnostics, and profile.
- Show own counters and ratios for 24h / 7d / 30d.
- Show peer scores as exchange ratio plus rounded KiB/MiB bytes.
- Relay UI shows candidates, current relays, recently used relays, and manual
  block.

## Locked serving queue

- Use a weighted fair queue, not hard per-peer quotas.
- Scarcity signal: backlog + uplink utilization + active sessions.
- When capacity is free, serve anyone.
- When scarce:
  - 70% contributor capacity, including the 10% trusted-peer floor,
  - 20% welcome allowance,
  - 10% best effort.
- Direct follows/trusted peers have a small guaranteed floor inside the
  contributor share.
- Plane priority when scarce: control > events > blobs.
- Serving capacity is user-configurable with an adaptive default.
- Desktop/browser keep normal behavior in background.
- Mobile reduces background serving and route use.

## Locked relay routing model

### Route sources and precedence

- Route precedence:
  1. user pins,
  2. own advertised relay list,
  3. peer author-signed relay lists,
  4. topic-signal relays,
  5. bootstrap relays.
- Canonical relay list is `kind:10002`.
- `kind:11002` is an optional fast migration hint, never a replacement for
  `kind:10002`.
- Use the newest `created_at` when lists conflict.
- Fresh lists are primary.
- Lists older than 24h lose priority.
- Lists older than 7d are fallback only.
- Lists older than 7d are emergency-only when no fresher route exists.
- Learn lists at boot and when a route gap appears.
- Forward author-signed `kind:10002` events through existing `kind:30008`
  wants. Peers answer with `Have`, and the requester fetches the real event
  verbatim.
- Do not trust the forwarding peer for list correctness; the author signature
  is the proof.
- Retire `kind:21007` immediately as a hard protocol break.

### Route table and health

- Persist authoritative relay-list facts; keep live health in memory.
- Keep at most 4 learned routes per peer.
- Automatic foreground route budget: 4 relays total.
- Automatic background route budget: 2 relays total.
- Topic-signal relays may enter general failover but are capped:
  - max 2 foreground,
  - max 1 background.
- Unknown topic-signal authors may participate with low weight; follows and
  trusted peers rank higher.
- Probe up to 4 candidate relays every 60s.
- Mark a relay degraded after 2 failures in 30s.
- Relay health checks use NIP-11/kind acceptance when known; unknown relays
  remain temporary until they prove useful.
- Route ranking is:
  - 80% health,
  - 15% freshness,
  - 5% participation.
- Health dominates; participation is only a tie-breaker.
- If no learned route exists, bootstrap immediately.

### Failover and migration

- If the whole current plan fails, use fresh peer routes, then topic-signal
  routes, then bootstrap.
- Prefer remaining healthy relays; do not abandon the whole plan on partial
  failure.
- Temporary relays are used before they are advertised.
- A temporary relay becomes advertised after 3 successes over 10 minutes.
- Maximum 2 automatically advertised relays.
- Advertise the role actually used.
- Publish `kind:10002` plus `kind:11002` when migrating.
- Publish immediately, but only for stable route additions/removals. Do not
  publish transient health changes.
- During migration, keep the old relay usable but deprioritized for 24h.
- Remove an old relay only after repeated failure plus a stable replacement.
- If a new relay fails during migration, fall back to the old relay if it
  works; if both fail, seek a better route.
- User controls are block and pin. Otherwise relay movement is automatic.

### Per-account and blocking rules

- Route tables, route health, participation, and blocked relays are per
  account.
- Blocking a relay removes it from pins, peer lists, topic signals, and
  fallback routes for that account.
- No automatic route is ever device-wide.

## Implementation tickets

| ticket | scope |
|---|---|
| [00](../relay-resilience/issues/00-frontend-test-baseline.md) | Fix the 24 existing Flutter failures before resilience work |
| [01](../relay-resilience/issues/01-relay-route-store.md) | Durable route/list facts and live health model |
| [02](../relay-resilience/issues/02-relay-list-wantlist.md) | Author-signed relay-list discovery over `kind:30008` |
| [03](../relay-resilience/issues/03-relay-failover.md) | Dead-relay failover and friend-route recovery |
| [04](../relay-resilience/issues/04-automatic-relay-publication.md) | Stable-route advertisement and migration publication |
| [05](../relay-resilience/issues/05-participation-ledger.md) | Local participation ledger and ratios |
| [06](../relay-resilience/issues/06-serving-fair-queue.md) | Weighted fair serving queue |
| [07](../relay-resilience/issues/07-protocol-hardening.md) | Marker/Have, WebRTC policy, and memory-bound hardening |
| [08](../relay-resilience/issues/08-relay-participation-ui.md) | Network map, diagnostics, profile, and relay controls |
| [09](../relay-resilience/issues/09-end-to-end-validation.md) | Hyfsim and browser validation |

Implementation order:

1. 00 frontend baseline.
2. 01 route store.
3. 02 relay-list wantlist discovery.
4. 03 failover.
5. 04 automatic publication.
6. 05 participation ledger.
7. 06 serving queue.
8. 07 protocol hardening.
9. 08 UI.
10. 09 end-to-end validation.

## Acceptance

- A node whose home relay dies continues to publish/read through fresh friend
  routes.
- Relay-list discovery works through peers when the target relay is
  unreachable.
- A relay migration is reflected by `10002` and remains compatible with generic
  NIP-65 clients.
- Rapid relay changes do not flap the advertised list.
- A Sybil flood cannot grow route/participation state unboundedly.
- Participation counters match synthetic two-engine traffic.
- The fair queue preferentially serves contributors when scarce but still
  serves others when free.
