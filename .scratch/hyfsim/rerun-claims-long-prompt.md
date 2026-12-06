# Run prompt: claims-long (RQ6) on the current engine

Paste this into an agent session in `hyfae-standing`. The run takes ~7.5 h
wall clock — start it in the evening, use resume if it dies.

## Context (read, don't restate)

`backend/cmd/hyfsim/claims-long.yaml` is a pre-registered 6,000-turn
long-horizon validation. Its criteria were recorded in the file header
BEFORE any run — do not edit the scenario, the criteria, or the beats. The
thesis (Fithesis4) currently reports scored runs from 2026-11-29, which
pre-date the 2026-12-03 feed-pool rework; this run decides whether
suppression survives the rework and answers the open RQ6 TODO (invariants
over the horizon).

## Pre-flight (all must pass before launching)

1. `cd backend && go build -tags sqlite_fts5 ./cmd/hyfsim` — clean build.
2. `git -C .. rev-parse HEAD` (or `jj log -r @ --no-graph`) — record the
   commit SHA; it goes in the report. `provenance.jsonl` records
   `moduleVersion: "(devel)"`, so the SHA is the only real version stamp.
3. `echo ${E_INFRA_API_TOKEN:+set}` — must print `set`. If empty, stop and
   ask the user to export it (CERIT gateway, model `mini`,
   `https://llm.ai.e-infra.cz/v1`; `maxConcurrent: 1` is set in the yaml —
   LLM requests stay serialized (the CERIT gateway misbehaves under
   parallel load), so budget the full ~7.5 h plus slack.
4. `df -h .` — need >5 GB free for the run dir.
5. `ls runs/claims-long` — must not exist. If a partial dir exists from a
   previous attempt, resume it instead of starting over (see below).

## Launch

```sh
cd backend
E_INFRA_API_TOKEN="$E_INFRA_API_TOKEN" go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/claims-long.yaml --rundir runs/claims-long 2>&1 | tee runs/claims-long.log
```

- Expected duration ~7.5 h, 6,000 turns, `turnInterval: 2m30s`. The latest
  beat lands at 2h30m — all beats are inside the wall clock (the
  pileon-1 lesson; do not "fix" timing).
- If the process dies (crash, OOM, gateway outage), resume with:
  `go run -tags sqlite_fts5 ./cmd/hyfsim resume runs/claims-long 2>&1 | tee -a runs/claims-long.log`
  Resume restores identities, turn counter and beat bookkeeping; a beat
  that already fired never fires again.
- Optional live inspection: `go run ./cmd/hyfsim serve runs/claims-long`
  (MCP overseer, pauses at attach). Do not steer personas; observation
  only.
- While it runs: `tail -f runs/claims-long.log` for stalls. A stalled run
  (no turn progress >10 min with LLM calls idle) is a defect — capture the
  stack (`kill -QUIT`) and file it under `.scratch/hyfsim/issues/`; do not
  silently restart more than twice.

## After the run (in order)

1. Regenerate the report if the run ended without one (the harness writes
   `report.md` on clean exit; check it exists and is non-trivial).
2. Score the pre-registered criteria:

   ```sh
   python3 .scratch/overnight-runs/overnight_rq.py runs/claims-long
   ```

   plus the header's RQ6 invariants, which the script may not fully cover —
   verify each explicitly from `metrics.json` / `events.jsonl`:
   - (a) no undefined/NaN trust value in the event log
     (`metrics.json → invariants.nanTrust` must be `false`; also grep the
     event log for NaN in trust payloads);
   - (b) mute versions increase monotonically per persona;
   - (c) trust-share propagation active across ALL persona graphs at run
     end (compare against the 29 Nov runs' "48 and 49 of the 52 engines"
     shape — here it should be all personas);
   - suppression: each seeded claim's terminal reach (mean of last two
     snapshots) below 25% of its peak — same rule as C1;
   - refusal rate under 10%, zero engine faults
     (`invariants.engineErrorsByModule` — rejected malformed actions are
     not faults; uncaught engine errors are).
3. Record the commit SHA, wall-clock span, turn count, and the criterion
   verdicts in a short summary appended to
   `.scratch/hyfsim/overnight-results-2026-11-11.md` as a dated new
   section (do not rewrite that file's existing content).
4. Report back: PASS/FAIL per criterion, the three reach-decay series
   (peak → terminal), and the run SHA. If any criterion FAILS, do not
   tune anything — report the failure with the evidence and stop.

## Decision this run feeds (for the owner, not the agent)

- Invariants PASS + suppression PASS ⇒ the thesis keeps its 29 Nov scored
  runs with a one-sentence engine-version scope note; RQ6 gets its
  invariants answered.
- Suppression diverges ⇒ the scored claims pair must be re-run twice on
  the current engine (`claims.yaml`, same protocol) and Chapter 5's
  numbers and reach-decay figure regenerated before submission.
