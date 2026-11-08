# hyfsim — overnight social simulation over the real codebase

Status: confirmed by the user (grilling rounds 1–2 closed).

## The problem

The v1 testbench failed because it reimplemented the system it claimed to
test — `backend/pkg/testbench` imports zero `pkg/v3` packages and runs the
abandoned v1 service layer. Unit tests cover single-module contracts; nothing
exercises the *social* behavior of the whole stack — feeds under real rating
traffic, WOT drift over hundreds of interactions, flag propagation,
disinformation suppression, echo-chamber formation. The only way to observe
those is to run many users against each other over time.

## The design in one sentence

A Go binary (`backend/cmd/hyfsim`) that boots N real v3 engines (one per
persona, per-user SQLite, `enginetest.FakeNetwork` as the wire), drives each
persona with an LLM via the CERIT OpenAI-compatible API, and produces a
morning report with named social metrics — while an MCP server surface lets
a Claude instance (the overseer) inspect and steer the running world.

## Settled decisions (from the grilling)

1. **Pure-Go loop, API-call personas.** The overnight run needs zero Claude
   instances. The harness owns the loop; each persona turn is one LLM API
   call. The 3-instance limit constrains only interactive sessions.
2. **CERIT API** (`https://llm.ai.e-infra.cz/v1/`, OpenAI-compatible,
   Bearer token, **4 concurrent requests per account** — the harness needs
   a semaphore). Persona brain: the `mini` alias (gpt-oss-120b), configurable
   per run. The overseer is a Claude instance over MCP (user's call: Claude
   can implement fixes mid-run when something breaks).
3. **LLM output is advisory.** Strict JSON action schema; on parse failure
   or unknown op, one retry with the error echoed, then the persona idles
   that turn. The action space is generated at startup from the engine's
   actual registered ops (`module.Registered()` → Operations()), so it can
   never drift from the real surface.
4. **Restartability.** A fixed-and-restarted harness must resume the run:
   per-persona SQLite files persist all engine state; a turn-counter
   checkpoint plus persona memory files carry the rest. `hyfsim resume
   <rundir>` costs minutes, not the run.
5. **Scenario content, two axes.** Contested opinions with no right answer
   (distro wars, systemd, typing holy wars) test echo-chamber risk;
   verifiably-false seeded claims test suppression. Earnest-believer
   personas (likeable, sincere, wrong) make the disinfo axis hard on
   purpose. Persona mix ≈ 22: 10 ordinary across 2–3 interest clusters, 3
   heavy curators, 2 drive-by accounts, 1 troll cluster of 3 (spam +
   endorsement ring, activates mid-run), 1 expert, 2 earnest believers,
   1 bridging persona following both sides.
6. **Morning report metrics** (the acceptance criteria for the scenario):
   - *Perspective retention*: per contested topic, per persona, the share
     of on-topic feed posts from the opposing stance. Echo chamber =
     collapse toward 0.
   - *Disinfo reach decay*: per seeded false claim, feed-reach over time
     vs first trusted flag.
   - *Collateral damage*: earnest believers' legitimate posts not
     over-suppressed once their disinfo is flagged.
   - Plus system invariants and per-persona morning feeds.
7. **Overseer levers** (MCP tools, same surface for interactive use):
   read (status/snapshot, feed, trust, labels), inject (scenario events),
   steer (persona parameters). The overseer never patches harness code
   live — trivial fixes are implemented, rebuilt, and the run resumed;
   complicated ones wait for the user.
8. **Run shape.** ~8h default, staggered activity, quiet hours, seed phase
   (follows + bootstrapping ratings) then main phase with scheduled
   scenario beats. One YAML/JSON run config; run directory holds config,
   JSONL event log, snapshots, report. Reproducible given the config and
   model outputs.

## Evaluation modes and evidence boundaries (2026-11-08)

The harness now separates workload generation from controlled comparison:

- **Real-time** (`clock: real`, the default): concurrent LLM turns and
  wall-clock beats. This is the soak/integration mode; API latency and relay
  background services intentionally remain part of the experiment.
- **Virtual-time** (`clock: virtual`): sequential turns with `maxTurns` and
  `atTurn` beat timing. A fresh virtual run requires an explicit turn bound;
  wall-clock `duration` is not its stop condition.
- **Replay** (`replayFrom: <run-or-trace>`): the last dispatched action of each
  source turn, source identities and scenario beats run sequentially in their
  recorded global-turn order. Replay never makes an LLM call and never applies
  forcing/deduplication a second time. `trace.json` is written at run end or by
  `hyfsim trace <rundir>`.

A replay override can set `controls.moderationEffects` or the relay transport.
The control is a real engine operation. `hyfsim compare <control> <treatment>`
requires byte-equivalent turn and beat traces and writes paired matched-turn
metrics into a separate directory; independently generated LLM runs are not
accepted as counterfactual controls. Before/after flag splits without such a
comparison remain observational and confounded by age, rotation and read state.

Every panel keeps its read evidence at that instant: attached-check identity
and tier, blur, and per-viewer moderation verdicts. New check reach is derived
only from these contemporaneous `feedEntries`; legacy top-ID-only observations
are `unmeasuredAppearances`, never inferred positives. Reports distinguish
impression and unique-viewer reach and include sighting/checked-exposure turns.
Empty or underpowered shares are null/low-power rather than numerical zero.

Organic posts can enter the same metrics only through independent review.
`hyfsim annotations <rundir>` exports organic creates; a reviewed version 1
`annotations.json` sidecar supplies topic/stance/claim IDs, annotator and
rubric. The report validates IDs against the scenario registries and preserves
scenario/offline provenance. Persona-authored self-classification is not used.

`provenance.jsonl` records source/config identity, clock, replay mode and
sampling parameters for each execution leg. LLM response events carry the
provider-returned model identity when supplied. Checkpoints include forcing
cadences and flag/vote/repost histories, and the report's intervention census
breaks forced/coerced/deduplicated workload down by persona. Regeneration never
replaces an existing report: timestamped `*-reregenerated-*` pairs plus
`reports.jsonl` identify every generator version and output.

## Out of scope

These experiments do not establish human behaviour, persuasion, moderation
correctness or UI usability. They do not yet exercise the Flutter client,
public-internet relay conditions, or the full Bitswap/P2P media tier. Relay
runs use the real loopback WebSocket stack; separately controlled relay
scenarios cover selected faults and migration without claiming internet scale.
External noncompliant peers require their own protocol/security fixtures.

