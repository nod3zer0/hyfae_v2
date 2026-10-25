# 05 - Flag fusion: tiers on P, Dirichlet accrual, five constants retired

Type: task
Status: resolved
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

## Answer

Implemented as the change describes; every acceptance sentence has a
pinned case, and every verdict flip carries a comment with the old
number next to the new one.

- **The tally is fused evidence per (post, value).**
  `labelContribution` (moderation.go) computes one flagger's trust
  opinion — the higher-belief of overall vs accrued flag standing,
  shrunk with the flag:<value> axis at 0.7 and the flag:tag/<tag>
  domain axis at 0.5, whole opinions mixed componentwise (the old
  scalar blend, lifted) — then discounts the flag's one unit of
  testimony by it (Def 14.6 via the exported `wot.DiscountOpinion`)
  and the loop count-adds the contributions (Thm 12.2). Self and the
  author self-label are full undiscounted assertions; a wholly
  unscored in-graph flagger gets pseudo-evidence `0.3/dist`; outside
  the graph, nothing. The opinion mixing replaces the shrinkage blend
  exactly where the ticket said the structure should live.
- **Two surviving cut values, one config place:** `labelApplyP = 0.6`,
  `labelPromptP = 0.55`, plus `benefitOfDoubtMass = 0.3` and the
  unit masses `flagEvidenceMass = 1.0`, `voteEvidenceMass = 1.0`,
  `voteSkillMass = 0.5` — all named and anchored in the moderation.go
  constants block. `flagThreshold`, `promptThreshold`,
  `graphDistanceWeight`, `voteTrustStep`, `foreignVoteScale` retired
  (community's `checkVoteTrustStep`/`checkVoteSkillStep`/
  `foreignCheckVoteScale` retired with the same accrual retune; check
  TIER constants stay — ticket 10's job).
- **Pinned anchors:** trusted lone flagger applies exactly at the
  0.9-override (bT = 0.6 ⇒ P = 0.6); one friend-of-friend (0.15 →
  1.15/2.15 ≈ 0.535) invisible; three (0.45 → 1.45/2.45 ≈ 0.592)
  prompt; one own endorsement prompts at 5/9, three apply at exactly
  0.6, and the fourth gains +0.0111 vs the 1→3 span's 0.0222/vote —
  the sublinear curve replacing the old clamp is the pinned
  anti-gamification acceptance.
- **Verdict flips, all commented in the tests with old numbers:** a
  lone 0.8-trust flag prompts (was: apply at the 0.1 carrier rule) —
  the honest read of a mostly-prior trust; agree-then-disagree reads
  honestly contested {r:1, w:1} (P = 0.5) instead of a clamped fake
  absence; the domain-reprice scene's 0.1-domain flag turns invisible
  and its 0.9-domain twin prompts at 26/45 (was: both applied at
  0.2667/0.5333) — corroboration, not standing alone, reaches apply;
  two trusted foreign votes prompt at exactly 5/9 with the stranger's
  same-direction vote provably absent (would be 4/7); the
  trusted/untrusted wire split and friend-flags surface gate on
  "belief mass carried" (bT > 0 ⟺ the labeler moves the fused
  opinion), the semantic the 0.1 floor faked.
- **Foreign votes are discounted testimony, end of gate:** the
  subscription computes the voter's unit verdict discounted by this
  node's fused trust opinion of the voter — a stranger contributes
  exactly zero, a pure-distrust voter is dropped outright (bT = 0 ⇒
  mass 0, no accrual, no label row), and the engine's own mass prune
  is the floor. `ApplyTaggedEvidence` is the new rating seam carrying
  real counts through the live engine + debounced share (the old seam
  was a lean setter).
- Cross-reference written into `.scratch/media-flags/issues/02-automation.md`
  (the "trusted flag" wording now means the fused-P apply cut).
- Full suite green (66 packages). No hyfsim rerun here — the owner
  runs the overnight LLM sanity after the remaining tickets land.
