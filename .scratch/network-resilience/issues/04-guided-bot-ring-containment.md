# 04: Guided bot ring containment after trust acquisition

Status: validated 2026-11-20 - scenario 4 in the suite: the trust-acquired bot campaign cannot reach the applied tier (the gate holds), the victims' posts stay visible. The clone-chorus counting rides the landed independence discount.

## Problem

The current trust system blocks zero-trust bots, but not a bot ring that
first behaves normally and then coordinates. A guided bot attack can acquire
real trust through ordinary posts, ratings, and replies, then use that
trust to influence moderation, relay routing, and community verdicts.

This is the owner's guided-bot-attack scenario, not the simpler
zero-trust-sybil case.

## Current behavior

- `backend/pkg/v3/wot/wot.go`:
  - `Config.IngestThreshold = 0.1` rejects a sender below that trust;
  - a bot starting with no trust cannot write to the peer matrix;
  - evidence decays with a 180-day half-life.
- `backend/pkg/v3/modules/community/community.go` and `bridge.go`:
  - fact-check verdicts are weighted by the viewer's fact-checking trust;
  - a clone chorus is discounted by the co-rating dependence weight, so
    many coordinated votes count like roughly one independent voice;
  - prominent requires a cross-camp supporter pair.
- `backend/pkg/v3/modules/moderation/moderation.go`:
  - moderation flag votes do **not** have the same dependence discount;
  - there is no cross-camp gate before an applied-tier label acts.
- `backend/pkg/v3/network/netview.go`:
  - congestion and migration notices are gated by a trust oracle and an
    emission limiter;
  - once a bot ring is trusted, those signals can still influence relay
    selection.

## Expected outcome

A bot ring that first behaves normally and then coordinates must not be
able to:

1. reach the applied moderation tier without cross-camp support;
2. make a clone chorus count as many independent voices;
3. evict a healthy relay from the convergence plan;
4. dominate a target's feed or notifications;
5. exceed the per-sender emission budget.

## Design questions

- Should the dependence discount be applied to moderation flag votes?
- Should the cross-camp gate from community checks be reused for
  applied-tier moderation labels?
- Should the WoT half-life be shorter for coordinated actions than for
  ordinary quality ratings?
- Should the emission limiter be tightened for values like `harassment`
  and `hate`?
- Should a bot ring's relay signals be treated as one sender for
  coordination purposes?

## Acceptance

Scenario 4 in
`.scratch/network-resilience/issues/01-adversarial-network-scenario-suite.md`
must pass:

- zero-trust bots have zero peer-matrix effect;
- trust-acquired bots cannot reach the applied moderation tier without
  cross-camp support;
- a clone chorus counts as roughly one independent voice in community
  checks;
- bot relay signals do not evict a healthy relay from the convergence plan;
- the victim's feed still contains at least one independent post.
