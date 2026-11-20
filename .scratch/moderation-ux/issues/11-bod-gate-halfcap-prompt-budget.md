# 11: BoD believer gate + half-cap + per-flagger prompt budget (H3)

Type: task
Status: landed
Design: grilling 2026-11-18 round 1, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) H3.

## Problem

`benefitOfDoubtMass = 0.3` ÷ graph distance fires whenever the flagger has
no trust evidence anywhere, with no ceiling on its share of a row. Seven
distance-2 accounts flagging one post: R = 1.05 → P ≈ 0.67 → applied hide
for that viewer with zero earned standing anywhere in the ring. One
distance-1 unscored account prompts alone (0.565 ≥ `labelPromptP`) — and
with belief-only tallies (ticket 10's predecessor state) such prompt rows
never decay away on their own. Flood-control caps emission volume, not the
viewer's decision load: each prompt is an interactive row competing for
attention.

## Settled design

- **Believer gate**: the apply tier requires at least one scored-belief
  carrier — BoD mass alone can never reach `labelApplyP`, whatever the
  ring's size. BoD can still reach the prompt tier alone (cold-start
  responsiveness preserved: one direct follow's flag still prompts).
- **Half-cap**: BoD mass may not exceed half the row's total evidence;
  beyond that further unscored carriers add nothing (scored evidence
  always counts fully).
- **Per-flagger prompt budget**: 3 prompt rows surfaced per flagger;
  overflow aggregates into ONE summary row ("K more low-trust flags from
  X") linking to the flagger detail (ticket 06's screen). Budget constant
  re-cut, not shared.

## Changes

- `tallyLabelsWith`: per-row BoD mass tracking (separate accumulator from
  scored evidence) + the believer check feeding `appliesTally`.
- Prompt-surface assembly (wire read + any feed prompt rendering): the
  per-flagger cap and the aggregate row.

## Edge cases to pin

- One scored believer + unlimited BoD: apply reachable (the gate is about
  BoD-only rows, not BoD generally).
- Scored DISTRUST carrier (bT = 0 after evidence): does not satisfy the
  believer gate — "scored" means belief mass present, `carriesBelief`.
- Self labels and author self-labels bypass the gate entirely (not
  evidence, the self-label rule).
- The aggregate row must not itself become an infinite regress (one level
  only); it counts, not renders, the overflow flags.
- Interaction with ticket 09's W mass: BoD's half-cap is a share of
  belief-side evidence; W-side rows have no BoD at all (BoD is R-only).

## Verification

- 7 fresh distance-2 accounts cannot apply a label on a zero-evidence
  viewer; adding one scored believer changes the arithmetic; the half-cap
  binds before the believer gate in a large ring.
- Prompt budget: 5 prompt-tier flags from one flagger surface 3 rows + 1
  aggregate; two flaggers each keep their own budget.
- Existing BoD anchor tests updated for the cap; adversarial scenario
  added to the network-resilience suite (ticket 01) baselines.

Status: landed - the BoD cap and the prompt budget are in the moderation module (tickets 11 of the 09-16 batch, 2026-11-19); the prompt-budget frontend rides ticket 11 of the same batch (PromptFlagBudget).
