# 01 — Harness core: worlds, scripted personas, event log

Status: implemented (reviewed)
Blocked by: (none)

## Goal

The substrate every later ticket builds on: a Go package + CLI that boots N
real v3 engines over `enginetest.FakeNetwork`, runs scripted (deterministic,
no-LLM) personas through real engine ops, and writes a complete JSONL event
log plus periodic world snapshots into a run directory.

## Design

- New package `backend/pkg/hyfsim/` (not under `pkg/v3` — it is a consumer
  of v3, never a dependency of it):
  - `world.go` — `World`: constructs N personas from a run config; each
    persona gets an `identity.Generate()` identity, a per-user SQLite store
    (`WithLocalPubkey` wired like the FFI root does), and an engine built
    from `module.Registered()` (full manifest — the same module set
    production runs, minus network-dependent composition like the relay
    host wiring; see Open questions).
  - `config.go` — the run config (YAML or JSON): personas (name, persona
    card, activity rate, quiet hours), scenario beats (scheduled injections
    with a kind + payload), run duration, turn budget, seed phase steps.
  - `driver.go` — the persona loop: per-persona turn scheduling (staggered
    by activity rate), turn execution = observe (feed/screen read) →
    decide (scripted for this ticket; LLM in ticket 02) → act
    (`engine.Handle`), with every request/response/error appended to the
    event log.
  - `eventlog.go` — append-only JSONL writer with fsync-on-snapshot;
    entries: turn start/end, op call (module, op, request, response,
    error, persona, wall time), scenario beat fired, snapshot marker.
  - `snapshot.go` — periodic (every K turns) world snapshot: per-persona
    feed top-N, trust-vector top entries, notification backlog count.
  - `persona.go` — persona state: identity, engine handle, rolling memory
    (bounded), last-turn bookkeeping.
- CLI `backend/cmd/hyfsim`: subcommands `run <config>` and `resume <rundir>`
  (resume = reload config + reopen stores + continue from the turn
  counter; persona identities persist via mnemonic in the run dir).
- Every engine action goes through `engine.Handle` — the same dispatch
  path the frontend uses. No direct repo writes except seeded state
  (follows, bootstrapping friendships), which uses the same store handles
  the engines own.

## Persona action surface

Generated at World construction from the actual op tables: for each
module in `module.Registered()`, instantiate, boot a throwaway engine (or
collect from the booted personas' engines), and read
`Handler.Operations()`. The driver holds `map[moduleID][]opName` and the
request schemas via `apidoc.OpsJSON` — the same reflection-based doc the
API generator uses, so the action space and its JSON shapes are derived,
never hand-copied.

## Acceptance criteria

1. `hyfsim run` with a 5-persona script config boots 5 engines on a
   FakeNetwork, runs the scripted turns to completion, and writes
   `events.jsonl`, `snapshots/`, and `run.json` (the config copy + final
   counters) into a run directory.
2. Posts created by one persona are visible in another persona's feed
   read through `post.feed` (proves the FakeNetwork wiring + follow
   scoping work at this composition level).
3. A scripted rating from persona B on persona A's post is ingested by
   A's engine (visible in A's notification store or trust update).
4. The event log replays: every `engine.Handle` call appears exactly once
   with request and response (or error).
5. `hyfsim resume <rundir>` after a SIGINT mid-run continues from the next
   turn counter with the same persona identities (same pubkeys) and the
   same stores (posts created before the interruption survive).
6. Kill-and-resume does not duplicate already-executed turns (turn counter
   checkpoint written before each turn's actions, or idempotent replay).
7. `go test ./pkg/hyfsim/...` covers: world boot with N personas, scripted
   turn execution, event log write/read, resume-after-shutdown, snapshot
   emission.

## Out of scope

- LLM calls (ticket 02), MCP tools (ticket 03), report metrics (ticket 02).
- Any change to `pkg/v3` itself. If a v3 change is needed to make the
  harness work, it becomes its own change with its own justification.

## Open questions

- Which modules need composition-root accommodation (like the FFI root's
  `relayhost` / `suggesthost`)? The full manifest's relay module resolves
  a sibling host; a sim engine has no real relays. Resolve by registering
  minimal stub hosts the same way the FFI root registers `relayHost{}` —
  the answer is "whatever the engine needs to boot Validate," discovered
  empirically, recorded in the ticket when found.
- swarm/media Bitswap host wiring on a no-network sim: same treatment as
  relayhost if Validate demands it.

## Test inventory

- `world_test.go`: boot 3 personas, assert engines alive, stores open,
  pubkeys distinct; shutdown cleanly closes all stores.
- `driver_test.go`: scripted persona performs create-then-feed; a second
  persona's feed contains the post after the follow seed.
- `eventlog_test.go`: write N events, read back, byte-equal round trip.
- `resume_test.go`: run 10 turns, shut down, resume, run 10 more; assert
  turn counter advanced, no turn IDs repeated, identity pubkeys unchanged.

## Comments

### Implementation notes (2026-10-17)

- Composition discovered empirically (the open question at the bottom
  resolved): the full standard manifest boots with (a) a relayhost
  sibling whose ConnectionManager has WSS marked unusable — never
  dialed; the FakeNetwork publisher is the actual wire — plus a real
  (unstarted) DeliveryQueue because rendezvous.Validate rejects a nil
  queue; (b) suggesthost deliberately NOT registered: post's resolution
  is optional and its absence is the documented feature-off state; (c)
  the media module with HTTP source only; (d) swarm.enabled=false
  pre-seeded per persona (the live e2e suite's idiom).
- The action-space generator rides apidoc.Generate over the live
  registry (actions.go) and validates every scripted op at config
  load — the drift guard.
- Rating propagation observation: a persona's rating lands in the
  author's Ratings store via kind:8801 ingest (ingestRating); the WoT
  peer matrix fills only through friendship-gated trust-share
  broadcasts (debounced). Overnight scenarios wanting propagated trust
  need seed friendships, not just follows.
- Event log asserts in tests: every act appears once with request and
  response; turn sequence strictly increasing across resume; beats
  never re-fire across resume (rebuilt from the log).

### Review outcome (2026-10-18)

Two-axis review (standards + spec) found and the fixes applied:

- Kill-mid-turn re-execution (AC6's real risk): the checkpoint now
  lands BEFORE each turn's actions, so a killed turn is skipped on
  resume instead of re-run — the cheap side of the contract given
  post.create is not idempotent. The same durability-before-side-
  effects rule closes the beat window: a beat's start marker goes into
  the log before its post goes through the engine, so a kill between
  them still counts the beat as fired.
- Dormant personas (spec's mid-run troll activation) were unreachable:
  PersonaConfig gained `dormant`, seeded into the driver on fresh
  runs; example.yaml now demonstrates activatePersona, and
  TestBeat_ActivatesDormantPersona covers the ordering.
- Swallowed errors fixed: resume's beat rebuild now fails loudly on a
  log read error (an empty rebuild would re-fire every beat);
  checkpoint write failures are logged as error events; snapshot feed
  read failures are logged (new "observe" event kind) so an empty
  feedTopIds is distinguishable from a failed read.
- Config validation hardened: unique beat IDs, beats must set exactly
  one of post/activatePersona, sub-millisecond durations rejected
  (JSON configs carry nanosecond counts — "3600" meant as seconds
  would silently end the run instantly), cfg.Validate also runs in
  PrepareRun for library callers, and the harness's own hardcoded ops
  (post.create, follow.add, post.feed) are checked against the
  registry at load like scripted ops.
- fsync added: checkpoint and snapshot temp files are synced before
  rename; the event log fsyncs at snapshot boundaries
  ("fsync-on-snapshot" from the design).
- CLI: `resume <dir> --max-turns N` now parses (same positional-first
  convention as run); always-nil error returns dropped from
  NewDriver/Driver.Run/BuildActionSpace call chains.
- Persona memory (Remember) was dead code — the driver now records a
  summary per turn, persisted by the next checkpoint.

Accepted deviations from the ticket text:

- The config copy is `run.yaml` (not `run.json`): configs are
  dual-format and YAML is the human-edited one; final counters live
  in state.json beside it.
- AC3's rating is driven by hand after the run, not from a static
  script: a script cannot know a post's ID before the author creates
  it. The overseer and ticket 02's LLM brains rate the same way —
  read the feed, then rate.
- Snapshot feed reads are engine Handle calls and are logged, but as
  "observe" events, not "act" — they are observations, and metrics
  must not count them as persona actions.
- Turn boundaries are EventTurn + EventAct pairs (start/end folded);
  no separate turn-end entry.
