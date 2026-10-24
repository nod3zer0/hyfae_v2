# 05 — Control-plane reads follow the social graph

Status: done

Blocked by: 04

Ticket 04 proved the hole twice over: 456 kind:30007 rows published across
three hubs and **0 delivered off their author's hub**, check-reach 3/68
against factcheck3's 114/117, each hub's ledger exactly its residents' own
row count. The cause is the subscription *plan*: the pump's control REQ
carries kinds and a since-cutoff only, and a filter naming neither author
nor tag selects no endpoint, so `Subscribe`'s empty-plan fallback gives the
node its own pinned hub — for the whole session. Annotations publish to
their author's hub and are read by that hub's residents.

Author-filtering the control REQ is not the fix: those kinds are
stranger-legitimate by ADR 0024's deliberate choice (labels, ratings,
replies, attached checks about a post the reader can already see are mostly
authored by people the reader does not follow), and ticket 04's own numbers
say hub-scoped exposure is 4.7× author-scoped (10,668 vs 2,272 viewer-slots
over 528 successful attaches). What is needed is a plan wider than the
author set and narrower than the world.

## Task

- A planning directive on `network.Filter` that lets a read plan from the
  social graph **without** the graph filtering what the relay answers; the
  graph set being `NetworkView.SelectByCoverageOutbox`'s existing cap-4
  set-cover, i.e. the relays `Convergence` already keeps connected, plus the
  pins.
- A replan trigger for the case ticket 03 could only sequence around:
  outbox knowledge arriving after the last follow-set change.
- Both pumps (FFI and sim) get the directive and the trigger; posts and
  discovery REQs untouched.
- The fan-out must be measurable, not asserted: report how many hubs each
  node's control subscription actually sits on.
- A scripted fabric test, then a fabric re-run compared against relayrun on
  the same extraction method (`crossHub` attachments, check-reach,
  cross-hub pairs and lag, hub ledgers, engine-error families).

## Answer

The hole is closed. The fabric re-run (`runs/relayfanout`, the same
`cmd/hyfsim/relaydefault.yaml` cast and topology as `relayrun`, 3,017 turns)
measured **cross-hub attachment rows 0 → 5,904**, **personas holding at least
one 0/50 → 39/50**, **claim check-reach 3/68 → 98/100**, at a control fan-out
of **median 2 hubs per node** with **zero 429s and zero 401s**. The numbers,
and what they deliberately do not fix, are below.

Shipped as **ADR 0036** (`docs/adr/0036-graph-scoped-control-plane-reads.md`):

- `Filter.GraphScoped` (`pkg/v3/network/query.go`) — a planning directive,
  unmapped in `toNostrFilter`, so the wire REQ stays kinds-only;
  `TestGraphScopedDirectiveNeverReachesTheWire` holds that invariant.
- `Rendezvous.GetOptimalRelays` graph branch (`pkg/v3/network/relay.go`):
  coverage set-cover over self+following at `maxCoverageRelays`, unioned with
  the pins, ranked as any other plan. Day zero still plans nothing, so
  `Subscribe`'s pinned+bootstrap fallback still carries a fresh install.
  Tests: `pkg/v3/network/graphscope_test.go`.
- `Convergence.OnConverged(fn)` (`pkg/v3/network/convergence.go`) fires when
  a pass connects a hub the previous pass had not — the first pass is a
  silent baseline, and a pass whose dial failed keeps the growth pending so
  the signal lands when the hub is reachable. This is the trigger that lifts
  ADR 0024's "not re-established onto relays Convergence later adds".
- The FFI pump (`cmd/hyfae_ffi/engine.go`) sets the directive on the control
  REQ and hooks the trigger through `pumpReplanDebouncer`: a 30-second quiet
  period per Init cycle, one trailing rebuild per run of gains, a debouncer
  that dies with its cycle so a late timer cannot churn its successor. The
  sim pump (`pkg/hyfsim/relaynet.go`) does the same without the debounce —
  loopback dials cost milliseconds — and says so in its doc comment.
- `Subscription.Relays` reports the relays a stream is live on; the sim
  records it per persona and the report's relay section prints
  `hubs per node: min/median/max`, where 1 is the pre-ticket shape.

Scripted evidence, deterministic (`go test ./pkg/hyfsim -run Relay`):

- `pkg/hyfsim/relayfanout_test.go` — three hubs, one followed author, one
  stranger homed where nobody in the reader's graph publishes: day-zero plan
  is the pin alone → a follow edge does **not** widen it → the outbox fact
  alone does (no follow change after it, which is the ticket-03 gap) → the
  followed author's 30007 renders on the reader's `getContext`, the number
  relayrun recorded as 0 of 456 → and the stranger hub stays out of both the
  plan and the reads, with its own store holding the row so the absence is
  scope, not a failed publish.
- `pkg/hyfsim/relayverify_test.go` (ticket 03's run) now asserts the
  asymmetry instead of recording a symmetric hole: `eva_visible_contexts`
  0 → 1, `lena_visible_notes` still 0, and its stale comments corrected.

## Measured (fabric re-run, `runs/relayfanout`, against `runs/relayrun`)

Same config (`cmd/hyfsim/relaydefault.yaml`), same 50-persona cast, same
three in-process hubs, same 3,000-turn budget (last turn 3,014 before, 3,017
after). Both runs clean: zero 429s, zero 401s, relay mode confirmed from
sockets before either set of numbers was read.

| metric | relayrun (control REQ pinned) | relayfanout (control REQ graph-scoped) |
| --- | --- | --- |
| control REQ hubs per node, min/median/max | 1 / 1 / 1 (not a field then; an empty plan falls back to the pin) | **1 / 2 / 3**, 39 of 50 nodes above 1 |
| cross-hub attachment rows (persona-rows held) | **0** of 6,714 | **5,904** of 12,716 |
| personas holding >= 1 cross-hub attachment | **0 / 50** | **39 / 50** |
| claim check-reach, three claims | **3 / 68** | **98 / 100** |
| - fluoride-plot | 3 / 46 | 77 / 77 |
| - 5g-headaches | 0 / 16 | 21 / 22 |
| - grains-poison | 0 / 6 | 0 / 1 (the claim appeared once in the whole run; no weight either way) |
| hub kind:30007 ledgers | 248 / 156 / 52 = 456 published rows | 226 / 171 / 43 = 440 |
| attach acts (errors) | 530 (2) | 596 (3) |
| cross-hub post sightings | 714 sighted / 26,268 never, over 975 posts | 629 / 26,221, over 969 |
| post delivery lag, median / p90 / max turns | 34 / 64 / 531 | 34 / 62 / 593 |
| posts crossing at least once | 441 of 975 | 422 of 969 |
| coverage (rendezvous) | 154 / 154 follows reachable, 49 / 50 nodes at ratio 1.0 | identical: 154 / 154, 49 / 50 |
| engine rejections returned to personas | 38 of 2,794 acts (1.4 %) | 36 of 2,814 (1.3 %) |
| by module | community 20, moderation 13, post 2, wiki 2, rating 1 | community 19, moderation 11, post 3, wiki 3, rating 0 |
| notifications delivered | 179 | 240 |
| `rating` ingest FK errors in the hub log | 8,485 (2.8 / turn) | 15,611 (5.2 / turn) |

**The movement is where the change was, and nowhere else.** The posts REQ was
untouched, and the post-side numbers are within run-to-run noise (629 against
714 sighted pairs, median 34 turns in both). Attachments, which ride the
control REQ, went from none to 5,904. Coverage is the same to the number in
both runs:
the nodes learned nothing new about who publishes where - relayrun already
knew 154 of 154 follows' hubs - they simply were not reading from it. That
makes this the cleanest attribution an LLM run can offer: constant input facts,
one changed read plan.

**39/50 is the graph's ceiling, not a shortfall.** The 11 personas holding no
cross-hub attachment are exactly the 11 whose control plan is still one hub,
which is exactly the set whose follows all live on their own hub (klara has no
follows at all; the other ten are hub-0 residents seeded with hub-0 follows).
The cast never changed that graph - not one persona-initiated `follow.add` in
either run, only the 154 seeded edges - so plan width here is a property of the
seeded topology, and a run whose personas actually followed would exercise
replanning harder than this one did.
Plan-width and cross-hub-knowledge agree persona for persona, which is the
graph-scoping claim holding at scale rather than a fan-out that quietly turned
into a firehose.

**The costs, stated.** Ingest volume rose with the fan-out - a median node now
listens to 2 hubs' control kinds, and the attached-context rows sitting in
viewer stores went 9,696 to 17,660 - and the one price visible in the log is the
pre-existing `module=rating ... FOREIGN KEY constraint failed` ingest error, now
5.2 occurrences per turn against 2.8. Its cause is in the schema, not here:
`ratings.post_id` has `REFERENCES notes(id)`, so a rating arriving from another
hub for a post this node never fetched cannot be stored, while
`post_wiki_context`, `community_notes` and `post_labels` carry no such key and
simply keep the row. Holding an annotation without its post is not something
this ticket introduced - 85 % of context rows referenced a post absent from the
reader's own `notes` table in *both* runs (8,246 of 9,696 before, 15,080 of
17,660 after) - so what changed is the traffic through an existing gap, and the
asymmetry is the interesting part: three annotation kinds buffer the case, one
rejects it. Ratings that can be stored land more often than before (1,015 rows
across viewer stores, 336 per 1,000 turns, against relayrun's 709 and 235), so
this is not the fan-out failing, and the fix is ticket 06's pull path - a reader
that pulls the post an annotation names can store the annotation it already
holds - rather than a narrowing of this change.

**What this run does not establish.** One sample, LLM-driven, so the scale
check corroborates rather than proves; the deterministic claim is the scripted
`TestRelayControlPlaneFanOut`. Nor can the run say *which* replan trigger built
a given node's plan - the sim hooks both the follow/pin changes and
`OnConverged`, and logs neither - so the attribution of "outbox knowledge
arriving late re-stands the pump" rests on the scripted test, which is built
to isolate exactly that case. `relayrun`'s `metrics.json` has no `controlPlan`
field at all, so the before-column of the first row is documented behaviour
(empty plan, pinned fallback), not a measured number.

## Open questions

- Whether the app-side `pumpReplanDebouncer` ever coalesces anything in
  production is untested by any of this: the sim deliberately rebuilds per
  signal because its hubs are loopback dials, so only the debouncer's unit
  tests exercise the 30-second window, and no run has ever had a convergence
  gain arrive inside one. The dial exists; its load does not.
- `maxCoverageRelays` is now doing double duty - convergence's target set and
  the read fan-out - and the run gave no reason to move it (median 2 hubs in a
  three-hub fabric, cap 4). If a denser fabric makes the ingest volume
  uncomfortable, the two roles may deserve separate caps rather than a shared
  dial.
- Rows that name an entity the reader does not have are dropped at ingest
  rather than deferred. Recorded on ticket 06, which is where the pull path
  would make them storeable.

## Comments

- 2026-10-24, from the graph export: `cmd/hyfgraph` re-reads both runs'
  `events.jsonl` into persona-to-persona graphs
  (`runs/relayrun/gephi/`, `runs/relayfanout/gephi/`, counts in each
  directory's generated `README.md`), and the interaction graph independently
  reproduces this ticket's boundary. Every act that only makes sense if the
  actor already holds another node's *annotation* crossed a hub 0 times in
  `relayrun` - 0 of 210 `check`, 0 of 162 `checkVote`, 0 of 96 `wikiRead`, 0 of
  15 `wikiEndorse`, 0 of 4 `wikiFork` - and 273 times in `relayfanout` (120, 86,
  53, 13, 1 respectively). Every act that only needs the *post*, which rode the
  posts REQ this ticket left alone, crossed at the same rate in both: comments 99
  then 87, ratings 130 then 127, and the same 84 cross-hub seeded follows in
  each. Ordered cross-hub pairs went 85 to 122. So the pinned plan did not just
  hide rows from a reader who could have queried them; it removed the
  preconditions for the act, which is a stronger claim than the ledger counts
  carry on their own and the reason the ADR now states it too.
- 2026-10-24, caveat on the same export: `check` and `wikiEndorse` are heavily
  self-directed - 370 of relayfanout's 593 attaches cite the poster's own
  article, 70 of its 86 endorsements vouch for the endorser's own revision - so
  those acts are counted in each family's `answered` column but produce no edge.
  Anyone reading the graph as "who challenges whom" has to keep that split in
  view; the behaviour is real, it just is not a relation between two personas.
