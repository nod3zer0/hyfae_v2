# 02: What happens to ticket 10 (topic-relay discovery)?

Type: grilling

Status: resolved

Blocked by: none

## Question

Ticket 10 (topic-relay discovery) is unblocked (07 done, 04 done) and genuinely
unstarted — every checkbox open, no `## Done` section, no code. ADR 0013 already
decided *how* it works (kind:30002 topic→relay signaling, WoT-filtered), so
what's missing is the build, not the design. Nothing in tickets 11–19 lists 10
as a blocker, so the execution sequence has skipped it without consequence so
far.

Decide one of:

- keep it open and explicitly re-prioritise it (it joins the queue somewhere),
- close it as no-longer-part-of-the-destination (CONTEXT.md calls relay
  convergence the differentiator, and 0013's signaling half is part of that),
- or rule it out of scope for lvp-implementation and park it under a different
  effort.

The current-system relevance check is part of the answer: does the post-17
system actually need per-tag relay-utility signals now, or is the convergence
set-cover enough?

## Answer

**Disposition (round 1):** keep open, re-prioritised. The discovery need ADR
0013 rejected a fixed relay list on is still live — `DefaultBootstrapRelays`
(damus / nos.lol / nostr.band, `RelayTemp`) is exactly the day-zero seed the
ADR names as "the boot loader, not the design", and `kind:30002` appears
nowhere in the codebase, so the mechanic is genuinely unbuilt, not just
unpolished. Choosing to leave it would have been a change to the product
thesis, bigger than one ticket.

**Position (round 2):** ticket 10 comes *before* ticket 17 Phase B's remaining
UI and 19 Group B — the post-17 system confirmed feeds can still be stuck on
the bootstrap seed for tags nobody the user trusts has written about, and the
Phase B post/wiki UIs are exactly the surfaces that would be built wrong if the
routing underneath moved after them.

**Mechanism (round 3): graded to a split.** ADR 0013's kind:30002 signaling is
real, but ticket 10's four criteria describe the signaling half only; they
never say a tag-feed query gets *routed* by the signals. The feed-routing
consequence (the UI-visible fix round 2 actually cared about) is its own unit:

- **Ticket 10** stays as ADR 0013's signaling build (publish / WoT-weighted
  consume / adopt / compose-with-convergence).
- **Ticket 20** (new, `lvp-implementation/issues/20-feed-relay-routing.md`)
  carries the routing: thin-local tag-scoped queries consult ticket 10's per-tag
  relay candidates before falling back to the bootstrap seed, preserving ticket
  13's direct-mode-first rule.
- **Ticket 17's** `Blocked by:` line now names ticket 20 alongside 18/19, so
  its Phase B UI is built against the final query surface and not reworked.

Nothing is built yet — this resolution only changes what the tracker says. The
next backend-capable session's queue is: 10 → 20 → 19 Group B → 17 Phase B
remaining, with 14 (baseline moderation) an open parallel question on its own
ticket.

