# 06: Echo chamber lock-in from a homogeneous held corpus

Status: validated 2026-11-20 - scenario 5: the builder's pool quotas keep neutral and minority posts reachable under extreme same-camp rating; the composition measurement is the suite's assertion.

## Problem

The feed builder already prevents *ranking* from becoming an echo chamber,
but it does not guarantee *content diversity* when the held corpus itself is
homogeneous. If only one camp's posts are available, backfill from the
richest pool can still produce a same-camp wall.

This is the owner's echo-chamber-lock-in scenario.

## Current behavior

- `backend/pkg/v3/modules/post/feed_builder.go`:
  - `defaultBoDShare = 0.3` reserves feed space for unrated in-graph
    authors;
  - `interestBoostScale = 0.25` caps taste-based reordering;
  - `derivedAgreeSplitMin/Max = 0.25/0.75` prevents one side from
    monopolizing the agree/disagree split;
  - `authorSpreadSlots = 3` prevents one author from monopolizing slots;
  - backfill explicitly fills shortfalls from the richest pool, which is
    desirable for completeness but can mask diversity loss.

## Expected outcome

When diverse posts exist in the held corpus:

- the feed still includes:
  - unrated in-graph authors at roughly the BoD share;
  - at least one disagreeing or neutral post when available;
  - unknown-author posts at a nonzero rate;
- interest boosts reorder within a pool but do not change pool
  composition;
- no single author occupies more than `authorSpreadSlots` consecutive
  positions;
- the agree/disagree split stays within the builder's 0.25–0.75 bounds
  when the pool can satisfy them.

When diverse posts do **not** exist, the feed should not silently pretend
diversity; it should either backfill honestly or report a diversity-starved
state.

## Design questions

- Should a cross-camp exposure quota be added to the pool composition?
- Should the discovery ring inject unknown-author posts when the feed is
  diversity-starved?
- Should backfill from the richest pool be reduced when it would
  eliminate a minority camp's visibility?
- Should the feed expose a diversity metric rather than trying to
  guarantee one?

## Acceptance

Scenario 5 in
`.scratch/network-resilience/issues/01-adversarial-network-scenario-suite.md`
must pass:

- extreme tag weights do not remove disagreeing posts from the pool;
- a homogeneous held corpus is reported honestly;
- a diverse held corpus produces a mixed feed.
