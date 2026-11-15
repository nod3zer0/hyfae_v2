# 04 — Relay verdict notices (dead / wiped)

Status: resolved

## Target

`backend/pkg/v3/network/` — `events.go` (new kind), `netview.go` (ingest), `canary.go`/`healer.go` (verdict source), `relay.go` (publish-plan consumption).

## Change

1. New ephemeral coordination kind `KindRelayVerdict` (2100x family, one above KindReferral; joins `CoordinationKinds`, `events.go:130-155`): payload `{relayID, verdict: dead|wiped-content|wiped-identity, since}`, signed, one-hop.
2. Sources: the canary's existing 3-strike wiped verdict (`canary.go`) and Healer's dead-dial accumulation publish a verdict at most once per (relay, verdict) per 24 h, under the existing `EmissionBudgetCoordinationSignal = 3/h` window shared with congestion/migration.
3. Ingest (`Subscriber.ingest` coordination branch): trust-gated by the `TrustOracle` seam + emission limiter (the congestion-notice pattern, `netview.go:1055`), TTL 30 days, **K=2 independent senders** required before the verdict influences a plan (single reporter = recorded, unapplied). A single healthy observation clears it (canary discipline, `ClearWiped`).
4. Consumption, scope-honest: a `wiped-*` verdict only *deprioritizes* the relay in publish plans (`GetPublishRelays`) — retention quality — and never removes read coverage or convergence targets (a relay that lost one author's content may hold others'). A `dead` verdict lowers the relay in `rankEndpoints` ordering but does not disconnect a pinned relay.

## Acceptance

- One peer's verdict alone changes no plan (assert plan equality); two agreeing peers deprioritize the relay in publish plans.
- Emission never exceeds the coordination budget (existing budget test shape).
- Pinned relay with a dead verdict stays connected (pin wins, per CONTEXT.md's pinned-relay contract).
- Verdict expiry: after TTL the relay is eligible again without any clearing event.

## Non-goals

- No global relay blacklists, no smearing: verdicts are scoped to observed behavior, never named per-author.

## Comments

Resolved in workspace change (2026-11-16). Implementation: `network/verdicts.go` (kind 21008 payload, K=2 activation, 30d TTL, trust gate + emission budget on ingest, one-hit clear), subscriber routes it (`subscriber.go`), publish plans skip wiped verdicts (outbox exempt — the local canary owns that verdict; pins exempt), dead demotes to the fallback tier exactly like congestion (`rankEndpoints`), canary publishes wipe verdicts through the 24h `RelayVerdictEmissionGate` (`canary.go` + `healer.go` emitRelayVerdict), dead-dial accumulation from `RelayHealth.LastAlive` over `RelayDeadThreshold` (72h). Tests: `verdicts_test.go` — wire round-trip incl. closed vocabulary, one-reporter-changes-nothing, K=2 publish/rank effects, untrusted reporters dropped, TTL expiry + one-hit clear, canary conviction publishes once per gate, dead-dial accumulation. All green.
