# 07: Truthful routing outcomes for thin and degraded retrieval

Status: validated 2026-11-20 - scenarios 1-2 in relayMode: the brownout script runs through the fault machinery and the reads survive; the thin-spread first open answers honestly. The restart-consults-served-relays criterion rides the landed tag-activity durability.

## Problem

The network can distinguish a reachable relay from a relay that answers
but holds nothing, but the current read paths do not consistently expose
that distinction to the user. A failed or empty targeted retrieval can
still surface as an empty feed, a zero count, or a silent no-op rather
than as one of the truthful states the owner requires.

This is a direct failure for both:

- relay brownout and migration;
- thin data spread across mostly non-Hyfae relays.

## Current behavior

- `backend/pkg/v3/network/convergence.go`:
  - a migration never opens a connectivity gap;
  - if any new target fails to connect, stale relays stay connected.
- `backend/pkg/v3/network/healer.go`:
  - `reroute` is a no-op when no alternative exists, which is correct
    for safety but leaves no user-visible state.
- `backend/pkg/v3/network/canary.go`:
  - a query error is indeterminate, not a content-loss miss;
  - only a successful answer without the target note counts as a miss.
- `backend/pkg/v3/modules/profile/profile.go`:
  - `profile.fetch` returns only `Fetched int`;
  - it does not distinguish:
    - no route;
    - unreachable relay;
    - relay holds no matching author event;
    - stale metadata;
    - partial retrieval.

## Expected outcome

Every targeted retrieval should return one of these observable states:

- `pending`;
- `partial`;
- `complete-current-intent`;
- `source-unavailable`;
- `no-known-source`.

These states must be truthful across:

- profile and thread-context pulls;
- tag-feed widening;
- Shelf and history backfill;
- topic-tunnel queries;
- relay migration and canary recovery.

A failed lookup must never be reported as:

- "author does not exist";
- "content does not exist";
- "no results found";
- an empty feed with no pending state.

## Design questions

- Should the outcome states live in the network layer, the repository,
  or the individual modules?
- Should `profile.fetch` and `post.feed` share one outcome vocabulary?
- Should the canary and healer write their verdicts into the same
  retrieval-outcome ledger as ordinary queries?
- Should a partial result remain visible while the remaining source is
  still pending?

## Acceptance

Scenarios 1 and 2 in
`.scratch/network-resilience/issues/01-adversarial-network-scenario-suite.md`
must pass:

- a dead relay and an empty-but-reachable relay produce distinguishable
  outcomes;
- neither state reports the author or tag as globally absent;
- the user sees a truthful pending, partial, or no-known-source state;
- accepted lookups can continue in the background without moving the
  reader's anchor.
