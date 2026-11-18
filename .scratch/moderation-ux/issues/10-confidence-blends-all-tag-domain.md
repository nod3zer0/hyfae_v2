# 10: Confidence-weighted blends + all-tag domain leg (H2 + M6)

Type: task

Status: implemented (backend: `composedFlaggingOpinion` rewritten as the
normalized confidence mixture c = 1−u over general/value/domain legs —
fixed 0.7 shrink and `domainBlendWeight` retired; domain legs read ALL the
post's tags via `postTags` (`postPrimaryTag` deleted), off-topic/<tag>
values price the flagged tag itself; exclusion gate widened to
`excludedForAny` over the tag set; vote domain accrual and voter alignment
write one axis per carried tag; tests: thin-axis immunity pin, all-tag +
off-topic pricing pin, `DomainAxisIsolatesJudgment` redesigned for
single-tag isolation + multi-tag stacking, `DomainStandingRepricesTheSameFlagger`
re-pinned with the derived mixture arithmetic; suite green)
Design: grilling 2026-11-18 rounds 1–2, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) H2, M6.

## Problem

`labelContribution`'s axis legs blend with fixed weights regardless of how
much evidence each axis carries: the value shrink is 0.3/0.7, the domain
blend `domainBlendWeight = 0.5`. A domain opinion built from ONE disagree
vote (⟨b 0, d 1/3, u 1/3⟩) swings a strong flagger's weight as much as one
built from thirty: overall ⟨b .7, 0, .3⟩ → lone-flag contribution P ≈ 0.617
(applies); blend in one thin domain disagree → P ≈ 0.570 (drops the apply
tier); two thin domain disagrees ≈ 0.559 — a strong flagger effectively
neutralized by two cheap votes. Symmetrically, one thin agree inflates a
weak flagger.

Separately, the domain leg reads `postPrimaryTag` = `n.Tags[0]`: the
author's tag ordering decides which domain prices the flagger; multi-tag
posts ignore the rest; untagged posts skip the leg entirely.

## Settled design

- Both legs (value shrink, domain blend) are confidence-weighted: each
  present leg's blend weight scales with c = 1−u (the ticket-15 fusion
  weight, re-cut for moderation — new constants, never shared by
  reference). Absent legs stay whole (unchanged behavior).
- The domain leg blends across ALL the post's tags — each tag axis's
  opinion c-weighted, not just the first hashtag.
- `off-topic/<tag>` values price the flagged tag (it is in the value) as
  the domain leg's source, regardless of the post's tag list.
- Untagged, non-off-topic posts keep the quiet leg (no guessing).

## Changes

- `labelContribution`: c-weighted mixture over {overall/flag max, value
  leg, per-tag legs}; `postPrimaryTag` replaced by a tag-set read for the
  general leg + the off-topic value's tag.
- Constants: shrink/blend weights re-cut; anchors documented.

## Edge cases to pin

- The `labelPromptP`/`labelApplyP` anchors from the ticket-05 comment must
  survive: one strongly trusted flagger still lands on the apply cut; BoD
  fixtures keep their prompt positions (BoD has no axis legs — untouched
  here, capped in ticket 11).
- A flagger with a thick domain opinion and thin overall opinion: the
  thick leg dominates as its confidence grows (the whole point).
- Re-cutting must not double-weight: one vote still writes overall+value+
  domain axes, but each leg's blend weight now reflects its evidence
  thickness (H2's inflation/dampening both bounded).

## Verification

- Thin-vs-thick test: N thin disagree votes move the weight less than the
  same disagreement with thick evidence.
- Multi-tag post: the flagger's standing in the second tag participates;
  untagged post: legs quiet.
- off-topic/<golang> flag on a post whose Tags[0] is not golang: the
  golang axis prices the domain leg.
- Existing domain-axis tests (`TestModeration_DomainStandingRepricesTheSameFlagger`,
  `_DomainAxisIsolatesJudgment`) extended for the c-weighted shape.
