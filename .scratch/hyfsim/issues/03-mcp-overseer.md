# 03 — MCP server: inspection + steering for the Claude overseer

Status: implemented (reviewed)
Blocked by: 01

## Goal

Expose the running world over MCP (stdio) so a Claude instance — the
overnight overseer, or the user interactively — can read the world,
inject scenario beats, and steer personas. Includes the checkpoint/resume
hardening the overseer's fix-then-restart workflow depends on.

## Design

- `mcp.go` — MCP server over stdio using
  `github.com/modelcontextprotocol/go-sdk`; launched by `hyfsim run
  --mcp` (or `hyfsim serve <rundir>` for attach-to-existing). Tools are
  thin wrappers over the World's read paths and the driver's control
  surface:
  - `status` — run config, turn counter, wall-clock phase, per-persona
    last-action summary.
  - `feed(user, limit)` — a persona's feed as the engine returns it.
  - `trust(user)` — a persona's trust vector (top entries).
  - `labels(target)` — label store state for a post/person target: who
    labeled, what value, trusted/untrusted verdict per this world's
    flagThreshold.
  - `narrative(sinceTurn)` — the event log since a turn, compacted
    (counts by module/op, errors, notable social events).
  - `inject_scenario(beat)` — append a scenario beat (the same config
    shape) to fire on the next scheduling tick.
  - `steer_persona(user, patch)` — adjust activity rate, stance
    emphasis, memory note ("you've been arguing a lot; ease off").
  - `pause`/`resume_run` — stop between turns for inspection.
- Overseer workflow (the user's constraint: max 3 instances, Claude as
  overseer because it can implement fixes): the overseer instance runs
  `hyfsim` with MCP, watches via `status`/`narrative`/`feed`, steers via
  the tools, and when something breaks — deliveries stop, echo chambers
  form, mass-blocking — implements the fix, rebuilds, and resumes the run
  from the checkpoint. Fixes needing the user's judgment are staged as
  changes with a written report for the morning.
- `oversight.md` — the overseer's instruction sheet (a prompt): what the
  metrics mean, what healthy looks like, what the levers do, when to fix
  vs report. Kept in the repo so the user can tune it without recompiling.
- Checkpoint hardening: turn-counter + persona memory written durably
  before each turn's actions (already partly ticket 01's resume contract);
  this ticket verifies the overseer's kill-rebuild-resume loop end to end.

## Acceptance criteria

1. `hyfsim run --mcp <config>` starts the MCP server over stdio alongside
   the run; a client (the go-sdk's own client in tests) can list tools.
2. `status`, `feed`, `trust`, `labels`, `narrative` return live data from
   a running world (asserted against a scripted small run in tests).
3. `inject_scenario` fires the beat on the next tick and it appears in
   the event log; `steer_persona` changes take effect on the persona's
   next turn and are logged.
4. `pause` stops turn advancement; `resume_run` continues.
5. Kill (SIGKILL) mid-run, rebuild the binary, `hyfsim resume <rundir>`:
   run continues from the checkpoint, no duplicate turns, persona state
   (memory, identity) intact — the overseer's restart loop, tested
   end-to-end.
6. `oversight.md` exists and documents every tool with guidance.
7. `go test ./pkg/hyfsim/...` green with no network access (LLM mocked;
   MCP exercised over an in-memory stdio pair or the SDK's test
   transport).

## Out of scope

- Any automated fixing by the harness itself (the overseer is Claude).
- Remote/HTTP MCP transport (stdio only).
- Frontend involvement.

## Test inventory

- `mcp_test.go`: server boots, tool list, each read tool against a
  scripted world, inject_scenario effect, steer_persona effect,
  pause/resume.
- `resume_e2e_test.go`: the SIGKILL-rebuild-resume loop (kill via
  process boundary or in-proc shutdown+reopen), no duplicate turns.
- `oversight_test.go`: the doc file parses (markdown lint is enough;
  the real check is the overseer session itself).

## Implementation notes (2026-10-18)

- mcp.go builds the server with go-sdk v1.8.0 (`mcp.AddTool` with
  typed input structs; JSON Schema inferred from struct tags). All
  nine tools registered: status, feed, trust, labels, narrative,
  inject_scenario, steer_persona, pause, resume_run. Reads return
  JSON text content; tool-level errors return IsError results the
  model can read and correct (unknown persona, invalid beat, queue
  full).
- Every read goes through the live world: feed/labels call the
  persona's own engine via ActJSON (post.feed, moderation.postLabels,
  moderation.personFlags), trust reads the persona's own self-vector,
  narrative compacts the on-disk event log (counts by kind and
  module.op, every error, beats fired, steers applied, LLM token
  totals — keyed by the last turn seen so the overseer can poll
  incrementally). The feed read is logged as an observe event marked
  `mcp: true` so the morning report's audit trail includes what the
  overseer looked at.
- Control surface is channel-drained: InjectBeat and Steer validate
  their input against the same rules a config beat/persona obeys
  (validateBeat reused; steer rate range and non-empty check; beat ID
  collision check against config beats AND already-fired beats) and
  enqueue on buffered channels the run goroutine drains each tick —
  the MCP server never mutates run state directly, so no lock
  ordering with the run loop. Pause is a flag plus a
  close-and-replace broadcast channel; the loop blocks between sweeps
  (in-flight turns finish).
- inject_scenario takes a model-friendly wire shape (AtMs
  milliseconds; 0 = next tick, stamped with the current elapsed so
  fireBeats fires it immediately) — not the raw Beat, whose At is a
  time.Duration and would JSON-encode as nanoseconds.
- CLI: `hyfsim run <config> --mcp` (config-first per the established
  positional convention — the ticket's `run --mcp <config>` ordering
  cannot parse under Go's flag package) and `hyfsim serve <rundir>`
  (resume + auto-pause at attach so the overseer inspects before
  continuing). In MCP mode stdout carries JSON-RPC only; all human
  output moves to stderr.
- oversight.md (cmd/hyfsim/) is the overseer prompt: every tool with
  guidance, what healthy looks like, the steer-vs-fix-vs-report
  decision rule, and the constraints (max 3 instances, 4-concurrent
  LLM budget, never edit the run dir by hand).
- Tests: mcp_test.go (tool list; read tools against a finished
  scripted run with a hand-driven rating+flag so trust/labels have
  material; live control-tools test covering inject fire + duplicate
  rejection, steer + logging, pause freezing the turn counter,
  resume continuing); resume_e2e_test.go (builds the real CLI,
  SIGKILLs the subprocess mid-run, resumes in-process, asserts no
  duplicate (persona, turn) acts, each beat fired exactly once,
  TurnsDone monotonic, mnemonics unchanged); oversight_test.go (the
  doc names every tool). CLI stdio path smoke-verified by hand
  (initialize handshake, tools/list, tools/call status).
- narrative's sinceTurn semantics: 0 (or below) = whole log — beats,
  seeds and resume markers live at turn 0 and must not be filtered;
  a positive sinceTurn means strictly-after. (Found by the tests
  themselves: the first draft filtered `Turn <= sinceTurn`, which
  dropped every beat and seed.)

## Review outcome (2026-10-18)

Two-axis reviewed (standards + spec subagents). All findings fixed
or recorded below:

- steer_persona stance emphasis was missing (spec, the third lever):
  implemented — Steer gains Stances (topic → stance), validated
  against the topic registry at steer time, merged into the config
  copy, logged in the steer event detail, and checkpointed.
- Steered activity rates (and, with the fix above, stances) did not
  survive the overseer's own kill-rebuild-resume loop: applySteers
  mutated the in-memory config copy but a restart reloads run.yaml.
  Fixed — SteeredRates/SteeredStances ride the checkpoint and
  NewDriver reapplies them on resume; applySteers saves the
  checkpoint immediately (a rate-0 steer stops the persona, which
  stops the turn cadence that would otherwise persist it).
- status was thin on run config (spec): gained turnInterval and
  snapshotEvery (with the same defaults the loop applies — one
  shared pacing() helper).
- inject_scenario's atMs parameter was scope creep AND wrong
  (injected beats fire unconditionally on the next drain, so the
  advertised delay never happened): removed — injections always fire
  next tick, matching the spec's contract.
- Duplicate-ID injection race: two rapid same-ID injections could
  both pass the collision check (fired only learns the ID at fire
  time). Fixed — InjectBeat tracks queued IDs (injectIDs).
- fireBeats' doc comment was corrupted by an edit (duplicated tail
  glued mid-line): rewritten.
- Convention cleanups (standards): mcp.go tool errors now carry the
  package's `hyfsim:` prefix; Paused/isPaused duplication collapsed
  into one method; the tool-name list is declared once
  (OverseerToolNames) and shared by the tool-count test and the
  oversight-doc drift guard; validateBeat's registry maps are built
  once per validation pass (beatRegistries) instead of per beat;
  jsonInt replaced with strconv.FormatInt; labels with an explicit
  unknown viewer errors instead of silently substituting the first
  persona; test helpers renamed (callTool, callToolJSON, toolText).

Accepted deviations from the ticket text:

- `hyfsim run --mcp <config>` parses as `hyfsim run <config> --mcp`:
  Go's flag package stops at the first positional, and the CLI's
  documented convention is config-first (same shape as `go test <pkg>
  -flags`).
- serve auto-pauses at attach (the ticket said only
  "attach-to-existing"): deliberate — the overseer inspects before
  letting a resumed run continue; documented in oversight.md.
- feed tool logs an observe event per call (`mcp: true`): not asked
  for, kept — the morning report's audit trail should include what
  the overseer looked at, same as any persona's reads.
- The tests exercise the server over the SDK's in-memory transports;
  the stdio path (run --mcp, serve) was smoke-verified by hand
  (initialize handshake, tools/list, tools/call) — AC1's "a client
  can list tools" is covered by the in-memory client, which shares
  the server code the stdio transport drives.
