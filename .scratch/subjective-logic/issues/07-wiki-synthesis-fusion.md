# 07 - Wiki resolution: fused endorsements, rank by P, contested is a state

Type: task
Status: resolved
Blocked by: 02, 03

## Correction first

The audit pointed at `pkg/wiki/synthesis.go` with a
mean-plus-clamped-bonus score. **That file does not exist** — the
real mechanism is `wiki.handleResolveCurrent`
(`backend/pkg/v3/modules/wiki/wiki.go`, ~1290-1370), ADR 0034's
three-basis ladder: "trusted-endorsement" (newest revision with **at
least one** endorser ≥ `trustEndorseFloor` 0.5), "global-endorsement"
(**raw net count**, most wins), "newest". Verify against the code
before restating any of this in the thesis (ticket 12 inherits the
correction).

The SL-shaped defects are real even though the anchor was wrong:
the trusted-endorsement rule is an existential — one barely-over-
floor endorser outranks four deeply-trusted ones and endorser
*strength* is invisible; the global fallback is a raw sum, the exact
form that treats fifty strangers' clicks as fifty times the word of
someone you trust; and endorse-vs-debunk conflict is flattened to a
net — two trusted debunks cancel four trusted endorses as "net 2",
where the honest state is *contested*.

## The change

Per revision, fuse: each endorsement is evidence (endorse → belief
mass, debunk → disbelief mass) discounted by the reader's trust
opinion of the endorser (03's ⊗, and from ticket 09 on, the `dis()`
dependence discount across mutually-redundant endorsers); fuse in
evidence space; **rank revisions by P**. Resolution:

- P above the applied bar → honor, basis stays
  "trusted-endorsement" (the kind:8822 resolution event's basis
  vocabulary grows; the event itself is unchanged in shape).
- Top two revisions within each other's u → **basis "contested"**:
  both candidate revisions surface to the reader ("the sources you
  trust disagree between these two revisions") — conflict is a
  representable state, the same principle as the friends-split
  badge (map.md decision 8/12).
- Everything u-high (no meaningful endorsements) → "newest"
  fallback, which is today's no-opinion rule kept with its reason
  stated ("something must render").

The `trustEndorseFloor` 0.5 existential dies with this ticket — the
discount does its job continuously.

## Acceptance

- Hand-computed cases pinned: one floor-passing endorser no longer
  silently outranks four strong-trust endorsers of another revision;
  40 stranger endorsements cannot outweigh 2 trusted ones (the
  audit's artifact, now a regression test); net-zero
  endorse-vs-debunk among trusted readers resolves "contested", not
  a coin flip by recency.
- `ResolveCurrentResponse.Basis` gains "contested"; every caller and
  the kind:8822 consumers handle it (fact-checks 09's frontend
  surfaces get the article-level "contested" chip — file the
  frontend follow-on in `.scratch/fact-checks` or this effort,
  whichever lands first).
- Existing ADR 0034 tests: intents preserved per decision 6's flip
  discipline; `resolveCurrent` still the module-offered default
  ADR 0016 leaves to callers.

## Answer

Implemented as the change describes; the correction carried (the
anchor was and is `handleResolveCurrent`'s ADR-0034 ladder — the
thesis inherits it). Every endorsement is now one unit of testimony —
endorse → belief mass, debunk → disbelief mass, at
`endorsementEvidenceMass` 1.0 (ticket 05's `flagEvidenceMass` size) —
discounted by the viewer's overall trust opinion of the endorser via
`wot.DiscountOpinion` (Def 14.6 as ticket 03 exported it; the
viewer's own word a full assertion; an endorser the viewer has no
opinion on contributes exactly nothing — no benefit-of-the-doubt
here, which is what makes "fifty strangers' clicks" weigh zero at ANY
count). Revisions fuse by count addition (Thm 12.2) and rank by P;
`trustEndorseFloor` and every raw net count are gone;
`resolveApplyP` 0.6 (moderation's `labelApplyP` cut, independently
named) is the honor bar. Basis vocabulary: "trusted-endorsement" |
"contested" | "newest"; the response gains `ContestedWith`; the
kind:8822 event is unchanged in shape (basis flip alone re-publishes
nothing — the event carries a revision, not a basis).

Three resolution decisions the ticket left open, owned here and
pinned by tests:

- **Contested means CONFLICT, not thinness.** The "top two within
  each other's u" rule fires only when both candidates carry real
  belief mass (r > 0) — otherwise a strong endorsement next to an
  untouched revision would always read "contested" (the base-rate
  runner-up's u = 1 swallows every gap). A lone weak endorsement
  below the bar with no opposing mass falls to "newest", not
  "contested": weak support is not a disagreement.
- **Single-revision endorse-vs-debunk conflict** (the audit's
  "net 2" defect) resolves "contested" when the fused opinion has
  real mass on both horns and its interval still spans the base rate;
  the second surface is the runner-up's evidence or, failing that,
  the revision the no-opinion fallback would render.
- **The old newest-branch content survives for trusted debunks
  only**: the fallback skips net-debunked revisions in mass space
  (w > r), so a trusted debunk still demotes the newest while an
  older untouched one exists — and a stranger's debunk demotes
  nothing, the count-based demotion having died with the raw nets.

Pinned flips (all with old verdicts in the test comments): the
no-trust viewer's pick is basis "newest" now (was "global-endorsement"
on a recency tie-break); a self endorsement outranks a
stranger-boosted rival 2-vs-1 and the 0.2-trusted counter-endorsement
surfaces as the contest (was: raw net 2-vs-1 silently chose it); a
stranger's debunk moves nothing (was: demoted the newest on raw
net). New acceptance cases: the weak-vs-strong ranking
({r:2} → P = 0.75 vs {r:0.25} → 5/9, contested with the strong side
on top), strangers-never-outweigh at any N ({r:1} → 2/3 honored),
net-zero endorse/debunk → contested ({r:1, w:1} → 0.5 ± 0.5, the
untouched fallback revision surfaced alongside).

Follow-ons: API docs regenerated (`ContestedWith` on the wire);
`wiki_providers.dart`'s basis doc comment updated; the article-level
"contested" chip is filed as `.scratch/fact-checks/issues/10-contested-basis-chip.md`
(frontend captions fall through to null today — safe, but
invisibility is the pre-ticket behavior this ticket exists to kill,
so the chip is the follow-on's whole point).
