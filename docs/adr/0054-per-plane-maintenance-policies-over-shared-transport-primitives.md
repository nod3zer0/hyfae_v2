# Per-plane maintenance policies over shared transport primitives; no unified sync protocol

Date: 2026-11-28
Status: accepted

## Context

Every fact the network holds ages, and each plane heals its own staleness
differently: relay lists re-ask on the reconcile window and at every
follow flip, posts completeness rides the weekly watermark's backfills,
presence and claims republish on cadence and prune on freshness, trust
tables ask their sender across the stale window (ADR 0053), profiles ride
the name-search wants. The plumbing under all of them is already shared —
the two-phase want → Have → fetch handshake, the emission-budget
limiter, replaceable-edition republish, freshness-window prune — but the
policies above it are per-plane: each plane picks its own cadence, its
own window, its own shape, because each plane's staleness costs something
different.

The live-app testing that closed the post-notice forwarding tickets
surfaced what that costs in practice: the re-ask halves were missing per
plane, one plane at a time. Two same-relay clients exchanged nothing for
half an hour because nothing re-asked for a relay list whose live
delivery was missed; ack replay was unrecoverable; catch-up replans
flooded instead of resuming. Each gap was found only when a real client
hit it — none of them was visible in the code's structure, because
nothing in the structure says "this plane must have a re-ask."

That observation motivates the proposal this ADR decides on: unify the
planes under one common sync protocol — one tool, one API, one loop that
checks follows and users and repairs stale or missing information by
fetching from relays or asking peers directly.

## Decision

**Keep maintenance policies per-plane. Do not build a unified sync
protocol.** The shared plumbing stays shared; each plane keeps its own
window, shape, and budget, sized to what staleness costs that plane.

The planes and their policies, as the design stands:

| Plane | Window | Repair shape | Why the shape is the plane's |
| --- | --- | --- | --- |
| Presence / claims / acks | presence freshness window | republish on cadence; prune + renegotiate on expiry | liveness — no fetch can prove a dead claimant alive |
| Relay lists | reconcile window | reconcile-tick sweep (observed-but-unknown peers, author-scoped fetch, want fallback) + follow-flip fetch | chicken-and-egg: the planner needs this plane before any other can route |
| Followed-author pool representation | one hour per author; bootstrap at follow | live author pump plus bounded scoped relay replay until the author's trusted-pool representation is sufficient; latest-observed and current/previous-ISO-week counts are deficit hints | the feed needs fair per-author candidates, not an archive of every author |
| Pinned-tag freshness | one hour per pinned tag | live tags pump plus bounded latest-100 replay on selected tag relays | tags draw useful material from chosen relays, not an exhaustive arbitrary-peer corpus |
| Watched-thread coverage | 15 minutes per watched root | latest-100 bootstrap, resumable forward paging, durable root-scoped content want and two-phase Have/fetch | a watch is an exact post-subscription thread-content contract distinct from a notice hint |
| Post-notice content | immediate on notice; retry state visible | direct ID read + durable two-phase request; user notification only after ordinary ingest | receiving a notice is an intent to resolve its event, not a user invitation to download |
| Profile archives | starts on profile entry; continues across navigation/restart | direct relay pagination plus author-content want; resumable until every declared source is exhausted or reports error | opening a person explicitly asks for everything obtainable, unlike routine pool maintenance |
| Trust | stale window, GC backstop | bidirectional ask/refresh with stamped cells | mutual protocol: the receiver asks, the sender refreshes, cells age by stamps |
| Profile metadata / people | on search | name-search wants answered through the two-phase handshake | reachable-people ceiling is honest, not a network-wide directory |
| Media blobs | none (pull) | WebRTC swarm, WhoHas → claim → serve | bandwidth-heavy; transport is peer data channels, not relay REQs |

All relay work declares one of four logical lease roles over the shared physical connection pool: persistent **Home** anchors for our inbox/outbox/control; screen-lived **Attention** leases; coverage-lived **Notice** leases with grace; and bounded, low-priority **Maintenance** leases for direct replay/fetch/exploration. Roles multiplex one physical relay connection and independently own their replan policies. Routine display or maintenance dial success does not itself promote a relay to Home or replan standing legs. Resource-aware admission reserves Home, then admits visible Attention, healthy Notice, and finally Maintenance; the OS TCP ceiling is a resource guard, never a target. Temporary display teardown does not end a durable watched-thread want or profile archive.

**The invariant the design commits to:** every plane's staleness is
bounded by its declared window — a fact missing on the live wire is
re-asked within one window of its plane, by fetch from relays or by ask
directed at peers, whichever the plane's shape names.

**Why not a unified protocol.** Liveness, completeness, and
bidirectional freshness resist collapse into one repair shape. A common
protocol would either flatten the distinctions into configuration that
no longer captures what each plane needs (presence cannot be fetched
into existence; trust freshness is mutual; watermark completeness is
author-ordered), or grow one hook per plane until it is the current code
wearing an indirection layer. The cost of the framework appears the
first time one plane needs an exception — media's transport already is
one, and trust's bidirectionality would be the second.

**What the structure does gain, as future work:** a thin maintenance
registry — one declaration surface where each plane registers its kinds,
window, shape, and budget, and one scheduler drives the ticks. The
transports and handlers stay exactly as they are. The registry's value
is structural: a plane without a registered re-ask is an empty row and a
failing test, so the gap class this ADR's Context describes becomes
visible in the code instead of in a user's half-hour of silence. It is
deliberately deferred until the scenarios above have stayed green long
enough to pay for it without re-rolling the delivery chain.

## Consequences

- The coldstart gap is closed by mechanisms, not by a protocol: the
  reconcile-tick sweep (observed-but-unknown peers), the follow-flip
  fetch, the day-zero backfill, and the want fallback each carry their
  plane's repair; the invariant above is now true for the relay-list
  plane too.
- Per-plane cadences stay test-shrinkable package vars; the scenarios
  exercise the sweep windows at compressed scales the same way they
  compress freshness windows.
- A future registry inherits the table above as its declaration schema;
  until then, this ADR is the checklist — every new plane must answer
  the four columns or explain why it needs none.
- The unified-protocol option is recorded as rejected, not unexplored:
  the plumbing is shared, the policies are honest, and the missing piece
  was always the declaration that makes a missing re-ask a failure
  instead of a silence.
