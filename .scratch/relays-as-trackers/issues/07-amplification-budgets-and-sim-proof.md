# 07: Amplification budgets + sim-scale network proof

Status: open — ratchet stage for ticket 10's traffic and the failure-mode
suite landed 2026-11-01 (see below); the sim-run milestone and the remaining
component-local rates are still open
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

## Ratchet stage: ticket 10's traffic (2026-11-01)

The four figures the peer-capability traffic adds to the ratchet, and where
each one is pinned **in the normal suite** (doctrine 3; the sim-scale numbers
they feed are the milestone below, not a precondition of these):

| Figure | Where it is pinned |
| --- | --- |
| ≤ 3 stranger relays per peer | `BudgetCapabilityRelays`; `NormalizeListen` reads it both directions, and `peer_capability_test.go` feeds the symbol + 7 through and reads the cut back off the symbol (landed with ticket 10) |
| one 11003 per author per cadence | the cadence is the relay-list leg's deadline, not a constant; the rendezvous publish tests pin a six-signal burst staging one edition and the reconcile tick catching an unsignalled plan change (landed with ticket 10) |
| ≤ 3 dials/asks per fetch | **`BudgetSignalingOffersPerFetch`, new this change** — the `DirectFetcher.MaxHops` default was a constructor literal (`MaxHops: 3`), exactly the call-site rate the ratchet exists to catch; `NewDirectFetcher` now reads the symbol, `budgets_test.go` (new — the binding-ratchet file) pins default == symbol, and `TestDirectFetcher_DemandDiallingIsBoundedByTheHopBudget` re-derived: budget+2 dialable candidates, dial count asserted against the symbol, whatever it is edited to |
| "one extra REQ" | **corrected on measurement: zero new REQs, one new integer in an existing REQ.** The 11003 rides `CoordinationKinds` over the bootstrap subscription that already exists (the design claim is the comment at the symbol), and `relayleg.TestSubscriptionKindsIsolatesThePeerPlane` pins both signaling kinds on ONE subscription. The carried plan's phrasing predates that verification |

The **failure-mode suite** the design section lists, each mode and the pin
that terminates it inside budgets (counters, never wall-clock):

| Failure mode | Pin |
| --- | --- |
| lie-about-having (canary analogue) | `canary_test.go` (a relay that claims and misses is wiped and sinks in rank), plus the fetch-side half: bad bytes are rejected at verification and the session is kept rather than amplified (`…_KeepsASessionThatServedBadBytes`) |
| storm of fresh-handle wants for the same gap | `TestFulfiller_ReferralSuppressesTheReAskUnderAFreshHandle` — one hint per window however many handles ask, with the declined tally asserted against the received count |
| referral loops | both layers: a heard referral is never re-broadcast (`TestSubscriber_ReferralIsNeitherStoredNorAmplified`), and **`TestDirectFetcher_ASuggestionLoopTerminatesInsideTheBudget` (new this change)** — bob names carol, carol names bob, and per-peer visit counters pin the tried-set as the terminator (each peer asked exactly once), with the hop budget as the asserted backstop |

The first **move of an older rate**, same change family (this is the work the
ratchet file's header promised — a pull that lands with its assertions, not a
rename): `MaxFulfillers: 2` was the one constructor literal the design table
already has a row for (`BudgetDirectDeliveriesPerFetch`, "existing
jitter+marker discipline, a couple"). It now reads
**`BudgetDirectDeliveriesPerFetch = 2`**; the binding test is black-box at the
constructor itself (the suite's Fulfiller fixtures are white-box — borrowing
one would indirection the binding away from the literal it guards); the
mechanism test keeps reading the field, as a mechanism test should. The same
pass wrote the file's two deliberate non-moves into the header: **AnswerTTL
stays a Fulfiller field** (the table's "reused, not duplicated" — the referral
ledger shares the one window, and duplicating the number would recreate the
two-caps-disagree failure the file exists to prevent), and **JitterMax moves
with the milestone run**, because its honest assertion is the sim-scale
spread of answers over the window, which the suite cannot measure.

Mutation runs (line mutated, then restored, package re-verified):

| Mutation | Failed |
| --- | --- |
| constructor default drifted to `BudgetSignalingOffersPerFetch + 1` | both of them — `…_MaxHopsReadsTheSignalingBudget` (the binding) and `…_DemandDiallingIsBoundedByTheHopBudget` (the mechanism), which is exactly the pair the ratchet wants |
| the hop guard `< MaxHops` weakened to `<=` | `…_DemandDiallingIsBoundedByTheHopBudget`, `…_AFailedDialCostsAHop` |
| the tried-set write dropped from the fetch attempt | `…_ASuggestionLoopTerminatesInsideTheBudget` (bob asked twice — the exact failure the counter exists to make visible), plus `…_AnAddressNoDialerSpeaksCostsNoHop`, which shares the guard |
| the marker-cap default drifted to `BudgetDirectDeliveriesPerFetch + 1` | `…_MaxFulfillersReadsTheDeliveryBudget` (the binding) **and** `TestFulfiller_FetchAbortsWhenCapReached` — a pre-existing test that had hardcoded the two, now an independent second catch; the field-reading mechanism test correctly stayed green |

Suite status this stage: `go test ./pkg/v3/network/ ./pkg/rtc/relayleg/
./pkg/v3/modules/rendezvous/` ok (4.31 s / 0.03 s / 3.59 s), the hyfsim
fabric peer tests (`TestPeerPlane*`, `TestPeerCapability*`) ok (1.80 s),
`go vet` clean on the same three packages, `gofmt -l` clean on every file
this change touched (the pre-existing unformatted files elsewhere in the
package stay untouched, per the formatting rule).

**Still open, and why:**

- *The sim-run milestone.* Thresholds asserted post-run from
  `CoordSnapshot` JSONL (emitted `PeerCapabilities` per author per cadence
  window; answers per want ≤ budget; zero referral re-gossip) need a world
  run, and this session has no `E_INFRA_API_TOKEN` exported (checked the
  shell and the profiles) — an all-idle run would counterfeit as a code
  failure, per standing memory. When the token is available: relay-mode
  discipline applies (rebuild first, hub listeners + established loopback
  conns verified by sockets, one token = one run at a time), 25 personas / 2
  shared hubs / 500+ turns, with a scenario opting personas into
  `PersonaConfig.PeerPlane` so the 11003 figures have traffic to count.
- *The failure-mode suite* — **landed with this stage** (the table above);
  what remains of it is only the sim-scale echo of the same three modes,
  which folds into the milestone run rather than being its own work item.
- *The remaining component-local rates*: `JitterMax` (honest measurement is
  the milestone run's answer spread — header decision recorded), `AnswerTTL`
  (stays a field by deliberate decision — header recorded),
  `maxCoverageRelays`, the per-relay have-answer cap (still "unbounded
  today, delta-suppressed", so its move is a NEW cap plus its measurement,
  not a rename), and `RelayListPublishDebounce` (a rendezvous var; its
  cadence figure is the sim assertion). `BudgetDirectDeliveriesPerFetch`
  moved with its binding test this stage.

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
