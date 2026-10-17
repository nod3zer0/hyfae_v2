# 03 — MCP server: inspection + steering for the Claude overseer

Status: open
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
