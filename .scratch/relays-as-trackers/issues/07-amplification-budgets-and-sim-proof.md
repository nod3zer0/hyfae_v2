# 07: Amplification budgets + sim-scale network proof

Status: open
Blocked by: none directly; lands incrementally alongside tickets 01-05
and owns the proof that the protocol cannot flood the network

## Problem

The design's power (any client answers, referrals gossip, everyone
indexes) is exactly what makes it dangerous at scale: naive
implementations of "ask everyone" turn into amplification (K requesters
× M answerers × re-asks). The project requirement is proof, not
reassurance: messages travel correctly, clients answer correctly, and
the fabric stays bounded — asserted in test, measured at sim scale.

## Design

1. **`pkg/v3/network/budgets.go` — the one file protocol rates live in**,
   exported symbols only, tests referencing the symbols. Agreed initial
   values (2026-10-31; every one is a ratchet — a change is a deliberate
   edit here plus the tests that read it):

   | Constant | Value | Source of the number |
   |---|---|---|
   | `BudgetDirectDeliveriesPerFetch` | 2 | existing jitter+marker discipline ("a couple") |
   | `BudgetHaveAnswersPerWantPerRelay` | 8 | unbounded today, delta-suppressed |
   | `BudgetReferralsPerWant` | 3 | trust-positive answerers only (ticket 02) |
   | `ReferralFreshnessFloor` | 7 days | `node_relay_lists.updated_at` (ticket 02) |
   | `BudgetSignalingOffersPerFetch` | 3 | = `MaxHops`, the who-has cap (ticket 04) |
   | `PublishRelayListDebounce` | per ticket 01 | relay-set churn must not storm (ticket 01) |
   | `BudgetWelcomeItems` / `BudgetWelcomeBytes` / `BudgetWelcomeWindow` | 32 / 4 MiB / 1h | cold-start allowance, ticket 05 |
   | answer repeat window | existing `AnswerTTL` | reused, not duplicated — referrals share it |
2. Counting-fake assertions woven through each ticket's tests (the
   `countingFeedConn`/waitForCalls pattern from pump_restand_test.go,
   not timing assertions — wall-clock is flake bait; counters are
   durable).
3. Sim-scale proof: a hyfsim world run per milestone — **25 personas, 2
   shared hubs** (relayfanout's measured topology, median 2 hubs/node),
   **500+ turns** — with counters exported per turn **from ticket 08's
   `CoordSnapshot` JSONL**, not from a run-specific counter: the
   assertions and the debug screen must read the same numbers. Thresholds
   asserted post-run (average answers per want ≤ budget; zero unbounded
   cascades; stale-referral share under the floor; zero re-gossiped
   referrals). Relay-mode runs follow the standing discipline: build
   first, verify hub listeners + loopback conns by sockets, one token =
   one run at a time (`E_INFRA_API_TOKEN` exported).
4. Failure-mode suite: lie-about-having (canary analogue), storm of
   fresh-handle wants for the same gap, referral loops (A says ask B,
   B says ask A) — all must terminate inside budgets by construction,
  shown by counters.

## Where

- `pkg/v3/network/fulfiller.go` — existing dampening to assert and
  extend (delta-suppression, jitter + marker cap, AnswerTTL).
- `pkg/hyfsim/` — world harness for the scale runs.

## Acceptance

- Every ticket in this spec carries the doctrine-3 counter assertions
  and they are in the normal test suite, not a special job.
- One documented sim run per milestone with exported numbers attached to
  this ticket (the relayrun/relayfanout evidence style), showing the
  budget constants hold under 25+ personas and hub overlap.
- Any future protocol change touching want/answer/referral emission
  requires touching the budget constants file — the ratchet is the guard.

## Tests

Are the ticket; see Design.
