# 04 — Relay verdict notices (dead / wiped)

Status: open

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
