# Recommendation independence from the social graph

Status: open
Filed: 2026-11-14.

Owner note, verbatim:

> Check how much recommendations depend on social graph (beyond just
> sharing relays).

## The question

How much of what a user sees is shaped by who they follow (the WoT
graph), versus by content signals independent of it? The answer is a
thesis claim, not just a metric: the pitch is "trust decides what you
see" — the honest counter-question is "how much is trust-shaped, and
how much is graph-independent (shared relays, recency, tag activity,
quality projection)?"

## Where the graph enters today (the inventory to measure)

1. **Feed composition**: BoD share, trust share, the agreement split,
   the stance model — all keyed on follow edges and WoT scores.
2. **Relay convergence**: the coverage set-cover over followed
   authors' outboxes — "you sit on your friends' relays" is itself
   graph-shaped delivery, not just ranking.
3. **Backfill and discovery**: discovery ring, widenThinLiteralTagFeed
   (tag activity + trusted 30002 signals), the people-in-tag ranking
   (WoT prior × activity).
4. **Moderation**: every tally discounts by the viewer's trust.
5. **What is NOT graph-shaped**: the quality projection's rater
   confidence, tag activity counts, recency, the traction ordering's
   raw signals — measurable independence.

## Measurement design (hyfsim, the existing personas)

- **Graph-ablation runs**: the same scripted world, run with the
  follow edges removed (or rewired) at t=0 for one persona, comparing
  feeds/relays/discovered-tags at fixed checkpoints against the
  un-ablated twin.
- **Decomposition of the feed rank**: for each surfaced post, tag the
  deciding input(s) — trust term, agreement pool, tag interest,
  recency, backfill-only — and report the share of impressions each
  input drove. A post reached *because a friend's relay carried it*
  is graph-shaped delivery even when the rank itself is neutral.
- **Per-surface separation**: feed order, relay set, backfill target
  set, people-in-tag ranking — each gets its own number; "depends on
  the graph" means something different in each.

## Grill topics

- The metric's denominator: impressions, unique posts, or sessions?
- Should the ablation also drop the trusted 30002 signals, or is
  that "sharing relays" (the owner's parenthetical — the graph beyond
  shared relays is the interesting part)?
