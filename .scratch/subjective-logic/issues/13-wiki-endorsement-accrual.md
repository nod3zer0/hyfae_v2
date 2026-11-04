# 13: persist wiki endorsement accrual onto a trust axis

Type: task
Status: done

## Context

A design-review (2026-11-04) found wiki's `KindEndorsement` already carries
a bidirectional verdict — `EndorseRequest.Verdict` is `"endorse"`/`"debunk"`
(`wiki.go:1115-1117`), consumed by `resolveCurrent`'s evidence fusion
(`wiki.go:1361-1382`) exactly like community's check-vote discount pattern
(`community.go`'s `checkVoteEvidenceFor`). The premise that endorsement is
positive-only was wrong — the signal already exists.

The actual gap: that evidence is a fresh, in-memory, per-call tally scoped
to picking the current revision (`resolveCurrent`'s whole job) — it is
**never persisted** as a WoT self-rating on anyone. Community's
`applyCheckVote`/`adjustCheckTrust` (`community.go:477-537`) is the pattern
to mirror: every vote immediately writes persistent evidence onto the check
author's `fn:fact-checking` axis (r on agree, w on disagree), plus a
skill-practice credit back to the voter. Wiki has no analog — the only
place wiki writes any WoT self-rating from a reader action is
`handleAcceptVersion` (`wiki.go:1276-1304`), a wholly separate 1-5 manual
flow, untagged (no expertise axis) and not wired to endorse/debunk at all.

Note for implementers: community's own pattern does **not** have a "was
this vindicated later" feedback loop — it just accrues immediately per
vote cast. Do not build one for wiki either; it's not needed to achieve
parity with the pattern being ported, and was explicitly scoped out during
design review.

## Decision

Mechanical port, scoped narrowly:

- New dedicated expertise axis (do not reuse `community.go`'s
  `factCheckingAxis` — this codebase's convention is each module re-cuts
  its own axis/constants so ladders can drift independently, per
  `community.go`'s own documented rationale for not sharing moderation's
  flag constants). Suggested name: `wiki-editing` or `wiki-endorsing` —
  pick one and use it consistently in `wot.ExpertiseTags` calls.
- In `handleEndorse` (not `resolveCurrent`, which must stay a pure read —
  don't let a read path acquire a write side effect), on every endorse/
  debunk: write persistent evidence onto the revision author's new axis
  (r-evidence on endorse, w-evidence on debunk, mirroring
  `checkVoteEvidenceMass`'s shape with wiki's own named constant — do not
  reuse community's constant value by reference, re-cut it per convention
  even if it starts at the same number), plus a skill-practice credit back
  to the endorser (mirroring `checkVoteSkillMass`).
- Route the write through rating's live accrual seam when provisioned
  (`trustSharer`/`ApplyTaggedEvidence`, the same resolved-as-sibling pattern
  `community.go:132-176`'s `Provision` uses), falling back to a direct WoT
  store write when rating isn't provisioned — copy `adjustCheckTrust`'s
  shape exactly (`community.go:536-537`'s fallback).

## Out of scope

- Any "endorsement aged well/badly" vindication mechanism — not needed,
  per above.
- Any change to `handleAcceptVersion`'s separate manual-rating flow.
- Flood control on endorsement emission — covered by flood-control ticket
  01, not this one.

## Testing

Mirror `community_test.go`'s check-vote accrual tests: endorse moves the
revision author's new axis positive, debunk moves it negative, a vote from
a stranger (no prior WoT relationship) still accrues per this node's own
unit-weight rule (confirm whether wiki's weighting should mirror
`checkWeight`'s "0 for an unweighted stranger" rule or whether
`resolveCurrent`'s existing discount-by-viewer-opinion already covers this
case sufficiently — check before assuming identical shape is needed, since
`resolveCurrent`'s read-side discount and this ticket's write-side accrual
are different operations that don't have to share every rule).

## Comments

Implemented as a mechanical port, exactly per the Decision section.

**Axis chosen**: `wiki-editing` (global tag `fn:wiki-editing` via
`wot.ExpertiseTags`). Two new constants alongside it, deliberately kept
separate from the pre-existing `endorsementEvidenceMass` (which still only
feeds `resolveCurrent`'s read-side fusion tally): `wikiEditingEvidenceMass
= 1.0` (the accrual unit, community's `checkVoteEvidenceMass` shape) and
`wikiEditingSkillMass = 0.5` (the endorser's practice credit, community's
`checkVoteSkillMass` shape). Both start at the same numbers as community's
for no reason other than coincidence of starting point — they're
independently named so either axis can retune without touching the other.

**Where it's wired**: a new `applyEndorsementAccrual`/`adjustEditingTrust`
pair in `wiki.go`, called from `handleEndorse` (this node's own
endorse/debunk, full undiscounted unit mass — mirrors `checkVoteEvidenceFor`
called directly in community's `handleVote`). `resolveCurrent` itself is
untouched, confirmed by its own passing test suite (`TestWiki_ResolveCurrent*`,
11 tests, all still green).

**Stranger-endorser weighting — resolved, not left ambiguous**: the ticket's
open question conflated two different mechanisms. `checkWeight` (community's
TALLY-side weighting, used only to decide a check's visibility tier) has no
analog needed here since wiki has no comparable visibility-tier mechanism for
endorsements. The actual answer was community's *other* mechanism: the
`community-check-votes` **subscription's** discount pattern — own vote =
full mass, foreign vote = `wot.DiscountOpinion` scaled by this node's
opinion of the voter, and a stranger (`GetOpinion` returns `found=false`)
contributes **zero**, not partial or default evidence. Wiki's own
`wiki-endorsements` subscription handler now mirrors this exactly (it
previously only saved the row, no accrual at all for foreign endorsements —
an asymmetry worth noting: before this ticket, an author's wiki-editing
standing could only ever move from *this own node's* read of someone else's
endorsement when that someone else endorsed one's own writing directly
through `handleEndorse` on a DIFFERENT node and it got ingested here; the
port now makes that path do real work instead of silently storing a row).

**New tests** (`wiki_test.go`): `TestWiki_EndorseAccruesWikiEditingTrust`,
`TestWiki_DebunkAccruesWikiEditingTrustNegatively`,
`TestWiki_StrangerEndorsementAccruesNothing`, plus a `selfEvidence` test
helper (community_test.go's hardcoded-tag-string pattern, applied to
`"fn:wiki-editing"`).

**Verification**: `go build`/`go vet` clean on
`pkg/v3/modules/wiki`/`community`/`wot`/`rating` (a concurrent, unrelated
ticket's in-progress edit briefly broke `go build ./...` at the
`network/p2p/swarm` package during this work — confirmed unrelated to this
ticket's files and excluded from the build scope checked here). Full
`go test` on those four packages: all green, including every pre-existing
`TestWiki_ResolveCurrent*` and `TestWiki_Endorse*` test.

**No deviations from the Decision section.** Out-of-scope items (vindication
mechanism, `handleAcceptVersion`, flood control) untouched, as directed —
flood-control ticket 01 had already landed its own unrelated wiring into
this file before this ticket started (visible as `w.emission`/
`emissionAllowed` in the surrounding code); this ticket's diff is additive
to that, not a rework of it.
