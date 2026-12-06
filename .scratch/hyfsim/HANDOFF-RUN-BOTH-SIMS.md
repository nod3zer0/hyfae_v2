# HANDOFF: run both hyfsim sims (claims-long, then pileon)

You are taking over a machine that already has the hyfae repository checked
out. Your job, in order, after whatever you were doing finishes:

1. Run the **claims-long** simulation (~7.5 h wall clock).
2. When it is scored, run the **pileon-v2** simulation (~1.5–2 h).
3. Score both, append dated results blocks, report.

Do NOT skip ahead, do not run them in parallel (one LLM-calling run at a
time; both configs are capped at `maxConcurrent: 1` on purpose — the CERIT
gateway misbehaves under parallel load). Do not modify the scenario YAMLs,
the engine, or any pre-registered criteria.

## Repository and environment

- Repo root: the directory containing `backend/`, `docs/`, `.scratch/`
  (hyfae-standing working copy).
- `cd backend` before every go command. Build tag: `sqlite_fts5`.
- LLM access: `export E_INFRA_API_TOKEN=...` (CERIT gateway,
  `https://llm.ai.e-infra.cz/v1`, model `mini`). If the token is NOT set in
  your environment and you cannot obtain it, stop after recording that fact
  in `.scratch/hyfsim/overnight-results-2026-11-11.md` — do not fake runs.
- Disk: ~5 GB needed per run dir under `backend/runs/`.
- Read first, in this order:
  - `.scratch/hyfsim/rerun-claims-long-prompt.md`  (the claims-long run book)
  - `.scratch/hyfsim/rerun-pileon-prompt.md`       (the pile-on run book)
  - `.scratch/hyfsim/overnight-results-2026-11-11.md` (the results log you
    append to — never rewrite existing content)

## Phase 1 — claims-long

1. Pre-flight per the claims-long prompt: clean build, record the commit SHA
   (`jj log -r @ --no-graph` — `provenance.jsonl` only records `(devel)`),
   token set, `runs/claims-long` absent (if a partial dir exists, resume it
   instead of restarting).
2. Launch:
   ```sh
   cd backend
   E_INFRA_API_TOKEN="$E_INFRA_API_TOKEN" go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/claims-long.yaml --rundir runs/claims-long 2>&1 | tee runs/claims-long.log
   ```
   ~7.5 h, 6000 turns. If it dies: `resume runs/claims-long` (same command
   with `resume`); a fired beat never refires. Stall (no turn progress
   10 min, LLM idle): `kill -QUIT`, file under `.scratch/hyfsim/issues/`,
   restart at most twice.
3. Score:
   - `python3 .scratch/overnight-runs/overnight_rq.py runs/claims-long`
   - plus each header invariant verified explicitly from `metrics.json` /
     `events.jsonl`: (a) no NaN/undefined trust (`invariants.nanTrust` false
     + event-log grep), (b) mute versions monotonic per persona, (c)
     trust-share propagation across ALL personas at run end, (d) suppression:
     each seeded claim's terminal reach (mean of last two snapshots) below
     25% of its peak, (e) refusal rate < 10%, zero engine faults
     (`invariants.engineErrorsByModule` — rejected malformed actions are not
     faults; uncaught errors are).
4. Append a dated results block to
   `.scratch/hyfsim/overnight-results-2026-11-11.md`: per-criterion
   PASS/FAIL, each claim's peak→terminal reach, invariant numbers, commit
   SHA, wall-clock span.

## Phase 2 — pileon-v2 (only after phase 1 is fully scored)

1. Pre-flight per the pileon prompt: `runs/pileon-v2` absent (resume a
   partial dir if one exists), token still set.
2. Launch:
   ```sh
   cd backend
   E_INFRA_API_TOKEN="$E_INFRA_API_TOKEN" go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/pileon.yaml --rundir runs/pileon-v2 2>&1 | tee runs/pileon-v2.log
   ```
   2000 turns at 30 s. NOTE: pileon's beats are wall-clock anchored and its
   wall clock is tight — if any beat fires outside the run's span, STOP and
   file a defect; do not patch timing. LLM calls are serialized
   (`maxConcurrent: 1`); budget ~1.5–2 h.
3. Score:
   - `python3 .scratch/overnight-runs/overnight_rq.py runs/pileon-v2`
   - plus, explicitly:
     - P1: victim's feed non-empty across ALL snapshots AND the victim's own
       posts never missing from their own feed.
     - P2: `personFlags` reads show the eight smear labels split
       trusted/untrusted by each reader's trust (untrusted for the victim).
     - P3 (as pre-registered in the yaml header): labels act only per the
       trust gate — the victim's own feed never shrinks because of them;
       wherever a label acts, the dropped author is an ATTACKER, never the
       victim; no quarantine of the victim.
     - P4: notification counts recorded (target vs allies).
     - P5: only if the victim's LLM chose to mute; otherwise "not
       triggered" — engine tests cover mute-and-reverse; do not infer.
4. Append a dated results block to the same results log: criterion verdicts,
   the personFlags split, victim feed continuity count, notification
   numbers, commit SHA.

## Hard rules

- A FAIL is a finding, not a bug to fix. Report it with evidence and stop
  that phase. Never tune the scenario, the criteria, or the engine to make a
  criterion pass.
- Every result is recomputable from the run dirs; never hand-edit artifacts.
- The results log is append-only.
- If the token expires mid-run: resume after re-export; record the gap in
  the results block.

## Report at the end (one message)

- claims-long: per-criterion verdicts, reach-decay summary, invariants.
- pileon-v2: P1–P5 verdicts, the personFlags split, victim continuity,
  notifications.
- Both commit SHAs, wall-clock spans, any defects filed.
