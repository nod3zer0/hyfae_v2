# 05 - Flag fusion: tiers on P, Dirichlet accrual, five constants retired

Type: task
Status: open
Blocked by: 02, 03

## The change

Moderation today is the densest clump of hand-tuned constants
(`moderation.go:115-172`): `flagThreshold` 0.1 (one trusted flag
applies a label outright), `promptThreshold` 0.03 (middle tier),
`graphDistanceWeight` 0.03 (benefit of the doubt per graph distance),
`voteTrustStep` 0.2 (linear accrual, clamped to [0,1]),
`foreignVoteScale` (half-to-full step by voter trust), plus
`voteSkillStep`/`domainBlendWeight` on the blend side. Each encodes,
by hand, one thing fused opinions express structurally (map.md
decisions 1, 6).

New shape: a flag from X on (post, value) is **negative-side
evidence** that the post carries that value — discounted by the
reader's trust opinion of X (03's machinery) and fused across
flaggers into an opinion per (post, value); the label tiers gate on
**P vs two thresholds**: apply/hide high, interactive prompt mid,
invisible below. Five knobs become two cut values.

Per-constant disposition:

- **graphDistanceWeight** → benefit-of-the-doubt becomes
  *pseudo-evidence*: an unscored flagger inside the follow graph
  contributes a small fixed evidence mass (r, w seeded ∝ 1/distance,
  same value family as ticket 01's E). The documented anchors —
  one direct follow's flag prompts, one friend-of-friend's stays
  invisible, three friend-of-friends prompt — are **intent fixtures
  that must survive**; find the mass that preserves them.
- **voteTrustStep / voteSkillStep** → accrual becomes evidence: an
  agree vote on a flagger's flag adds positive evidence to their
  `flag:<value>` axis, a disagree vote negative evidence (same for
  the voter's skill axis). The score is the derived P — asymptotic
  saturation comes for free, replacing "five agrees hit 1.0 and the
  clamp holds it." Diminishing marginal value per vote is the
  anti-gamification behavior the old clamp faked; state it that way
  in the doc comment.
- **foreignVoteScale** → subsumed by discounting: a foreign vote is
  itself evidence discounted by trust in the voter, which is
  *exactly* what the function hand-rolled. Retire; keep its
  gate ("voter below floor is discarded") if the floor survives as
  a u/trust threshold per ticket 02's Known()-becomes-u rule.
- **flagThreshold / promptThreshold** → the surviving two, retuned
  against the intent fixtures below, now read as "confidently
  carries the value" (P ≥ applied) vs "plausibly" (P ≥ prompt).

## Retune discipline (decision 6 — no back-solve, no free-for-all)

Pick values that mean something in the new model, then run every
fixture: **each verdict flip gets a one-line justification in the
commit/ticket; the scenario *intents* (the comments naming what
should happen — "one direct follow prompts", "stranger consensus
never outranks own reading") must pass; silent expectation edits are
reverted.**

## Acceptance

- Full suite green under the two thresholds.
- Intent fixtures pass with named values for the two thresholds +
  the pseudo-evidence mass (all in one config place, justified in
  comments by pointer to ticket 01).
- Hand-computed cases pinned: trusted lone flagger applies; three
  friend-of-friend flags prompt; one does not; four agreeing
  flaggers move the flagger's trust *less than linearly* (the
  Dirichlet curve, vs the old 0.2·n).
- Cross-reference written into `.scratch/media-flags` ticket 02's
  body where it references flag thresholds — it builds on the P
  cut values, not the old constants.
