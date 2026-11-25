# 08 — hyfsim: forwarder churn + adversary scenarios

Status: resolved
Type: task
Blocked by: 06, 07

## Scenario design (grounded in the hyfsim machinery)

Scripted-proof style following `relayfanout_test.go` (`Config{Net:"relay", Relays, RelayPins, Personas}` → `NewWorld` → persona ops → plan/delivery assertions) plus `relayfault.go`'s fault-injection for churn.

### Scenario 1 — forwarder churn (the K=2 contract)

- World: author A + ≥4 followers on ≥3 relays; followers notice-subscribe to A (retention.subscription.set, notifyOnly).
- Two followers hold standing connections to A's relay → presence + claims → covered set closes A's outbox for the others; their plans drop A's relay (the ticket 06 assertion at world scale).
- Author posts → replaceable-latest notice flows; non-claimant followers receive it via the notice REQ and resolve on demand.
- Churn: take one claimant offline (`relayfault`/persona kill) → coverage holds on the survivor (K=2), no plan churn for subscribers. Take the second offline → coverage closes → subscribers' plans regain A's outbox relay (staleness correction within the convergence tick).
- Assert: standing-connection counts per persona over the phases; notice delivery ratio and latency per phase.

### Scenario 2 — adversary (the trust contract)

- Same world plus a planted fake notifier: claims subjects it does not serve, emits `PostNotice` events referencing nonexistent posts.
- Subscribers act on the fake notice → `noticetrust.audit` resolve fails → after `NoticeAuditTTL` the W×5 penalty lands on `fn:notifications`.
- Assert: the fake's trust score crosses below `ServingTrustLine` → its claims stop being adopted → its subject leaves the covered set → subscribers' plans react; honest forwarders' axes untouched (isolation assertion).

### Scenario 3 — headline comparison (the connection-savings number)

- Two worlds, identical social graph + posting script: baseline (no notice subscriptions, everything via standing coverage) vs forwarding-enabled.
- Report: standing-connection count per persona (mean/peak) at equal notice/post delivery ratio — the measure-and-report headline for ticket 10's interactive run.

### Instrumentation

- Standing-connection count: the overseer's `connections` tool (landed — per-persona control+posts relay lists from `relayStack.plan()`).
- Notice delivery: the in-app notification stream — `noticetrust.surface` raises `notice.post` notifications for subscribed subjects (landed, ticket 07's in-app half), so the personas' `notification.list` ops count delivered notices directly; the events log records the read like any observation.
- Trust curve: `NoticeTrust.Score` snapshots over sim time for the fake + an honest forwarder (the overseer's `trust` tool reads materialized vectors; for the axis specifically prefer a `noticetrust` op or the persona's store read — decide when wiring ticket 10).

## Acceptance

- All three scenarios runnable; numbers comparable between baseline and forwarding worlds; churn and adversary phases assert the plan/trust reactions the design promises.

## Comments

## Answer

All three scenarios landed in `backend/pkg/hyfsim/relaynotice_test.go` (`TestNoticeForwarderChurnCoversAndHeals`, `TestNoticeAdversaryLosesAdoption`, `TestNoticeForwardingHeadlineComparison`), driven entirely through the landed machinery — real wants, claims, presence, acks, notices and audits over the relay fabric.

**Wiring the scenarios needed (all `pkg/hyfsim/` or the sanctioned `network/budgets.go` seam):**
- `world.go`: `view.SetNoticeTrustReader(simNoticeTrustReader{store})` per persona — the sim never wired ticket 02's adoption gate, so no covered set could ever close; the adapter is the FFI root's `wotNoticeTrustReader` mirrored (store-backed `fn:notifications` read, fail-closed 0). Also fixed en passant: `cmd/hyfsim/oversight.md` was missing the ticket-07 `connections`/`notices` tool entries, which tripped the pre-existing `TestOversightDoc` drift guard in the full suite — two doc entries added.
- `world.go`: `simRelayHost.ResolvePost` — the noticestrust `resolverHost` widening the sim lacked (Main's steer); local store hit → bounded `conn.Query` historical ask → answered-but-empty = definitive absence, error = inconclusive. Mirrors the production adapter; the sim's catchup stands after host registration so the RequestByID fetch-kick has no handle (content arrives through the pump either way).
- `relaynet.go`: `relayStack.replanPump` — the harness handle on the pump's replan closure, because **OnConverged fires on growth only** and a covered-set TRIM is a shrinking plan change; the forwarder's `SetOnClaimsChanged → replanPump` hook is now wired in `world.go` exactly as the FFI root does. Ticket-10 finding: a trim reaches the pump's standing plan only through an explicit replan — a pure staleness flip waits for the next growth event in production too.
- `budgets.go`: `PresenceFreshnessWindow`, `RenegotiationWindow`, `EmissionWindow`, `EmissionBudgetPresence` const → var (test-shrinking seam, WatermarkCadence rule's budget twin). The scenario kills a claimant and must wait out its grace in seconds, and a shrunk presence cadence plus the backfill's re-delivered editions would otherwise exhaust the presence budget against a wall-clock window — **one lockout is not cosmetic because the covered-set prune deletes a claim whose claimant's presence blipped, and a static claim is never republished on its own**.

**Churn phases as landed (and what they prove):** two claimants close the covered set → every viewer that holds the covered set (subscribers AND the unsubscribed co-followers, whose arrival-path/resolve-on-act audits earn them the same axis) drops the author's hub from the graph-scoped control plan while the authors leg keeps it (content continuity). Kill claimant 1 (real death: `stopNet` **plus engine shutdown** — `Enqueue` publishes on the caller's goroutine regardless of queue Stop, so a persona whose engine still runs keeps publishing presence forever): the presence-freshness grace holds coverage with no plan churn, delivery continues via the survivor, and then the renegotiation loop replaces the dead claimant — sana's want rotation reaches the surviving claimant's hub through the capable-peer leg and tari (co-follower, co-homed) claims in her place: coverage self-heals at sana while tari's own view converges back (its rotation finds no fresh claimant). Kill claimant 2: one qualifying claimant is no coverage (`TestNoticeCoverage_K2MeansTwo`'s arithmetic), the covered set closes and the plans regain the author's relay, with posts arriving directly throughout. The ticket's "kill one → holds, kill the second → closes" maps to the landed gate exactly this way: K=2 is the minimum, the grace bounds the churn, and the replacement claimant is what "coverage holds on the survivor" means at world scale.

**Adversary:** the planted fake bypasses the module's refuse-what-you-cannot-serve gates exactly as a hostile client (identity-signed events via its own queue): a claim for an author it cannot serve + presence naming the author's relay (the cross-check lie) + one honest notice, whose verify earns R×1 and gets the claim adopted — the covered set closes with the fake inside. The lie is a notice citing ANOTHER author's real post: the resolve-on-act audit reads it — exists, signed by someone else — false attribution, fake immediately, no TTL dependence. W×5 drops it to 2/8 < ServingTrustLine, its claim stops qualifying, the covered set closes, the plan regains the author's hub, and the honest claimant's axis stays 2/3 (isolation).

**Headline comparison:** baseline and forwarding worlds run sequentially (the bootstrap-relay swap is process-global), same graph/pins/script. Assertions behavioral: equal content delivery (all followers hold every post in both worlds), forwarding control plans ≤ baseline control plans per persona, and the covered subscribers' control plans demonstrably lose the author's hub. Numbers print per persona (control/posts lists + notice rows) for ticket 10.

**Scenario-shape findings worth keeping for ticket 10:** (1) a want reaches a forwarder through the forwarder's own coordination REQ, which plans home-only — so a want lands on a hub the claimant reads either by co-homing or via the follower-audience/capable-peer publish legs; the co-homed pair (claimant + one subscriber per hub) is the deterministic topology. (2) Notice intake is ungated and the arrival path audits in EVERY engine that holds the notice, so co-followers without subscriptions still earn the axis and trim — adoption is viewer-local, the surface is not. (3) The presence freshness anchor is arrival time (`RecordPresence`), so re-delivered stored editions re-anchor liveness; combined with the destructive claim prune this makes claim loss permanent until a force re-delivery or a new want re-claims — the budget var seam exists to keep the sim's clocks from tripping it.
