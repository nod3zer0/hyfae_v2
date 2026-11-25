# 06 — Relay plan: exclusion + additive notice leg

Status: resolved
Type: task
Blocked by: 04

## Body

Implement the plan integration per spec §Relay plan integration (audit-corrected shape):

- Exclude covered authors from the coverage leg's INPUT: `SelectByCoverageOutbox` input = follows − covered (netview.go selectByCoverageLocked untouched — no set-cover surgery; grow-only composition contract preserved).
- Additive notice REQ leg (same shape as tags leg) in `GetOptimalRelays` (relay.go:86) and `Convergence.targetRelaysFor` (convergence.go): claimants' outbox relays from their NIP-65 lists, scoped to notice kind.
- Trust gates the exclusion; never enters set-cover scoring. `SetCoverageWeight` seam stays unwired.
- Replan wiring: claim staleness / notifier loss → `Convergence.Kick()` (SetKick seam, failover/canary precedent); shrink paths re-plan pump via `replanNetPump` (OnConverged fires on growth only, engine.go:704).

Note: no total connection ceiling exists (union of legs); notice leg joins via the same union + NIP-11 WithinSubCap + rankEndpoints.

Spec: .scratch/notif-forwarding/spec.md §Relay plan integration, §Budget arithmetic.

## Acceptance

- Covered authors' outbox relays drop from plan when ≥2 fresh claims; return when claims go stale (hysteresis via tick/Kick).
- Notice leg pins relays via SubCount protection; leg teardown on claim staleness re-allows trims.
- Plan tests: exclusion, leg addition, staleness teardown.

## Answer

Exclusion landed in both planners (`GetOptimalRelays` GraphScoped branch, `Convergence.targetRelaysFor`): covered authors are subtracted from the coverage set-cover's audience before the greedy runs, so the budget's slots go to authors nothing covers. The gate stays wholly in `NoticeCoverage` (freshness/trust/cross-check); planners consume only the verdict, and staleness self-corrects on the next pass — the convergence tick's regular re-evaluation is the hysteresis, no extra Kick wiring needed (claim staleness costs at most one 5-min tick of a stale plan; faster reaction can ride the renegotiation hooks ticket 05 adds).

One finding revises the ticket's own shape: the notice REQ leg needs NO new planner leg. The notice REQ carries `Authors: claimants`, and `GetOptimalRelays` already plans author-shaped REQs onto the named authors' outbox relays — the claimant relays come free through the existing leg, with SubCount pinning while the REQ rides. `BudgetNoticeLegRelays` (= BudgetCoverageRelays) exists for ticket 07 to cap the claimant list when it builds the REQ, so a scattered many-subject claim set cannot balloon the relay count. Tests: `TestGetOptimalRelays_DropsCoveredAuthorFromCoverage` (drop + return-on-gate-failure), `TestConvergence_TargetExcludesCoveredAuthors`.

## Comments
