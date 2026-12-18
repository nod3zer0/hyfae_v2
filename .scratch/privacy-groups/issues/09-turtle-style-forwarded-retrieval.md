# 09: Turtle-style forwarded retrieval

Status: proposed
Type: design
Blocked by: 05, 06

## Goal

Evaluate friend-to-friend forwarding as an optional request-routing tier that
reduces holder visibility into request origin, after anonymous request
sessions and protected transport have precise guarantees.

## Required design

- Use explicit opt-in routing peers, separate from content-audience circles
  and never derived from public follows/trust shares as though those were
  secret routing relationships.
- Forward requests without the account pubkey, using random request IDs,
  bounded TTL/hops, reverse-path responses, replay suppression, and per-peer
  item/byte/concurrency budgets.
- Keep response/fetch/media resolution inside the same anonymous routing
  context; a direct account-signed fulfillment would defeat the route.
- Initially limit the design to discovery/location hints while relays carry
  original events under ADR 0051. Forwarding actual events peer-to-peer
  requires an explicit superseding decision, not an accidental second event
  fabric.
- Let stable volunteered nodes forward/aggregate traffic with resource caps;
  intermittent phones may consume routes without being required to serve.
- Evaluate batching, jitter, padding, and optional dummy traffic against
  latency, bandwidth, battery, and duplicate-fulfillment costs.
- State residual attacks honestly: first-hop observation, malicious or
  colluding peers, small anonymity sets, route intersection, global timing
  correlation, and archived requests.
- Never fall back to direct identified/public retrieval when the protected
  route fails unless the user/circle policy explicitly permits that weaker
  boundary.

## Acceptance

- Simulations compare direct anonymous requests with Turtle forwarding for
  success rate, p50/p95 latency, bandwidth, battery, churn, and malicious
  peers.
- Tests demonstrate loop/replay suppression, budget enforcement, reverse-path
  expiry, and no cross-scope or direct-identified fallback.
- The design names its anonymity set and adversary limits rather than
  treating hop count as an anonymity guarantee.
- The event-transport boundary remains explicit and consistent with ADR 0051
  unless that ADR is deliberately superseded.
