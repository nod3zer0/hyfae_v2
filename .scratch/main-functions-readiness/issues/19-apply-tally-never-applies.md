# 19: The apply tally never promotes — trusted flags stay prompts

Type: task
Status: resolved-as-stale-tests — the cross-camp gate (network-resilience
ticket 03, landed 2026-11-20) is deliberate design: a label acts only when
its scored believers include a habitually-disagreeing pair or the viewer's
own voice; single-camp mass tops out at prompt. The ~14 failing tests predate
that gate and pin the old contract. The reconciliation is mechanical: each
test's fixture gains a cross-camp believer or a viewer vote where the scenario
warrants application, and the single-camp cases assert prompt-only. DONE
2026-11-22 overnight: 26 tests reconciled, AND three production bugs fixed —
the ticket-03 transplant only reached the post-label path: (1) the vote join
never set viewerBeliever for the viewer's own agree vote (agree-to-apply was
dead); (2) tallyMediaLabelsWith left crossCampBelievers/viewerBeliever always
false — every media automation effect was dead; (3) CommunityTagContributors
had the same omission. All gate-completing (the crossCampGate helper), the
gate itself untouched. Moderation + media + hyfsim suites green.

## Question

The full backend suite (2026-11-21, `go test -tags sqlite_fts5 ./...`)
fails ~10 moderation tests with one signature: a trust-weighted tally
that should promote to an APPLIED verdict never does. `TestAppliesTallyRule`
fails outright; `TestModeration_VoteEqualsFlagInRowMass`,
`_ExcludedVotersVerdictWeighsNothing`, `_ThinAxisEvidenceStopsDraggingTheWeight`,
`_BoDAlonePromptsButNeverApplies` ("the scored believer's row never
applied"), `_CoFlagRingDiscountsButLoneFlaggerDoesNot`,
`_PostLabelsBatchMatchesSingle`, `_CommunityTagsTrustProvenanceAndBatch`,
`_EffectPreferencesRetuneVerdicts`, `_AppliedHideLogAndShowAnyway`
("the applied spam verdict did not hide the post") and the media-label
family all report Trusted rows whose Applied list stays empty while the
Prompt tier still computes.

## Why it matters

Every acting effect is downstream of a promotion that never fires:
wayfinder ticket 02's spam hide, ticket 12's applied-hide log and
show-anyway flow, ticket 13's suppression ledger's read side, the media
label tiers, and the community-tag trust-weighted rendering
(feature-gap ticket 04's follow-up). The UI today renders flags as
proposals only — the moderation surface's stronger half is dark.

## Evidence

Recorded in ticket 02's comment (2026-11-21) with the failure dumps:
the Prompt tier's Tally values render (0.60-0.65 in the dumps) while
Applied stays `[]` — the weigh-and-promote step, not the weighting
inputs, is the suspect. Not a verdicts regression: the block-and-report
ticket 03 work touches neither the tally nor the promote path, and the
same failures predate it.

## Approach

Bisect against the last green run of
`go test -tags sqlite_fts5 ./pkg/v3/modules/moderation/`. Start at the
promotion site the failing asserts converge on (each dump shows Trusted
rows whose weight crosses the documented apply cut with no Applied
output), and check the M4 threading refactor's scheduler — the
community-tag read's "engine == nil rehydrates here" comment suggests
the weighting engine's lifecycle changed around the same code.
