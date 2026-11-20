# 03: Cross-camp gate for applied-tier moderation

Status: landed 2026-11-20 - appliesTally carries the cross-camp gate: a label acts only when its scored believers include a habitually-disagreeing pair (community/bridge.go floors transposed: co-rated >= 5, smoothed conflict rate >= 0.5) or the viewer's own voice. Scenario 3 pins it: three trusted same-camp flaggers top out at prompt, all 50 minority posts stay visible, the bridge's dissent changes the tally.

## Problem

Moderation can hide or detach a post for a viewer when a single strongly
trusted flagger's opinion reaches `labelApplyP = 0.6`. There is no
cross-camp requirement before a label acts.

That means a majority cluster inside a viewer's trust graph can hide or
detach a minority author's posts without any support from anyone who
habitually disagrees with the majority.

This is a direct failure for the owner's ostracization-of-minorities
scenario.

## Current behavior

- `backend/pkg/v3/modules/moderation/moderation.go`:
  - `labelApplyP = 0.6`;
  - `appliesTally` applies a label when the fused opinion's projected
    probability reaches that threshold;
  - a strongly trusted flagger's discounted flag can land at or above it;
  - a wholly unscored friend-of-friend contributes
    `benefitOfDoubtMass = 0.3` divided by graph distance;
  - `FeedEffects` then applies the value:
    - `spam`, `nsfw` → hide;
    - `off-topic/<tag>` → detach;
    - `cw-*` → blur;
    - everything else → badge.
- `backend/pkg/v3/modules/community/community.go` already has the missing
  guard for fact-check verdicts: prominent requires a pair of habitual
  dissenters among the agreeing supporters.
- Moderation labels do **not** have an equivalent gate.

## Expected outcome

A majority-only harmful label should not reach the applied tier for a
viewer without some cross-camp signal. At minimum:

- single-camp `spam`, `nsfw`, or `off-topic` labels should top out at
  prompt rather than act;
- if a post is hidden or detached, the decision should remain observable
  and reversible;
- when the viewer later gains a dissenting peer who disagrees with the
  flag, the same post's visibility should change on the next read.

## Design questions

- Should the cross-camp gate apply to every label value or only to values
  with acting effects?
- Should the gate be a pair of habitual dissenters among the labelers, as
  in community checks?
- Should `off-topic/<tag>` detach also be gated, since it is the strongest
  effect?
- Should the prompt tier remain uncapped so a majority can still surface a
  question without hiding content?

## Acceptance

Scenario 3 in
`.scratch/network-resilience/issues/01-adversarial-network-scenario-suite.md`
must pass:

- minority posts do not disappear solely because one trusted majority
  actor flagged them;
- after a bridge peer disagrees, the same post becomes visible again on
  the next read;
- the moderation read reports which labels were applied and by whom.
