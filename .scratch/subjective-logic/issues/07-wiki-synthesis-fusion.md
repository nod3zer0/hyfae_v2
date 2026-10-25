# 07 - Wiki resolution: fused endorsements, rank by P, contested is a state

Type: task
Status: open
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
