# 01: Durable relay route/list store

## Problem

Relay knowledge is spread across `NetworkView`, `Convergence`, referrals, and
topic signals. There is no unified per-account route table with source,
freshness, role, and health.

## Scope

- Add a per-account route/list model that records:
  - peer,
  - relay id,
  - role: inbox/outbox/both,
  - addresses,
  - source: pin, self list, peer list, topic signal, bootstrap,
  - created/seen/verified time,
  - health,
  - usefulness,
  - temporary flag.
- Persist authoritative relay-list facts.
- Keep live health in memory.
- Bound learned routes per peer to 4.
- Expire unused candidate relays after 7 days unless refreshed.
- Remove blocked relays from every source for the local account.
- Preserve user pins as permanent.

## Acceptance

- A peer's current `kind:10002` can be represented and queried.
- A dead route is distinguishable from an unknown route.
- Blocking removes the relay from all learned sources.
- Restart preserves durable list facts but not transient health.
- Sybil floods cannot grow the table unboundedly.
