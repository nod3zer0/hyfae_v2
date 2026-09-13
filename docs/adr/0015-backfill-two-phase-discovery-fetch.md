# Backfill: two-phase discovery/fetch, scoped to the convergence set

Backfill recovers content from relays and peers already in a client's convergence set (friends, bootstrap relays) — not the open internet. At the scale of a trusted friend group staying connected to a small, converged relay set, there is no realistic scenario where content survives only on a relay none of them has ever touched, which removes the need for NIP-HR's full anti-amplification apparatus (per-requester budgets, transport tiers, `MAX_FULFILLERS` caps) — none of it defends against a threat that exists at this scale.

The adopted protocol is v3's two-phase discovery/fetch (cheap, uncapped discovery of which ids exist; capped, jittered fetch of the bytes) with real, automatic gap-detection (`DetectGaps`: dangling-reference scan plus per-author oldest-held-timestamp scan) — this follows directly from `pkg/rendezvous` being superseded by `pkg/v3/network` (ADR 0001), not a separate protocol choice.

Backfill is automatic for subscribed content (followed articles, threads, tags) and on-demand — with a visible "still loading, will notify" state — for cold browsing (an unopened profile, an unfamiliar thread). Wiki articles specifically require backfill to function at all, not merely benefit from it: see ADR 0016.
