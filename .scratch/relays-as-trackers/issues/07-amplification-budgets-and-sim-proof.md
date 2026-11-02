# 07: Amplification budgets + sim-scale network proof

Status: closed — the ratchet stage for ticket 10's traffic, the failure-mode
suite, the delivery-cap move, the have-answer cap, the coverage-cap move,
and the tag-cap move all landed 2026-11-01, and the sim-run milestone
landed 2026-11-02 (measured table + run record below): 605 turns over
25 personas on 2 shared hubs, every budget gate green, both parked rates
(JitterMax, RelayListPublishDebounce) measured rather than assumed. The
only honest vacuities: zero inventory wants (no have-budget traffic to
cap) and zero referral traffic (a 2-hub full-coverage topology leaves
nothing to re-route) — their caps stay suite-pinned under the
failure-mode fixtures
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
| storm of fresh-handle wants for the same gap | referrals: `TestFulfiller_ReferralSuppressesTheReAskUnderAFreshHandle` — one hint per window however many handles ask; inventory answers: the `fulfiller_havebudget_test.go` suite — `BudgetHaveAnswersPerWantPerRelay` per (want identity, relay) per window, keyed where the fresh-handle trick cannot split it |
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

The **have-answer cap**, the table's last unbounded row
(`BudgetHaveAnswersPerWantPerRelay = 8`, "unbounded today,
delta-suppressed"), landed as a real mechanism, not a rename: a
`haveLedger` on the Fulfiller keyed by **want content identity** (requester
plus the filter fields, sorted — the handle is deliberately out, since a
sweep mints a fresh one per re-ask and the per-handle delta-suppression
cannot see across it) **per relay** (the emission the budget binds happens
per destination). The claim is spent per relay in `SeenOn` at answer time —
a gated want or an empty delta spends nothing, a storm burns its own window
and pays with its own missing answers (the anti-troll plan's cost side), and
the audience is the claim's output rather than `SeenOn` read twice. It ages
on the shared `AnswerTTL` prune pass with a hit-never-refreshes rule
(`claimFetch`'s), shares `maxAnswered` as the one coordination-memory bound,
and rides the "tried counts" parity of the fetch phase (a Have that fails
signing still spent). Suite: four tests in `fulfiller_havebudget_test.go`,
all asserting counters — publish tallies per relay and the `answer-budget`
decline, never elapsed time. Eight because a two-minute sweep earns about
two honest re-answers inside a five-minute window, so patient traffic has
headroom and only a storm-shaped want meets the cap (rationale at the
symbol).

The second **move of an older rate**, 2026-11-01, same change family:
relay.go's `maxCoverageRelays = 4` became **`BudgetCoverageRelays`**. It
qualified because its readers already exist: graphscope_test.go asserted
against the package const (a graph-scoped plan fans out to at most the cap
plus the pin, and six self-covering hubs means the six-hub fixture exceeds
the +1 slack, so the assertion is a real guard, not a tautology), and
`NewConvergence`'s `MaxRelays` default was the same constructor-literal
smell the delivery cap had. The move was the symbol plus its four readers
(GetOptimalRelays' graph branch, GetPublishRelays, GetMirrorRelays, the
Convergence default — "how many relays a follower's worth of coverage
costs" is now one number) plus a black-box binding test
(`TestConvergence_MaxRelaysReadsTheCoverageBudget`). The number's own
comment stays honest: four was the plane's figure before the ratchet
existed (the greedy cover's ceiling, not a target); the milestone run's
connection-count assertion is its first measurement at scale. Its sibling
`maxTagRelays = 2` was deliberately not moved **in that change**: nothing
read the symbol, so moving it would have been exactly the
rename-the-ratchet-forbids.

The third **move of an older rate** closed that same evening, the honest
way: the reader came first. relay.go's `maxTagRelays = 2` became
**`BudgetTagRelays`** after `TestGetPublishRelays_CapsTagFanOutAtTheBudget`
landed in coverage_test.go — five hubs carrying one tag with strictly
descending activity, a publish plan cut at exactly the symbol (ties would
have laundered a drift; the fixture leaves none to hide behind). All four
call sites now read the symbol (read, historical, publish, mirror — "how
many hubs one tag may add to one plan" is one number), relay.go's const
block is gone entirely, and there is no constructor to bind, so the
budgets_test.go survey records the fan-out test as this symbol's single
reader and guard. The number's comment stays honest: two was the plane's
figure from before the ratchet — the topic's best hub and its runner-up —
and the milestone run's plan-breadth assertion is its first measurement at
scale. The move also exposed two stale references the rename discipline
exists to catch: post.go carried `maxConsultedRelays = 2` with a comment
claiming it was *the same* budget (the exact two-literals-disagree failure
the ratchet forbids — fused into the `network.BudgetTagRelays` call
sites), and topic.go's `maxAdoptedRelays` mentioned the old name in
passing (kept as its own const: it bounds what the signal STORE holds per
tag — a cousin by intent rather than the same number, and the comment now
says so). Suite: `go vet` + `go test` clean on pkg/v3/network (4.35 s),
pkg/v3/modules/post (6.64 s) and pkg/v3/modules/topic (0.42 s); gofmt
clean on every file this unit touched except post.go's two pre-existing
hunks at lines 345/593 (22 diff lines before and after this change,
untouched per the formatting rule).

Full backend verification, 2026-11-01 (`go test ./...`, whole-log read):
49 packages ok, one failure — `TestPeerAskRejectsALyingServer` in pkg/rtc
(subtests `more_data_than_promised`, `end_after_a_short_transfer` got
"rtc: DATA before OK" where the guard's lie-specific message was
expected: the frame-ordering race, 1.01 s in, well inside the test's
10 s waits). It is classified environmental-flake, not regression: pkg/rtc
is untouched by this session's changes, and the test is 3/3 green
standalone at 0.129 s. Distinct from the earlier session's port-4002 bind
flake in `TestPinnedRelayJoinsPumpWithoutRestart` (also environmental);
neither is in the ratchet's own guard set, which is green.

Mutation runs (line mutated, then restored, package re-verified):

| Mutation | Failed |
| --- | --- |
| constructor default drifted to `BudgetSignalingOffersPerFetch + 1` | both of them — `…_MaxHopsReadsTheSignalingBudget` (the binding) and `…_DemandDiallingIsBoundedByTheHopBudget` (the mechanism), which is exactly the pair the ratchet wants |
| the hop guard `< MaxHops` weakened to `<=` | `…_DemandDiallingIsBoundedByTheHopBudget`, `…_AFailedDialCostsAHop` |
| the tried-set write dropped from the fetch attempt | `…_ASuggestionLoopTerminatesInsideTheBudget` (bob asked twice — the exact failure the counter exists to make visible), plus `…_AnAddressNoDialerSpeaksCostsNoHop`, which shares the guard |
| the marker-cap default drifted to `BudgetDirectDeliveriesPerFetch + 1` | `…_MaxFulfillersReadsTheDeliveryBudget` (the binding) **and** `TestFulfiller_FetchAbortsWhenCapReached` — a pre-existing test that had hardcoded the two, now an independent second catch; the field-reading mechanism test correctly stayed green |
| the have budget's read site drifted to `… + 1` | all four `…_HaveBudget…`/`…_AWantsHaves…` tests |
| the have cap guard weakened `>= budget` to `>` | `…_AWantsHavesAreBudgetedPerWindow` (the R-over ask answered — exactly one publish too many) |
| the claim keyed by the HANDLE instead of the want identity (the precise split the key's comment forbids) | all four — the budget stops binding the fresh-handle storm at all, which is the failure mode this cap exists for |
| the coverage-cap constructor default drifted to `BudgetCoverageRelays + 1` | only `…_MaxRelaysReadsTheCoverageBudget` (the binding) — the relayrank mechanism tests override the field and correctly stayed green, the designed partition |
| the graph-plan call site drifted to `SelectByCoverageOutbox(audience, BudgetCoverageRelays + 1, …)` | `TestGraphScopedPlanCapsAtMaxCoverageRelays` (the six-hub fixture puts the plan at six relays, one over the symbol-plus-pin bound — the +1 slack does not launder a +1 drift); the binding correctly stayed green |
| the publish-path tag call site drifted to `RelaysByTagActivity(tag, BudgetTagRelays + 1)` | only `…_CapsTagFanOutAtTheBudget` — the descending-activity fixture means +1 changes WHAT is picked, not just how many ties resolve; the other tag tests correctly stayed green |

Suite status this stage: `go test ./pkg/v3/network/ ./pkg/rtc/relayleg/
./pkg/v3/modules/rendezvous/` ok (4.31 s / 0.03 s / 3.59 s), the hyfsim
fabric peer tests (`TestPeerPlane*`, `TestPeerCapability*`) ok (1.80 s),
`go vet` clean on the same three packages, `gofmt -l` clean on every file
this change touched (the pre-existing unformatted files elsewhere in the
package stay untouched, per the formatting rule).

**Still open, and why:**

- *The sim-run milestone* — **landed 2026-11-02** (the section below):
  25 personas / 2 shared hubs / 605 turns, thresholds asserted post-run
  from the `CoordSnapshot` JSONL by `runs/analyze_budgets.py` (landed
  with the run, verdict rows quoted there).
- *The failure-mode suite* — **landed with the ratchet stage** (the
  table above); its sim-scale echo is what the milestone run's declined
  census showed organically: 810 `nothing-held` and 383 `fulfiller-cap`
  declines, with the caps, not the requesters, spending their windows.
- *The remaining component-local rates*: `AnswerTTL` stays a field
  (deliberate non-move — header decision recorded); `JitterMax` and
  `RelayListPublishDebounce` were consciously parked on a measurement,
  and the milestone run supplied both figures (answer-spread per window
  and the debounce leg's churn-only publication, both below) — no move
  forced, values stand.

## Sim milestone: the 25-persona × 2-hub run (2026-11-02)

**Run.** `./hyfsim run cmd/hyfsim/budgets.yaml --rundir runs/budgets`
(config landed with the tooling change): the fanout cast's 25 personas,
hub0 with 13 and hub1 with 12 per the measured 2-hub topology, all
personas opted into `PersonaConfig.PeerPlane`, 605 turns over ~89 min
(04:30–05:59; netstate snapshot span 83 min, 425 rows). LLM traffic
rides `ANTHROPIC_AUTH_TOKEN` through the new `cmd/llmbridge` sidecar
(127.0.0.1:8788 → the gateway's `/v1/messages`; the chat-completions
surface 401s that token — probed 2026-11-02, documented in commit:
llmbridge is the working credential path). Relay-mode discipline
followed: fresh `-o` rebuilds, 2 hub listeners + 94 established
loopback conns checked by sockets at boot, one token = one run. Run
health: 1,342 fetch wants, 0 act errors, 0 llm error events; workload
of 150 posts / 292 comments / 298 ratings / 28 context attaches /
31 votes / 8 wiki saves.

**Two sim-composition findings the run surfaced** — neither visible
from the suite, both fixed before the milestone numbers were taken:

1. *The sim never installed the rendezvous recorder.* The FFI wires
   `SetCoordRecorder` at `wire_coordination.go:45`; the sim's relay
   branch built no NetState at all, so a 615-turn measurement run
   could have sailed past an all-zero counters panel unnoticed.
   Additionally the rendezvous boot edition publishes inside
   `engine.New` — a post-boot recorder install counts nothing of the
   boot burst, so the fix prebuilds `network.NewNetState` per persona,
   hands it to every installing module, and shares it with the catchup
   (one recorder, not two). Landed in `mnroxxpn` (milestone tooling +
   this fix), pinned by `TestPeerCapabilityFabricDiscoveryWasCounted`.
2. *The sim's relay-list leg advertised an empty STORE relay table.*
   The relay-list leg advertises the rows relay.add upserts in
   production; the sim pins homes only in the network view, has no
   relay module, and so no `relay.add` → `Upsert` path ever ran —
   measured as zero kind-10002s over 615 turns, an empty NIP-65
   directory, and structurally zero referral traffic. The fix: persona
   construction seeds the pinned home into `store.Relay().Upsert`
   before `engine.New`. Landed in `ruoxzwut`, pinned by
   `TestRelayFabric_OwnRelayListReachesTheHub` (stage counter AND hub
   storage read both asserted).

One measurement-vocabulary lesson, recorded for future leg checks:
localrelay only logs `StoreEvent`; kind 10002/11003 are NIP-16
replaceable and ride `ReplaceEvent` silently, so a
`grep 'storing event kind=10002'` run-log count is a **permanent zero,
not a leg verdict**. Legs verify via `hub.Count` (what the pin test
does) or the personas' emitted counters.

**The measured table** — `python3 runs/analyze_budgets.py runs/budgets`
(netstate.jsonl is cumulative counters, gates are per-window deltas;
verdict: ALL GATES PASS, every REPORT row a figure not a gate):

| Threshold (ticket) | Figure measured | Verdict |
| --- | --- | --- |
| average answers per want ≤ `BudgetDirectDeliveriesPerFetch` (2) | 0.151 marker-answers per fetch-want (203 markers / 1,342 wants); per-window ratio p100 = 1.00 (the claim discipline's per-node ≤ 1 holds at every window); largest per-persona window burst 7 | PASS |
| zero unbounded cascades | heaviest single persona-window: 7 total emissions across all kinds (flood line 200) — zero windows over it | PASS |
| ordering fairness (`JitterMax`'s honest measurement): spread of delivery answers per window | min 1, median 1, max 7 over 99 non-empty 25-turn windows | figure recorded; no move |
| referral cap ≤ `BudgetReferralsPerWant` (3); zero re-gossip | emitted 0, answered 0, received 0 — see the vacuity note | PASS (unexercised) |
| have cap ≤ `BudgetHaveAnswersPerWantPerRelay` (8) | 0 haves / 0 inventory wants (every want was a fetch this run) | PASS (unexercised) |
| `PeerCapabilities` ≤ 1 per author per cadence (15 min) + boot slack | 46 editions over 25 authors in 83 min (boot 25 + 21 reconcile); 0 authors over bound, 0 silent | PASS |
| 10002 leg: every author advertised; `RelayListPublishDebounce` cadence | exactly 1.0 editions per author over 83 min — boot-only, zero re-publications of an unchanged set (the debounce only fires on change) | PASS; rate stands |
| 11003s reached the address book | per-persona `hyfaePeers` at final snapshot: min 12, median 13, max 13 | PASS |
| connected relays ≤ `BudgetCoverageRelays` (4) + pin | median 2, max 2 per snapshot (two hubs exist; the bound is never approached) | PASS |
| plan breadth (referral hints ≤ `BudgetReferralsPerWant`) | max pending hints 0 at every snapshot | PASS |
| declined-reason census (the caps being spent) | `nothing-held` 810, `fulfiller-cap` 383 — honest "don't have it" dominates, the delivery cap, not the requester, spends the window | figure |

Fabric section of the run's own report (hub ledgers are stores, not
client views): hub0 1,503 stored (100 kind:1, 9 kind:30007), hub1 781
(98 / 14); coverage 62/62 follows addressable; control-plan breadth
min 1 / median 2 / max 2 hubs per node; 145 cross-hub post sightings
against 2,026 never-sighted pairs (174 crossing posts — strangers'
posts do not cross, as they shouldn't: only follows fan out, and the
cast made 62); 237 foreign context attachments, 113 of them cross-hub
over real sockets (the number FakeNetwork used to hand out for free).

**Honest vacuities, on the record.** Referral traffic never arose: a
2-hub topology with median-2 control plans means a requester's plan
already reads every hub a holder could be on, so no fulfiller ever had
a directory tip worth a referral. The referral caps and re-gossip
prohibitions therefore rest on the failure-mode suite
(`TestSubscriber_ReferralIsNeitherStoredNorAmplified`, the loop-terminator,
the fresh-handle suppression), not on this run — a referral-heavy
topology (sparse hubs, disjoint coverage) is the next dataset if the
bound ever needs sim-scale volume. Same for the have-family: personas
asked only for content (fetches), never for inventories.

**Verdict.** The budget ratchet's constants (2 deliveries/fetch, 8
haves/want/relay, 3 referrals/want, 4 coverage relays + pin, 2 tag
relays, one 11003 per cadence, debounced 10002) all hold at sim scale
under real hub overlap: no cascade, no burst, no over-cadence author,
no silent leg. Milestone closed with the measured table above.

- Every ticket in this spec carries the doctrine-3 counter assertions
  and they are in the normal test suite, not a special job.
- One documented sim run per milestone with exported numbers attached to
  this ticket (the relayrun/relayfanout evidence style), showing the
  budget constants hold under 25+ personas and hub overlap.
- Any future protocol change touching want/answer/referral emission
  requires touching the budget constants file — the ratchet is the guard.

## Tests

Are the ticket; see Design.
