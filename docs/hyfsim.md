# Hyfsim — the Hyfae simulator

`backend/pkg/hyfsim` and `backend/cmd/hyfsim` run social scenarios against
**real engine instances**. Every persona has an engine, identity, and store;
actions pass through the same `engine.Handle` path as client operations.
Network infrastructure can be an in-memory test fabric or real loopback
relays, so a scenario's transport setup must be stated explicitly.

For the principal findings and what they do not prove, read
[evaluation.md](evaluation.md).

## Model

- **Personas** have unique filesystem-safe names, a card, an activity rate,
  and either a deterministic **script** or an **LLM brain**.
- **Turns** schedule persona actions; **beats** schedule world events such as
  campaign waves, activation, faults, or institutional vouches.
- **Clocks:** real wall time for soak behavior or virtual time for a bounded
  turn horizon.
- **Controls:** named switches such as `feedRank` and `moderationEffects`
  define treatment arms. They are experiment configuration, not secret
  scenario-specific ranking tweaks.
- **Run directory:** identities, `run.yaml`, event/trace data, state,
  snapshots, provenance, and generated reports. Persisted persona mnemonics
  restore the same pubkeys on resume.

## Commands

```text
hyfsim run <config.(yaml|json)> [--rundir DIR] [--max-turns N] [--mcp]
hyfsim resume <rundir> [--max-turns N]
hyfsim serve <rundir>
hyfsim trace <rundir>
hyfsim annotations <rundir> [--out FILE]
hyfsim compare <control-rundir> <treatment-rundir> [--out DIR]
hyfsim habitability <rundir>... [--out FILE] [--pileon N] [--retreat-window T]
hyfsim architectures <rundir>
hyfsim gennet [--red N] [--blue N] [--bridges N] [--m M] [--homophily F] [--seed S] [--out FILE]
```

Run through Go from `backend/`, for example:

```sh
go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/example.yaml
```

- **run** starts a fresh world.
- **resume** restores identities, turn/beat bookkeeping, and checkpointed
  state without deliberately refiring completed beats.
- **serve** resumes under the MCP overseer over stdio, initially paused.
  Overseer tools and operating rules are in `cmd/hyfsim/oversight.md`.
- **trace / annotations / architectures** inspect runs and generate analysis
  artifacts.
- **compare** evaluates named experiment controls between run directories.
- **habitability** computes visibility/hostility/silence/retreat readouts.
- **gennet** generates red/blue/bridge social topologies.

The default run directory is `runs/<config-basename>-<timestamp>` relative to
`backend/`. Use `--rundir` for reproducible names and never overwrite a
preserved evidence directory.

## LLM personas

A persona without a script asks the configured OpenAI-compatible endpoint for
an action. The driver validates and dispatches the result through the real
engine; malformed or rejected actions do not bypass module rules. Retry,
idle, and intervention behavior is recorded in the run.

The example's commented `llm` block shows the CERIT configuration. Empty
`baseUrl` and `apiKeyEnv` fields default to that endpoint and
`E_INFRA_API_TOKEN`; set the token when using it and edit the YAML for another
provider. `backend/cmd/llmbridge` can
translate between OpenAI-shaped `chat.completions` and Anthropic Messages for
credentials that require different surfaces.

LLM output is part of the experiment, not an independent semantic annotator.
Unannotated organic content is excluded from topic/claim metrics rather than
being assigned invented labels.

## Scenario map

- `example.yaml` — short annotated scripted starting point; no model required.
- `np-*.yaml` — adversarial network-pull scenarios.
- `relay*.yaml` — relay fault, fanout, failover, and resume scenarios.
- `budgets.yaml` — background-admission and resource-budget scenarios.
- `verenia-*.yaml` — influence-operation ladder, two-arm comparisons,
  late-burst, seed-stability, and remedy experiments.
- Older `factcheck*.yaml`, `fame*.yaml`, and some overnight configurations
  include retired product surfaces. They are historical evidence and must
  not be presented as current feature demonstrations.

The flagship pre-registration and full results are linked from
[evaluation.md](evaluation.md#simulation-method).

## Run and inspect

```sh
cd backend

# Short scripted smoke; writes a new explicit run directory.
go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/example.yaml --rundir runs/reviewer-smoke

# Harness tests, including scenario/config/replay behavior.
go test -tags sqlite_fts5 -p 1 ./pkg/hyfsim/

# Inspect an existing run.
go run -tags sqlite_fts5 ./cmd/hyfsim trace runs/reviewer-smoke
go run -tags sqlite_fts5 ./cmd/hyfsim annotations runs/reviewer-smoke
```

Full Verenia runs use external model calls, hours of wall time, and large
artifacts. Their commands and credential caveat are in
[evaluation.md](evaluation.md#reproduce-the-evidence). Record source revision,
config hash, model, arm, seed, clock, turn range, resumes, rejected actions,
and any content-label coverage when citing a result.

Reports are generated as `report.md` with companion metrics and provenance.
Resume/report incidents in older runs are documented in the results log; if a
run has regenerated metrics, use the exact artifact named by that record.
