# 02 — NIP-66 monitor events: third-party network index

Status: resolved

## Target

`backend/pkg/v3/network/` — `subscriber.go` (new coordination kinds), `netview.go` (facts ingestion), `modules/topic/topic.go` (30166 `t` tags as signal source).

## Change

1. Kinds 30166 (relay discovery) and 10166 (monitor announcement) join the coordination-plane subscriptions on **already-connected relays** — no new dials, no new bootstrap entries.
2. `ingestRelayDiscovery` in the subscriber: parse `d` (relay URL → registry entry if absent), `n`, `R`, `N`, `k` tags into `RelayFacts` (ticket 01's store); do **not** apply single-monitor facts to plans.
3. Multi-source rule: a fact applies to planning only when ≥2 independent monitors agree, or exactly one monitor passes the `TrustOracle` `minTrust` gate (existing seam, `netview.go:1035-1040`). A monitor's own 10166 never counts as its own agreement. Monitor disagreement keeps the fact unapplied (absence, never contradiction-resolution).
4. 30166 `t` topic tags feed `modules/topic` `ingestSignal` as an additional signal source: monitor-signed, treated like any peer signal — WoT-weighted (unknown monitor = 0), `maxAdoptedRelays=2`, additive-only after local observation, created_at staleness guard, user-disabled relays never adopted.
5. `k` tag: relays explicitly rejecting kinds 30008/2100x are marked and skipped by publish plans for those kinds.

## Acceptance

- Two agreeing monitor events flip a relay fact into `RelayFacts`; one alone does not change any plan output (assert plan equality).
- A 30166 with `t` tags routes through the same adoption cap as a peer 30002 (same test shape as existing topic adoption tests).
- No new relay connections result from enabling the subscription (assert connection set unchanged on a fixture net).
- Emission budget consumed by this ticket: zero (read-only).

## Non-goals

- No re-publishing monitor events onward (one-hop ingestion only).
- No RTT ingestion into `RelayHealth.LatencyMS` (topology-dependent).

## Comments

Resolved in workspace change (2026-11-16). Implementation: `network/nip66.go` (kind 30166 parse, per-(relay, monitor) store, `MonitorConsensus` with the two-monitor / one-trusted rule, `RelayAcceptsKind`), publish plan skips consensus-refused kinds (`relay.go`, pins exempt), topic module ingests monitor `t` tags as monitor-keyed signals through the same adoption machinery (`modules/topic/monitors.go` + `relay-monitors` subscription). 10166 deliberately not subscribed: it carries cadence metadata, not relay facts; a no-op handler would be a stub — recorded here as the accepted deferral. Tests: `nip66_test.go` (parse incl. !-kind refusals and R-tag negation, single-monitor-establishes-nothing, two-monitor agreement, trusted-single exemption with oracle, disagreement-establishes-nothing, publish-plan kind skip) + `modules/topic/monitors_test.go` (trusted monitor adopts, unknown monitor never does). All green.
