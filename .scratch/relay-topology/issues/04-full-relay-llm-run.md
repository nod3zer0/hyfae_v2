# 04 — The full LLM run on the relay fabric

Status: done

Blocked by: 02, 03

The capstone run: factcheck cast on `net: relay` with the default
two-community topology, LLM-driven, capped by turns like factcheck3.
Everything earlier runs measured (check reach, foreign attaches,
wiki.revised, save/proposeMerge uptake) now on the real fabric, plus the
relay section from ticket 02. Compare against the FakeNetwork runs to
quantify what the bus was hiding — delivery lag it never had, coverage
it always reported trivially, attachments it always delivered.

## Answer

Evidence: `runs/relayrun/` (metrics.json, report.md, events.jsonl),
2026-10-23 07:50–11:51, **3014 turns** against the 3000 cap, three hubs
(24/23/3 personas pinned), **one process throughout** — the log opens at
seq 1 with the 154 seed edges, carries no `resume at turn` line, and its
seq runs to 18,097 without a reset, which is what makes the cross-hub
numbers below quotable (the 03:48 run's were not). Baseline:
`runs/factcheck3` — same cast, same config minus `net: relay`, 3000
turns — extracted by the identical method (metrics.json sections plus
one pass over events.jsonl).

Headline: **the fabric runs the whole fact-check loop and charges for
it in exactly the two currencies this ticket predicted.** Attachments
never leave their hub (0 of 456 published rows crossed; check-reach 3/68 against
factcheck3's 114/117), and exposure tracks the addressable set instead
of the whole cast (117 claim appearances → 68). Everything the engine
does to a claim — attach, check, save, endorse, publish, revise, notify
— still happens, at equal or higher volume, and the model never once
lost a turn to a malformed reply. What FakeNetwork was donating for
free is now a measured quantity with an attributed cause.

| metric | factcheck3 (fake wire, 3000 t) | relayrun (relay fabric, 3014 t) |
| --- | --- | --- |
| check-reach, grains-poison | 64 / 64 (100%) | 0 / 6 (0%) |
| check-reach, fluoride-plot | 32 / 34 (94%) | 3 / 46 (7%) |
| check-reach, 5g-headaches | 18 / 19 (95%) | 0 / 16 (0%) |
| claim feed appearances (3 claims) | 117 | 68 |
| attach acts (foreign share) | 633 (51%) | 530 (40%) |
| attach acts per 1000 turns | 211 | 176 |
| attachments held cross-hub | every row on every node (bus) | **0 of 456 rows** |
| wiki.revised notifications | 18 across 13 (6.0/1000 t) | 30 across 19 (10.0/1000 t) |
| wiki save / endorse / publish / fork / proposeMerge | 70 / 49 / 46 / 6 / 0 | 100 / 89 / 62 / 4 / 0 |
| coverage (rendezvous) | not measurable (no fabric) | 154 / 154 addressable, nobody below 100%, klara 0/0 |
| cross-hub post delivery | everything, always, at zero lag | 714 sighted / 26,268 never pairs over 975 crossing posts (2.6%); 441 posts crossed at least once |
| cross-hub lag | never observed (artifact: 0) | median +34 turns, p90 +64, max +531 (snapshot spacing ≈ 61 turns) |
| hub ledgers | n/a | 1951 / 1260 / 242 stored; 483 / 435 / 57 kind:1; 248 / 156 / 52 kind:30007 |
| engine rejections returned to the persona (% of acts+beats) | 51 (1.6%) | 38 (1.3%) |
| invalid LLM replies needing a steer | 0 | 0 |
| llm 429s (retried) | 20 (19 recovered on attempt 2, 1 on both) | 0 |

**Attachments are the hole, and it is proven twice over.** Client-side:
`relay.foreignAttachments` gives crossHub = 0 for all 50 personas (they
do hold foreign rows — 6,714 persona-rows in total — but every one of
them was attached by someone homed on the same hub). Store-side: each
hub's kind:30007 ledger (248/156/52) equals the number of unique
(attacher, post) rows that hub's own pinned personas created
(248/156/52, row for row). So a hub holds its residents' attachments
and nothing else. (Corrected 2026-10-23 while reconciling ticket 05's
after-figure: an earlier version of this paragraph read "248/156/53 —
hub 2 short one, the run's last attach not yet counted at report time",
which is wrong. The client-side count is exactly the ledger count. What
the table above called 457 was the count of attach *acts* that returned
no error, one of which named a 63-character post id that resolves
nowhere - `petr`, post `5c75cbaf...`, turn 2632, retried successfully
against a well-formed id at turn 2676 - so 456 rows were published and
457 acts were answered.) The mechanism is ticket 03's Q2b at scale, verbatim:
`relaynet.go` splits a persona's subscription kinds — post kinds ride
the authors-scoped REQ, *everything else* rides the kinds-only REQ
whose plan is empty and therefore falls back to the home hub. With
crossHub = 0 the check-reach collapse follows arithmetically: an
appearance can carry a check only when the viewer shares a hub with one
of that claim's attachers, and most appearances are served to viewers
who do not. ADR 0035's outcome reads correctly now: **attachment
publication works over real sockets (the events reach the wire and the
hub store), their reach is hub-local, and the federation win factcheck3
measured was partly the bus delivering what the fabric keeps home.**

**Exposure became a quantity the fabric owns.** 117 claim appearances
→ 68, and grains-poison 64 → 6: a post now reaches the feeds that can
address its author, not every feed. That is not a regression — it is
the measurement the ticket existed to make — but it cuts both ways in
the ADR 0035 reading: factcheck3's 64-appearance denominator was itself
a fake-wire artifact, since the same claim earned 6 exposures once
addressing was real. Foreign attach share also settled lower (51% →
40%): personas still attach other people's articles four times in ten,
which the earlier collided run's 16% had wrongly implied the fabric
suppresses.

**Coverage is substrate in this run, not behavior.** 154/154 at exit —
exactly the seeded edges, because **zero `follow.add` acts happened in
either run.** The drag the 59-turn preview predicted (LLM-originated
follows arriving without outbox facts) never materialized, and replan
was armed once at seed time and never again by a follow-set change. The
comparison stays clean because both runs share the gap, but coverage as
a *behavioral* measure needs a cast that actually follows people — a
prompting matter, recorded below.

**Wiki uptake went up on the fabric; `proposeMerge` stayed at zero in
both runs.** Saves 70 → 100, endorses 49 → 89, publishes 46 → 62,
wiki.revised notifications 18 → 30 per run (6.0 → 10.0 per 1000 turns),
forks 6 → 4. `wiki.proposeMerge` is a real op that no persona in either
3000-turn cast cast: a prompting gap, not a fabric effect. The higher
wiki volume is a behavior reading, not a propagation one — wiki kinds
are non-post kinds, so wiki events are as hub-local as attachments.
Broadcast-flavored engagement cooled slightly while authorship warmed:
ratings 498 → 443, community votes 275 → 182, comments 396 → 339, flags
71 → 23, reposts 13 → 17.

**Lag's honest floor is the snapshot cadence, not the transport.** 49
snapshots over 3014 turns ≈ 61 turns apart, and the delivered pairs
cluster inside one window (median +34, p90 +64) — consistent with
ticket 03's directly measured 3 ms cross-hub delivery, and nothing like
slow transport. The 2.6% sighted share is dominated by construction:
the 26,268 never-pairs are overwhelmingly viewer–author pairs with no
follow edge, where absence is the correct behavior. Separating
"not addressed" from "addressed and slow" would need a finer snapshot
cadence, not a different fabric.

**The fabric added no failure modes.** What both runs call errors are
*engine rejections*: every one carries a message the engine returns to
the persona (driver.go folds it into the turn summary as
`(failed: …)`, so the model sees it and moves on), and neither run
needed a single steer-and-retry for a malformed reply — the schema
families that troubled the earlier runs are absent here. Counts: 51 →
38 rejections (1.6% → 1.3% of acts+beats), and 429s 20 → 0
(factcheck3's were the token overlap; 19 recovered on the retry, one
needed both attempts). Family by family:
community:vote 33 → 20, post:attachContext 9 → 2, moderation:vote 2 →
3, rating:rate 1 → 1, comment:create 3 → 0, wiki:endorse 0 → 2 (new,
absolute 2). The one that grew is moderation:flag 3 → 10 while flags
themselves fell 71 → 23, so the flag *failure share* tripled — read
the messages and it is one family in both runs, the model reaching for
a community verdict as a self-label (`"spam" is a community verdict,
not an own-content warning…`, plus one `off-topic is not a self-label`
in relayrun): the engine rejecting a vocabulary error with an
explanation, more often per attempt because this cast flagged less and
tried the wrong verb harder. No fabric content, so no code hunt.

**Net for the thesis.** The relay fabric works as a measurement
instrument: the full fact-check loop runs on real sockets with the same
op mix and a lower error rate; cross-hub post delivery behaves exactly
as rendezvous promises; and the run prices what FakeNetwork donated —
456 attachment rows of which 0 crossed a hub, and 117 claim appearances
of which the real fabric grants 68. It also localizes ADR 0035's win:
attached context *does* federate on the wire, and how far it gets is a
question about where the reader's control-plane ears are, not about the
attachment mechanism. The fix is the client-side one ticket 03 already
named — subscribe the control-plane kinds on the hubs of the authors
you follow (the job the wantlist exists for) — which is pump/production
work rather than a relay change, and is the follow-up this ticket
leaves open. Two further open questions, both prompting rather than
substrate: get the cast to follow people (so coverage and replanning
become behavioral), and get `wiki.proposeMerge` cast at least once.

## Run log

- 2026-10-22 ~23:59: first launch booted the **fake** wire — the
  `./hyfsim` binary predated the relay config keys and yaml silently
  dropped `net:`. Caught via zero relay listeners in `ss`; binary
  rebuilt (`go build -o hyfsim ./cmd/hyfsim`), run dir wiped,
  relaunched. Relay mode then verified: 3 hub listeners, 95 established
  loopback connections. The rebuilt binary also records `net: relay` +
  pins in the run's run.yaml, so a resume is faithful (the old dump
  did not).
- Both LLM runs share one API token → mutual 429s (20 leaked into
  factcheck3, 6 into this one). Paused at turn 59; factcheck3 gets the
  clean air until it exits, then this run restarts **fresh** (turn-59
  429 residue not worth keeping).
- 59-turn fabric preview (report written at shutdown; all numbers below
  are from that preview, snapshot granularity 59 turns = one snapshot):
  - Hub ledgers: 73/45/8 stored; kind:1 15/4/0; kind:30007 1/1/0 —
    attachments published from two hubs reached their stores.
  - Coverage: 100% for every persona with follows (seed edges carry the
    seeded outbox fact); klara 0/0. Expect this to become interesting
    mid-run: LLM-originated follows arrive without outbox facts and
    will drag the ratio — the real measurement the 59 turns were too
    short for.
  - Cross-hub post sightings: 30 sighted pairs, 468 never, over 19
    crossing posts — sightings follow the seed follow graph; lag reads
    are snapshot-artifact (+56/+59) until the full run's snapshot
    cadence smooths them.
- 2026-10-23 03:48 launch: **compromised run, discarded.** The launch
  command was replayed (harness retry) while the first copy was alive —
  the in-chain pgrep printed a count but never gated — so a second
  copy booted on the same rundir and took the resume path (surviving
  log: seq 1 = "resume at turn 59" with a *re-fired* dan-home beat,
  i.e. it read the state checkpoint but not the first copy's unflushed
  event log). Two processes on one store set collided; the survivor
  ran to 3000 turns with an EMPTY follow graph — coverage 0/0 for all
  50 at exit, zero follow ops, 0/26,554 cross-hub sightings,
  grains-poison 0 appearances.
  - Still-valid numbers from it (they don't depend on follows):
    foreign attach rate 26/1000 turns vs factcheck3's 107/1000 (~4×
    suppression; own-hub attaching unaffected — 140 vs 103/1000, even
    higher); check-reach on posts that did spread 47/48 fluoride and
    24/25 5g; hub ledgers 1180/979/162 stored; zero act-level errors.
  - Cross-hub delivery/coverage/lag numbers from this run are
    **invalid** — follow-graphless by accident, not by fabric.
  - Repro test `TestRelayResumeKeepsFollowGraph` (pkg/hyfsim): a clean
    relay-mode resume KEEPS the follow set (total 1/1 → 1) and only
    loses the seeded outbox fact (reachable 0 — addressing
    re-converges on the next follow-set change). So 0/0 totals were
    collision damage, not resume behavior; factcheck3's numbers are
    unaffected (its 23:19 restart was fresh — its log opens with the
    seed block, never a resume line).
- 2026-10-23 07:50 relaunch: clean and guarded (`if pgrep; then REFUSE`),
  rundir wiped first; verified seed block at seq 1 (154 seeds), 200
  hub connections, no 429s. `## Answer` measures THIS run.
  Relaunch lesson recorded in personal memory (retry-replay of launch
  commands: guard with pgrep-as-gate, not pgrep-as-printout).
- 2026-10-23 11:51 exit: 3014 turns (cap 3000), zero 429s,
  report.md/metrics.json written; single-process freshness re-verified
  at exit (seq 1 = seed block, 18,097 events, no resets, no resume
  line) before any cross-hub number entered `## Answer`. Two wording
  corrections came out of the write-up and were applied here and to
  ADR 0035: the counted errors in both runs are engine rejections the
  persona is told about (not invisible failures), and every moderation
  rejection in both runs is one family — a community verdict used as a
  self-label.

## Comments

- 2026-10-23: the headline hole this ticket measured — 0 of 456 published
  attachments crossing a hub — is closed by **ticket 05**
  (`.scratch/relay-topology/issues/05-control-plane-graph-fanout.md`,
  ADR 0036): the control subscription is now planned onto the graph's hubs
  instead of defaulting to the pin.
- 2026-10-23, after ticket 05's re-run: the after-figure landed in
  `runs/relayfanout` — cross-hub attachment rows **0 → 5,904** of 12,716
  persona-rows, personas holding at least one **0/50 → 39/50**, claim
  check-reach **3/68 → 98/100**, control fan-out **1 hub → median 2
  (max 3)** per node, with post-side crossings unchanged (629 vs 714
  sighted pairs), which is the point: ticket 05 moved the control plane
  and nothing else. Full table in ticket 05's `## Answer`; the scripted
  version is green (`pkg/hyfsim/relayfanout_test.go`). What ticket 05
  deliberately leaves open — a hub outside the reader's graph, and rows
  naming a post the reader has never fetched — is **ticket 06**.
