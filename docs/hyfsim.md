# Hyfsim — the Hyfae simulator

`backend/pkg/hyfsim` + `backend/cmd/hyfsim`: a social simulation that runs
**the real engine** — every persona is a real account on a real hyfae
instance, every action goes through the same `engine.Handle` path a user's
client would call. Nothing is stubbed; the network plane, store, WoT and
moderation code under test is the shipped code. This is where evidence
about ranking, moderation, and network resilience comes from when unit
tests are too small.

## The shape

- **Personas** (`Config.Personas`): unique, filesystem-safe names (they
  name store directories). Each has a **card** (who they are), an
  **activity rate**, and either a **script** (deterministic module-op
  turns — the scripted shape) or an **LLM brain** (personas without a
  script decide through the LLM; see below).
- **Turns and beats**: the driver advances personas turn by turn against a
  real or virtual clock (`ClockRealTime` / `ClockVirtual`); scenario
  **beats** are scripted world events that fire at configured offsets.
- **Run directory**: identities, config copy (`run.yaml`), event log,
  state. Persona mnemonics are persisted into `state.json` so a resume
  restores the same pubkeys.

## Commands

```
hyfsim run      <config.(yaml|json)> [--rundir DIR] [--max-turns N] [--mcp]
hyfsim resume   <rundir> [--max-turns N]
hyfsim serve    <rundir>
hyfsim trace    <rundir>
hyfsim annotations <rundir> [--out FILE]
hyfsim compare  <control-rundir> <treatment-rundir> [--out DIR]
hyfsim architectures <rundir>
hyfsim gennet   [--red N] [--blue N] [--bridges N] [--m M] [--homophily F] [--seed S] [--out FILE]
```

Run from `backend/`: `go run ./cmd/hyfsim run cmd/hyfsim/example.yaml`.

- **run** boots a fresh world from a config. **resume** continues an
  interrupted run — same identities, continued turn counter, and beat
  bookkeeping rebuilt from the event log so a beat that already fired never
  fires again. This is the path the overnight overseer's
  fix-rebuild-restart loop depends on.
- **serve** is resume plus the **MCP overseer** over stdio, paused at
  attach so the overseer can inspect before continuing. The overseer
  instructions live in `backend/cmd/hyfsim/oversight.md`; its tools read
  live state (`status`, `feed(user)` — a persona's feed exactly as the
  engine returns it, the ground truth for visibility questions — `trust`,
  …) and queue controls that the run loop itself applies.
- **compare** runs the experiment harness: `ExperimentControls`
  (e.g. `moderationEffects`) switch named mechanisms off in the treatment
  run, and the comparison reports what the mechanism was responsible for.
- **gennet** generates adversarial network topologies (red/blue camps,
  bridges, homophily) as configs.
- **architectures / trace / annotations** are the analysis side: topology
  views, replay traces, and labeled annotations over a run.

## LLM personas and the bridge

A persona without a `script` decides through an **LLMBrain**: each turn's
prompt is built from the persona card, memory, and the current feed
observation; the model returns one action from the run's action space under
an advisory-output contract (**retry-then-idle** — the driver owns
dispatch, so nothing the model says bypasses `engine.Handle`).

`backend/cmd/llmbridge` is a translation layer for credentials that speak
Anthropic Messages on one surface and OpenAI-shaped `chat.completions` on
another: the sim POSTs OpenAI-shaped requests, the bridge re-asks upstream
with the same credential in the shape that surface honors. Without it, a
token-mismatched gateway counterfeits as the all-idle code failure. Set the
`llm` section in the config (see `example.yaml`'s commented block) and the
token env (`E_INFRA_API_TOKEN` for the CERIT gateway).

## Scenario configs (`backend/cmd/hyfsim/*.yaml`)

- `example.yaml` — the annotated starting point (scripted personas + the
  LLM/registry surfaces commented in).
- `np-*.yaml` — the adversarial network-pull suite: bias, faults,
  harassment, moderation, radicalization, spread.
- `relay*.yaml` — relay resilience scenarios (faults, fanout, failover,
  resume).
- `factcheck*.yaml`, `fame*.yaml`, `overnight*.yaml` — the long campaigns
  whose reports live in `backend/runs/` (e.g. `runs/overnight-campaign/`).
- `budgets.yaml` — the background-admission budgets the pacer work pinned.

Labeling of generated content is guided by
`.scratch/hyfsim/overnight-campaign-labeling-prompt.md`; the campaign's
open issues live in `.scratch/hyfsim/issues/`.

## Running your own

```sh
cd backend
go run ./cmd/hyfsim run cmd/hyfsim/example.yaml          # scripted smoke
go run ./cmd/hyfsim run np-harassment.yaml --max-turns 40
go run ./cmd/hyfsim resume <printed run dir>             # after an interruption
go test -tags sqlite_fts5 -p 1 ./pkg/hyfsim/             # the harness suite
```

Outputs land in the run directory under `backend/cmd/hyfsim/runs/` (or your
`--rundir`); campaign reports are written as markdown (`report.md`) — see
`backend/runs/overnight-campaign/report.md` for the current shape of the
evidence these runs produce.
