# Control-plane reads follow the social graph

Date: 2026-10-23
Status: accepted

## Context

ADR 0035 put attached context on the wire, and the relay-fabric run
(`relayrun`, 50 personas over 3014 turns on three in-process hubs) measured
what that achieves when the nodes are actually separated by relays: 457
kind:30007 rows were published, and **none of them reached a reader homed on
another hub**. Each hub's 30007 ledger — 248, 156, 52 rows — was exactly the
count of rows its own residents had created, and claim check-reach fell from
the fake network's 114 of 117 claims to 3 of 68. Community notes (kind:30005),
ratings and the wiki kinds measured the same way.

The mechanism was not at fault; the *plan* was. The ingestion pump stands two
REQs (ADR 0024). The posts REQ carries `Authors = self + following`, and
`Rendezvous.GetOptimalRelays` resolves those authors' outbox relays, so a post
crosses hubs in milliseconds — ticket 03's scripted run measured 538 ms. The
control REQ carries kinds and a `Since` and nothing else, because its kinds are
stranger-legitimate: the people who attach a check to a post, label it, rate it
or reply to it are, by definition, mostly not people the reader follows. A
filter naming neither author nor tag selects no endpoint at all, and an empty
plan is `Subscribe`'s fallback: pinned relays plus the bootstrap set, which for
a node with its own hub pinned means *its own hub, for the whole session*. An
annotation therefore publishes to its author's hub and is consumed by that
hub's residents and nobody else.

Author-filtering the control REQ is the obvious alternative and it is wrong
twice over. It would discard exactly the stranger signal ADR 0034's fact-check
tiering reads — a check on a post a reader can see, authored by someone the
reader does not follow, is the common case, not the interesting one. And it was
measured to be the narrower option anyway: over relayrun's 528 successful
attachments, hub-scoped fan-out would have exposed 10,668 viewer-slots against
author-scoped fan-out's 2,272, because a reader's follows are fewer than their
hub's residents. What is missing is a plan that is wider than the author set and
narrower than the world.

## Decision

**`Filter.GraphScoped` is a planning directive, not a match directive.** Set on
a filter, it adds to the endpoint plan the relays the local graph publishes to;
the REQ a relay receives stays exactly what `Authors`/`Kinds`/`Tags` say. The
two roles are kept apart on purpose — `Authors` does both at once, and the
entire point here is to widen the plan without narrowing the match. The
directive cannot leak: `toNostrFilter` maps filter fields explicitly and this
one is deliberately unmapped, which `TestGraphScopedDirectiveNeverReachesTheWire`
holds.

**The graph plan is the set Convergence already keeps connected**:
`NetworkView.SelectByCoverageOutbox(self + following, maxCoverageRelays, …)`,
ADR 0013's greedy set-cover — the same call, the same cap of four, now also
feeding the read side — unioned with the pinned relays, which keep their ears
whatever coverage selects. No new planner, no new dial surface: a standing
control subscription now reads from relays this node has already decided to
keep open. An empty graph plan still lands on the pinned-plus-bootstrap
fallback; the directive does not replace day-zero behaviour, it just means day
zero ends when the graph learns a hub.

**`Convergence.OnConverged(fn)` is the new replan trigger.** Outbox knowledge
arrives on its own schedule — a followed author's kind:10002 can land long
after the last follow change — and a subscription planned before that moment is
reading the wrong relays with no event left to tell it. So a convergence pass
that connects a hub the previous pass had not re-stands the pump. The first
pass records a baseline without firing, and a pass whose dial failed keeps the
growth pending, so the signal lands on the tick where the hub is actually
reachable rather than on a tick where a replan could not use it. The FFI root
debounces the trigger (a 30-second quiet period per Init cycle, one trailing
rebuild per run of gains, and a debouncer that dies with its cycle so a late
timer cannot churn its successor's pump); the simulator does not, because its
hubs are loopback dials in the same process and a rebuild costs milliseconds.

**Both pumps, same shape.** The app's control REQ and the sim's gain the
directive and the hook; the posts REQ and the discovery REQ are untouched.
`Subscription.Relays` now reports the relays a stream is actually live on —
the plan's successes, not its attempts — which is what makes the fan-out a
measured number: the sim's relay section prints hubs-per-node, where 1 is
exactly what every node read before this ADR.

## Consequences

**Volume becomes the traded quantity, and it is reported rather than asserted.**
Each node's control ears now sit on up to four graph hubs plus its pins, each of
which answers kinds-only for its whole community. Kind:1 — the kind that
produced the 24k bot notes in a week of real use — stays author-scoped, and the
control kinds are authored *about* content rather than being content, which is
why their relayrun totals ran three orders of magnitude below the post volume on
the same hubs. The scripted fan-out assertion and the run's hubs-per-node line
are the number.

**Duplicate ingest becomes ordinary rather than incidental.** One note can now
arrive on two hubs of one subscription. The dedup is the pre-existing one — a
note-id map shared by the pump's subscriptions before delivery — and it matters
more now, because module stores are idempotent but `Notify` is not.

**More live subscriptions keep more relays connected.** A relay with a live
subscription is protected from convergence's disconnects, so in practice the
pump's plan and convergence's target set merge into one connected set. That is
intended — the alternative is a node that reads a hub it would rather drop —
but it does change connection-pool lifetime, and it means a graph whose members
migrate often re-plans often. The growth-only trigger plus the quiet period
bound that: a hub leaving the target set fires nothing, since there is nothing
to replan onto.

**The widening is graph-scoped, and the residual is named.** A hub where nobody
the reader is connected to publishes still delivers nothing to that reader, so a
stranger's check sitting on an unrelated relay stays invisible. That is a
deliberate limit of a push design, and closing it is the pull path — the NIP-HR
want-list/Have/Fetch exchange (kinds 21000-21005) the rendezvous module already
speaks — recorded as relay-topology ticket 06 rather than absorbed here.

**Nothing on the wire changes.** No new event kind, no REQ shape change, no
feature a stock relay must support: `GraphScoped` is unmapped, `Relays` is
read-only Go-side bookkeeping. A relay cannot tell whether a peer planned wide
or narrow, and a peer that never sets the directive behaves exactly as before.

**Measured, scripted.** `TestRelayControlPlaneFanOut` boots three hubs and
walks the sequence: at day zero the control plan is the home pin alone; a
follow edge does not widen it (an author with no known relay is not yet
addressable); the outbox fact alone does, with no follow change after it; and a
hub outside the graph stays out of the plan and out of the reads even after its
resident publishes the very kind that now crosses elsewhere. Ticket 03's
verification run, which used to record the cross-hub attachment as invisible,
now records it visible — the same scenario, the same assertions, one flipped
number (`eva_visible_contexts` 0 → 1) with the stranger-hub direction still
closed, as it should be.
