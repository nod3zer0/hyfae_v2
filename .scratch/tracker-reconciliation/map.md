# Map: Tracker reconciliation review — complete

## Destination

The lvp-implementation ticket tracker made honest: the nine stale `Status:
ready-for-agent` lines fixed, the two genuinely-unstarted tickets (10 topic-relay
discovery, 14 baseline moderation) explicitly dispositioned rather than lying
fallow, and the few code-side drift findings the review surfaced (ADR 0003's
Note location, rating-module kind choice) either recorded or ruled out of
scope. Ends with a tracker a future session can trust — no retrospective document,
no missing-ADR authoring, no new build work.

**Reached 2026-09-19.** All four child tickets resolved; the backend queue now
reads 10 → 20 → 19 Group B → 14 → 17 Phase B remaining, and every previously-
stale or fallow record on the tracker says what it means.

## Notes

Domain: Hyfae, a decentralized Nostr social network; WoT instead of payment;
v3 engine + a Flutter app cutting over to it. Single context; `CONTEXT.md` and
`docs/adr/` at the repo root are the domain model. The two sub-skills to reach
for are `grilling` and `domain-modeling`. The review facts under this map were
gathered 2026-09-19 by three survey passes (ADRs, ticket files, spec/CONTEXT)
and are the baseline every ticket starts from.

## Decisions so far

<!-- the index: one line per resolved ticket, enough to judge relevance, then the link -->

- [Housekeeping — mechanical status fixes](issues/01-housekeeping-stale-statuses.md): the nine stale `ready-for-agent` statuses on lvp tickets 01–09 and 15 are now `done`, matching their bodies; no `Blocked by:` line needed editing.
- [What happens to ticket 10 (topic-relay discovery)?](issues/02-ticket-10-disposition.md): kept open as ADR 0013's kind:30002 signaling build; the feed-routing consequence the ticket's four criteria never named was split into a new ticket 20 (blocked on 10). Why 11–19 ran while 10 sat idle: a 10-shaped wound (feeds on the day-zero seed) is *live* but invisible until the UI meets it, and no downstream ticket named 10 as a blocker — that's now recorded in 10/17's updated lines, closing the map's fog entry on sequencing.
- [What happens to ticket 14 (baseline moderation)?](issues/03-ticket-14-disposition.md): kept open and queued at the end of the backend chain — **10 → 20 → 19 Group B → 14 → 17 Phase B remaining** — so its friend-flagged surface lands before the post/wiki UI ships. Design amended during grilling: flags stay on `kind:1985` but carry three namespaces (`ugc` / `annotation` / `appreciation`) so content-warnings, neutral notes, and positive flags live beside warnings; the value vocabulary under each is a starter set, open to extension. ADR 0022 amended accordingly.
- [Record the drift the review surfaced](issues/04-record-the-drifts.md): ADR 0003 amended (the `Note`-moves-to-social sentence rescinded — the FFI bridge made the package location a public contract, so the pure-data principle survives the directory preference); ADR 0023 created as one indexed registry of Hyfae's custom kinds (8801–8803, 8818–8819) plus the reused-but-loaded ones, closing the rating-kind gap and giving "which kinds are ours" a single answer.

## Out of scope

- A retroactive `spec.md` — the sub-survey found none exists; whether to write
  one is a retrospective question, not tracker reconciliation.
- Authoring the ADRs the review found missing (FFI bridge, post-engagement
  compass-not-kind:7, wiki discovery ranking). The rating-kind one *was* closed
  by ADR 0023; the other three stay parked as future documentation work.
- The 22 ADR files carry no `Status:` field anywhere. Whether the household
  adopts a status convention (Decided / Landed / Amended) going forward is a
  real question — parked here for a future meta-effort, not this one.
- Ticket 09's open integration: the propagation mechanism is done per its own
  checklist, but read-side aggregates (18's compass, 19's trending) deliberately
  read the raw ratings table instead. Integrating the propagated vector is open
  build work owned by ticket 18; this effort only makes the *record* honest.
