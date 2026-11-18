# 09: Tally counter-evidence + vote semantics (H1 + M4 + M7)

Type: task

Status: implemented (backend: symmetric vote-to-row mass via `voteRowEvidence`
+ the per-post vote join in `tallyLabelsWith`, `AppliedLabel.DisagreeCount`
wire field, agree label-write removed, act-count self-write removed on both
vote paths, self-vote guard, exclusion gates vote accrual + row evidence +
dispute count, implicit alignment branch in `scoreVoterAlignment` at
`implicitVoterAlignmentMass`; new repository read `ListFlagVotesForPost`
(sqlc regenerated); frontend: `AppliedLabelView.disagreeCount` +
dispute-aware prompt copy en/cs; tests: five new behavior tests + the
in-package vote ≡ flag unit pin; suite green under `-tags sqlite_fts5`)
Design: grilling 2026-11-18 rounds 1–3, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) H1, M4, M7.

## Problem

The label opinion is belief-only: `labelContribution` returns R-only
evidence on every branch, so a (post, value) row's P is floored at the 0.5
prior and nothing can un-apply a verdict except the flagger's standing
collapsing — which wrongly reprices all their flags, not the contested one.
One unscored direct-follow flag (R = 0.3, P ≈ 0.565) pins a post in the
prompt tier permanently. Separately, an agree vote writes the voter's own
full-strength label row (ticket-02's "applies for the voter" — ruled a
misinterpretation; the owner meant UI semantics), and `applyVote`'s
self-branch accrues positive-only act-count skill about the voter
themselves, which has no Jøsang grounding now that the community/wiki
precedents are retired.

## Settled design

**Symmetric vote-to-row mass (H1):**
- Disagree vote → `Discount(voterTrust, wot.Evidence{W: voteUnit})` added
  to the (post, value) row; rows become two-sided opinions; un-apply
  directly reachable. `flag_votes` already persists every vote
  (subjective-logic ticket 14) — no new ingestion.
- Foreign agree vote → `Discount(voterTrust, {R: voteUnit})` on the row.
- Own vote → full undiscounted unit, either direction.
- **Vote ≡ flag in row mass at every trust level** (owner clarification:
  "if our trusted flagger votes on some flag it should be as if they
  themselves casted it" — confirmed **proportional**, no step to full unit
  at partial trust; a fully-trusted voter's vote already lands at R = 1.0,
  numerically the own-vote unit).
- The agree label-row write is REMOVED from `applyVote`; a vote is an
  unpersisted assertion, a flag a persisted one.

**Self-attested skill deletion (M7):**
- Delete the `evt.PubKey == m.self` skill accrual from `applyVote`
  (voteSkillMass self-write on the three axes).
- Voter standing accrues from ticket-14 alignment scoring, **extended**:
  voters are also scored against tag-trust comparisons before the viewer
  casts their own vote — deliberately reverses ticket 14's
  no-implicit-verdicts ruling. Accepted tradeoff on the record: implicit
  scoring manufactures echo-chamber reinforcement (aligned votes raise
  standing, standing strengthens the lean). Mitigations: implicit
  alignment accrues at reduced mass (re-cut constant, not shared), and the
  network-resilience echo-chamber scenarios (ticket 06) must cover it.

**Gate interactions:**
- Exclusion gates votes too: an excluded flagger's agree/disagree
  contributes zero to rows and accrual (their moderation voice stops,
  votes included; inbox voting stays live as conversation).
- Retraction interplay (ticket 13): a retracted flag's R mass leaves the
  row; votes cast on it persist as facts, discounted by voter trust at
  read.

## Changes

- `labelContribution` / `tallyLabelsWith`: row evidence gains a W leg fed
  from `ListFlagVotes` (or the vote rows joined at load); the vote unit is
  a new re-cut constant.
- `applyVote`: remove the label write on agree; remove the self-skill
  branch; keep foreign-vote discount and flagger accrual; implicit
  alignment comparison added to `scoreVoterAlignment`'s shape.
- Wire: `postLabels` responses may surface a dispute count (display half
  of H1's minimum).

## Edge cases to pin

- A disagree-only row (no flags, no agrees) must NOT prompt or apply —
  P below the prior means nothing to act on; the prompt/apply cuts read
  the projected P, which a pure-W row never reaches.
- Re-votes (latest wins) must REPLACE the voter's prior row mass, not
  stack it — the additive re-score tolerance from ticket 14 does not
  transfer to row mass; per-(voter, flag) dedupe before fusion.
- Excluded voter's past vote rows: zero at read, restored on re-enable
  (the per-read rule).
- The self vote on a flag the self cast: excluded by construction
  (`votePerson` already refuses self-votes; `vote` needs the same guard
  against voting on your own flag with row mass — accrual stays live).

## Verification

- Disagree votes from trusted viewers drop a prompt-tier row below
  `labelPromptP` and an applied row toward the prompt band; distrusted
  voter's disagree ≈ 0.
- Vote ≡ flag: same person, same trust → identical row contribution either
  way (regression pair).
- No own-label-row write on agree; the voter's flag axes no longer accrue
  from act count; implicit alignment accrues at reduced mass.
- Excluded voter's vote lands zero; retraction leaves votes and drops the
  flag's R.
- Existing tally tests updated for the two-sided shape; hyfsim rerun of
  the echo-chamber scenarios for the implicit-scoring tradeoff.
