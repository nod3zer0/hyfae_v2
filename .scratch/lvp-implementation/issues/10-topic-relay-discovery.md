# 10: Topic→relay discovery

**What to build:** A way for a client to learn which relay to ask about a tag it hasn't found good content on yet, beyond the relays it's already connected to. A client can signal "I find this relay useful for this tag" as an ordinary, WoT-filtered signed event; other clients read these signals through their own trust graph (a signal from someone you trust counts, a signal from a stranger doesn't) and use them to decide which relays to try for a given tag. This feeds into relay convergence (ticket 04) as an additional input alongside follow-based coverage.

**Blocked by:** 07, 04

**Status:** done — built as ADR 0013's signaling half: `pkg/v3/modules/topic` (kind:30002 publish/retract/candidates, WoT-weighted ingest, NetworkView discovered-relay surface, convergence union). The routing half is ticket 20, per the disposition review.

- [x] A client can publish a signal that it finds a given relay useful for a given tag.
- [x] Another client reading these signals weighs them by its own trust in the signaling client, not by an unweighted count.
- [x] A client can discover and connect to a relay it wasn't previously using, for a specific tag, based on these signals.
- [x] This discovery mechanism composes with, rather than replaces, the follow-based relay convergence already built in ticket 04.

## Comment (ticket 20 follow-up)

Ticket 20 (feed relay routing) tightened signal semantics: `signal`/`retract`
now re-run adoption on the module's own state change, so a self-signal is in
the discovered-relay surface the moment its handler returns — no `candidates`
call needed in between for a feed query to route to the signalled relay. This
is the signaling module's contract change (adoption timing), so it is recorded
here even though it shipped with ticket 20's diff: adoption-at-signal exists
for ticket 20's criterion 4 flow, and the pre-ticket-10 behavior (adoption only
on ingest/candidates) is superseded.
