# Control-plane reads follow the social graph

Date: 2026-10-23
Status: accepted

## Context

ADR 0035 put attached context on the wire, and the relay-fabric run
(`relayrun`, 50 personas over 3014 turns on three in-process hubs) measured
what that achieves when the nodes are actually separated by relays: 456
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
want-list/Have/Fetch exchange (kinds 21000-21005 — the want-list itself
moved to 30008 by the relays-as-trackers work after this ADR) the rendezvous module already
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

## Measured outcome (relayfanout)

The fabric re-run (`runs/relayfanout`, the same `cmd/hyfsim/relaydefault.yaml`
cast, topology and turn budget as `relayrun`: 50 personas, three in-process
hubs, last turn 3,017 against 3,014) closed the hole it was aimed at and moved
nothing else.

| | `relayrun` (kinds-only plan, pinned fallback) | `relayfanout` (graph-scoped plan) |
| --- | --- | --- |
| control REQ hubs per node, min/median/max | 1 / 1 / 1 | 1 / 2 / 3, 39 of 50 above 1 |
| cross-hub attachment rows held by readers | 0 of 6,714 | 5,904 of 12,716 |
| readers holding at least one | 0 / 50 | 39 / 50 |
| claim check-reach, three claims | 3 / 68 | 98 / 100 |
| hub kind:30007 ledgers | 248 / 156 / 52 | 226 / 171 / 43 |
| cross-hub post sightings | 714 sighted / 26,268 never | 629 / 26,221 |
| post lag, median / p90 / max turns | 34 / 64 / 531 | 34 / 62 / 593 |
| rendezvous coverage | 154 / 154 follows reachable | identical |
| engine rejections returned to personas | 38 of 2,794 acts | 36 of 2,814 acts |
| llm 429s / 401s | 0 / 0 | 0 / 0 |
| `rating` ingest FK errors in the log | 2.8 per turn | 5.2 per turn |

Three things about those numbers matter more than the headline.

**The attribution is clean because the inputs were constant.** Rendezvous
coverage is identical between the runs — both knew the outbox relay of 154 of
154 follows — so `relayrun` was not ignorant of where the graph publishes, it
just had no reason to read there. The only difference is the read plan, and the
movement lands only on kinds that ride the control REQ: attachments went from
none to 5,904 while post-side crossings stayed inside run-to-run noise (629
against 714 sighted viewer-post pairs, median 34 turns in both), because the
posts REQ is untouched by this ADR.

**The widening stopped exactly where the graph stops.** The 11 personas still
holding no cross-hub attachment are precisely the 11 whose control plan is one
hub, which is precisely the set whose follows all live on their own hub (one has
no follows at all; the rest are seeded that way, since no persona in either run
followed anyone voluntarily - the graph each node planned from is exactly the
154 seeded edges). Plan
width and cross-hub knowledge agree persona for persona, so the volume
consequence stated above is a bound that the graph enforces, not a dial someone
has to watch.

**The traded volume shows up as a pre-existing ingest gap.** The one cost that
moved is the `module=rating … FOREIGN KEY constraint failed` line in the hub
log, now 5.2 occurrences per turn against 2.8: `ratings.post_id` references
`notes(id)`, so a rating arriving from another hub about a post this node never
fetched cannot be stored — the posts REQ only pulls followed authors' notes, and
the wider control plane now delivers annotations whose subject is absent
locally. Rows that can be stored land 43 % more often than before (1,015 ratings
rows across viewer stores, 336 per 1,000 turns, against 709 and 235), so
this is not the fan-out failing; it is the fan-out pouring more traffic through
a gap that already existed. Holding an annotation about a post one does not have
is not new — 85 % of the attached-context rows in `relayrun`'s stores reference
a post absent from that reader's `notes` table, exactly the same share as in
`relayfanout` (8,246 of 9,696 against 15,080 of 17,660), because
`post_wiki_context`, `community_notes` and `post_labels` carry no foreign key to
`notes`. `ratings` is the one annotation table that does, so the same situation
is buffered for three kinds and rejected outright for the fourth. Closing the
gap for the fourth is ticket 06's pull path — a reader that pulls the post the
annotation names can store the annotation it already has — and it is the same
residual this ADR already named, seen from the store instead of from the plan.

**The same boundary shows up in what the cast *did*, not only in what their
stores held.** `cmd/hyfgraph` re-exports each run's answered acts as a
persona-to-persona graph (`runs/relayrun/gephi/`, `runs/relayfanout/gephi/`, with
the per-action counts in each directory's `README.md`), and the two runs separate
along exactly one seam. Every act that presupposes *having* another node's
annotation - attaching their article to a post, voting on their check, reading,
endorsing or forking their article - crossed a hub **0 times** in `relayrun` (0
of 210 checks, 0 of 162 check votes, 0 of 96 article reads, 0 of 15 endorsements,
0 of 4 forks) and 273 times in `relayfanout` (120 checks, 86 check votes, 53
reads, 13 endorsements, 1 fork). Every act that presupposes only the post, which
rode the untouched posts REQ, crossed at the same rate in both: comments 99 then
87, ratings 130 then 127, and the 84 cross-hub seeded follows in both. Distinct
cross-hub ordered pairs in the interaction graph went 85 to 122 (70 to 105
counting a pair once regardless of direction). So the fan-out
did not merely park more rows where a reader could have found them; it made the
cross-hub fact-checker someone the cast could act on at all, which is the
behavioural half of what the ledger figures state.

What the run does not settle: it is one LLM-driven sample, so it corroborates
the deterministic scripted test rather than replacing it, and it cannot say
which replan trigger produced a given node's plan (the simulator hooks both the
follow/pin changes and `Convergence.OnConverged`, and logs neither), so the
late-outbox-arrival case rests on `TestRelayControlPlaneFanOut` alone.
