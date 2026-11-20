# 15: Independence discount on tallies (M2)

Type: task
Status: landed
Design: grilling 2026-11-18 rounds 1–2, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) M2.
Resolved concern: owner's fast-response worry — "even one trusted flagger
should be able to apply" — is untouched: the discount is not a vote
threshold. A single carrier has no co-flaggers to discount against, and
pairs with under 5 shared flags keep weight 1. Only correlated rings shrink.

## Problem

Tallies fuse flagger evidence with no independence discount: a ring that
always flags together counts ~linearly. The machinery exists —
`CoRatedStats` → `independenceWeight` (smoothed `(c+1)/(n+2)`), used for
friend testimony and check votes (subjective-logic/dependence-and-rank.md)
— but label tallies don't use it. This is also the structural version of
the camp-diversity concern (Low: display hint only, no structural gate
beyond this).

## Settled design

- Pairwise co-flag discount inside the row fusion, the same shape as
  `discountedSum`: labelers are fused in weight order; each subsequent
  flagger's contribution is attenuated by the minimum independence weight
  against any already-counted labeler on that row.
- Co-flag statistic over label history: n = posts both labelers flagged,
  c = co-flagged posts where their values conflict. Below 5 shared flags:
  weight 1 (no attenuation, not a claim of verified independence).
- Source: local `post_labels` co-occurrence (plus `flag_votes` conflict
  history where available) — no new ingestion, read-time computation.
- Applies to post labels; person and media labels have no per-row
  multi-carrier tallies today — out of scope until they do.

## Changes

- `tallyLabelsWith`: order row contributors by weight, apply the pairwise
  attenuation with a bounded pair-computation budget per read (the row's
  flag count is small; the co-flag lookup is the cost — batch per page
  like ticket 16's seam, or cache per (labeler, labeler) with TTL).

## Edge cases to pin

- The lone-trusted-flagger fast path: contribution unchanged (regression
  pinned explicitly — this is the owner's ruling).
- Thin-history pairs (n < 5): weight 1, unaffected.
- Two flaggers who ALWAYS flag together with identical values: the second
  counts materially less; three ring members sublinear.
- Disagreement-heavy pairs (high `dis`): weight near 1 — the most
  independent case, mirroring the rating statistic.
- Trust-weight order ties: pubkey order break, the `discountedSum`
  convention.

## Verification

- Ring test: N identical-ring flags with high co-flag correlation fuse to
  materially less than N independent flaggers; thin-history pairs
  unaffected; single trusted flagger applies unchanged (the regression).
- Read-cost: a 20-flag row on a large label history stays bounded
  (measure before/after).
- hyfsim adversarial rerun: the coordinated-flagging scenario (network
  resilience suite, ticket 01 baselines) shows sublinear ring reach.

Status: landed - independence.go + the tally fusion (tickets 09-16 batch, 2026-11-19).
