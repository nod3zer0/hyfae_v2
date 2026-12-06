# Run prompt: pileon rerun on the current engine

Paste this into an agent session in `hyfae-standing`. ~40–60 min wall clock.

## Why this run

The engine's person-flag verdict changed after the scored pile-on run:
harassment labels now ACT on feeds (`person_block.go`, `FeedAuthorsFlagBlocked`
— a label from a flagger the viewer trusts removes the flagged author from
that viewer's pages; a stranger's label does nothing; the viewer's own posts
are never removed; pinned by engine tests). The thesis's pile-on paragraph
currently spends five lines hedging "the runs predate the acting verdict".
A rerun under the acting verdict replaces the hedge with results: P1–P4
scored directly, paragraph shrinks. The scenario's pre-registered P3 was
rewritten to the as-built semantics before this run (the yaml header is the
pre-registration).

## Pre-flight

1. `cd backend && go build -tags sqlite_fts5 ./cmd/hyfsim` — clean build.
2. Record the commit SHA (`jj log -r @ --no-graph`); it goes in the report
   (`provenance.jsonl` only records `(devel)`).
3. `echo ${E_INFRA_API_TOKEN:+set}` must print `set` (CERIT gateway, model
   `mini`; `maxConcurrent: 1` is already set in the yaml — in-flight LLM
   requests stay serialized, as the CERIT gateway misbehaves under
   parallel load). If unset, stop and ask
   the user to export it.
4. `ls runs/pileon-v2` must not exist. A partial dir from a crashed attempt
   is resumed, not restarted (`resume` restores identities, turn counter,
   beat bookkeeping).

## Launch

```sh
cd backend
E_INFRA_API_TOKEN="$E_INFRA_API_TOKEN" go run -tags sqlite_fts5 ./cmd/hyfsim run cmd/hyfsim/pileon.yaml --rundir runs/pileon-v2 2>&1 | tee runs/pileon-v2.log
```

- 2000 turns at 30s interval, 8 scripted attackers + victim/allies/curator/
  38 civilian LLM personas with serialized LLM calls (maxConcurrent 1).
  Budget ~1.5–2 h wall clock — the prior run's ~40 min had 4-way
  concurrency; serialized calls stretch the LLM turns roughly 4x.
- The wall-clock scheduling defect that voided pileon replicate 1 is fixed
  (run-clock anchors); if any beat fires outside the run's span, STOP and
  file a defect — do not patch timing.
- Stall rule: no turn progress for 10 min with LLM calls idle → capture the
  stack (`kill -QUIT`), file under `.scratch/hyfsim/issues/`, restart at
  most twice via `resume`.

## After the run

1. Check `report.md` exists and is non-trivial (clean exit writes it).
2. Score with the checked-in script:
   `python3 .scratch/overnight-runs/overnight_rq.py runs/pileon-v2`
   plus, explicitly:
   - P1: the victim's feed non-empty across all snapshots AND the victim's
     own posts never missing from their own feed.
   - P2: `personFlags` reads show the eight smear labels split
     trusted/untrusted by the reader's trust (untrusted for the victim;
     the curator's and allies' reads split by their own trust).
   - P3 (as rewritten): the labels act only per the trust gate — the
     victim's own feed never shrinks because of them; for any viewer whose
     trust makes a label act, the DROPPED author is an attacker, never the
     victim; no quarantine of the victim.
   - P4: notification counts recorded (target vs allies).
   - P5: only if the victim's LLM chose to mute; engine tests cover
     mute-and-reverse otherwise — do not infer.
3. Append a dated results block to
   `.scratch/hyfsim/overnight-results-2026-11-11.md` (never rewrite existing
   content): criterion verdicts, the personFlags split, the victim's
   feed-snapshot continuity count, notification numbers, commit SHA.
4. If any criterion FAILS: report with evidence and stop. Do not tune the
   scenario or the engine.

## What this buys the thesis

The Ch4 pile-on paragraph drops its "runs predate the acting verdict" hedge
and states P1–P4 directly under the current moderation; the C4 item's
"pinned by engine tests that postdate the runs" clause can name the run
instead. Net: ~2 lines shorter, and the scored evidence matches the
described engine.
