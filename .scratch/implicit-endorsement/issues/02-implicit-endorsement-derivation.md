# 02 - Implicit endorsement derivation

Status: resolved

Blocked by: 01

## Problem

Spec Q1/Q2/Q3/Q9/Q11(a): a plain kind:6 repost or a kind:7 "+" reaction
from a followed author is an implicit endorsement of the target post;
kind:7 "-" is implicit opposition. These must become derived rating rows
feeding per-tag trust, damped and capped, only for graph members.

## Work

Backend:
- Kind:7 ingestion: post module (or wherever kind:6 reposts land today -
  post module's reposts path) learns to parse kind:7 events: content "+"
  or "" = support, "-" = opposition, anything else ignored.
- Derive hook on the ingest path for kind:6/7 events whose author is in
  our graph (self excluded - our own reposts are already captured by our
  explicit world; decide from code whether self-derivation is a no-op
  because handleRepost already wrote the row we would derive).
- Derived row: rater = reposter, post = target (from e-tag; for kind:6
  also the embedded raw event), agreement = +1/-1 * implicit weight 0.5,
  quality = same magnitude (the endorsement is one bit; split between the
  axes as the wot engine expects - settle the exact split from the wot
  engine's use of agreement vs quality when implementing).
- Tag attribution: the target post's tags; when the target is not held,
  parse the embedded kind:1 raw from the kind:6 content. A derived signal
  with no resolvable target and no embedded raw is dropped.
- Damping and cap: implicit weight 0.5, per-tag implicit-derived trust
  cap 0.5, both in wot.Config.
- NIP-09 delete of the kind:6/7 event removes the derived row and
  triggers recompute (spec Q6).
- Idempotence: replayed kind:6/7 events (relay re-send) must not stack
  duplicate derived rows - key by (post, rater, source) or by source event
  id.

Frontend (Q11a visibility, first cut):
- Post cards show like/repost count chips styled distinctly from compass
  widgets.

## Acceptance

- E2E-ish test: followed author reposts a post; the reposter's wot
  per-tag trust moves in the direction of the target's tags; a "-"
  reaction moves it down; a NIP-09 delete reverts it.
- A reaction with emoji content changes nothing.
- apidocgen docs regenerated if any op surface changes.

## Post-review notes (code-review pass, 2026-09-26)

- Q3 gate now reads self + follows + wot_peers (was follows only); the
  pump's author-scoped sub still carries only followed authors'
  kind:6/7, so the peer leg fires only on signals arriving through the
  stranger-legitimate ratings sub path.
- recomputeAfterOwnRating is scoped to derived-row raters only: a
  compass co-rater's trust (aggregation-built) is never overwritten by
  the capped alignment formula. ListRatersOfPost filters source IN
  (repost, reaction).
- Stale-replay guard: an endorsement event older than the existing
  (post, rater) row is dropped, per Q6's created_at discipline — a
  kind:6 and later kind:7 from one endorser collide on the row key, so
  arrival order must not decide the winner.
- Open item (spec ambiguity, not fixed): alignment uses
  min(fraction, 0.5), so 50% agreement and 100% agreement both read
  0.5 — the useful range above half-agreement is flattened. Scaling
  (cap x fraction) would preserve discrimination; the spec's "capped"
  wording is satisfied by the current min(), and the existing test
  pins full agreement at exactly 0.5. Left for a user decision.
