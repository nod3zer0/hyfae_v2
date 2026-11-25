# 04 — Claim/presence ingestion + covered-set computation

Status: resolved
Type: task
Blocked by: 01, 02

## Body

Implement claim/presence state and the coverage gate per spec §Covered-set computation:

- Ingest presence + claim events into `NetworkView` (claim index: subject → [(claimant, event timestamp)], mirroring SetDiscoveredRelaysByTag pattern, netview.go:1559-1614). Presence events maintain a per-node relay-set with timestamp.
- `covered(subject)` = ≥2 claims with age < freshness window ∧ claimant `fn:notifications` trust ≥ 0.6 (ServingTrustLine) ∧ presence cross-check (claimant's presence relay set ∩ subject's outbox relays ≠ ∅).
- Claim adoption gated at ServingTrustLine; below → claims not adopted.
- Claim/presence mismatch → stale claim, ignored, not penalized (per spec §Trust).

Spec: .scratch/notif-forwarding/spec.md §Covered-set computation, §Trust.

## Acceptance

- Covered-set is a pure function of NetworkView state; unit tests for the gate (fresh/stale, trust, presence cross-check, K=2).
- Stale claims age out without explicit retraction.

## Answer

State lives on `NetworkView` (`forwarderClaims` subject-key → claimant → edition time; `forwarderPresence` claimant → relays + edition time), methods in `network/notice_coverage.go`: `RecordPresence` (emission-gated at `EmissionBudgetPresence`, empty sender rejected), `RecordForwarderClaim` (emission-gated at `EmissionBudgetSocialSignal`; a `Retracted` edition deletes the claimant's entry), and the read-side gate `NoticeCoverage(now)` → map[NoticeSubject][]claimant-outbox-relays with typed lookups `NoticeCoveredAuthors/Tags/Threads`. Gate: ≥2 claimants with presence fresh at `PresenceFreshnessWindow`, `fn:notifications` trust ≥ `ServingTrustLine` (read via injected `SetNoticeTrustReader`, fail-closed when nil), presence cross-check (author: claimant relay ∈ subject's advertised outbox; tag: claimant relay ∈ tag-activity/discovered evidence; thread: skipped — participants see replies through the thread's own relays). Everything ages out with presence freshness — claims borrow liveness from presence, so pruning is a read-path side effect, no reaper.

Ingestion rides the rendezvous module's subscription filters (`forwarder-presence`, `forwarder-claims` → `ingestForwarderPresence/Claim`, self-echo skipped, malformed quiet). The trust reader is wired in the composition root (`wotNoticeTrustReader` adapting the WoT engine's `fn:notifications` axis, engine.go). Tests: `notice_coverage_test.go` (K=2, staleness, trust gate incl. fail-closed, cross-checks, retraction, emission flood), `forwarding_ingest_test.go` (module ingest → covered set, self-echo, malformed), `notice_plan_test.go` (planner consumption). Full network + rendezvous suites green.

## Comments
