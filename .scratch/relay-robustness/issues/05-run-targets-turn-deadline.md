# 05 - Per-turn deadline in the hyfsim driver

Type: task
Status: resolved

## Purpose

`runTargets` (`backend/pkg/hyfsim/driver.go:332-353`) fans a goroutine per
target and `wg.Wait()`s with **no deadline**. When the CERIT endpoint's
HTTP/2 streams stalled on 2026-10-27, both LLM semaphore slots parked
forever, 29 turn goroutines queued behind them, and the driver waited with
them — the whole 100-persona run froze at turn 330 for 25+ minutes with
the process looking alive (finding RL-S 10; goroutine dump in
`~/hyfsim_runs/relay100-sl-run2-wedge.log`). The transport was pinned to
HTTP/1.1 (jj change `6606f465`), which bounds the known instance; this
ticket removes the class: no single turn should ever be able to park the
run.

## Approach

Wrap each target's turn in `context.WithTimeout` inside `runTargets`
before calling `runTurn`. Budget: the worst honest turn is
brain attempts × llm attempts × request timeout + backoffs ≈
2 × (3 × 60 s + 10 s) ≈ 6.5 min — pick 10 min so the deadline only fires
on genuinely-dead waits, and a timed-out turn falls back to the scripted
idle path the brain already uses on LLM failure, logging a `turn-timeout`
event so the census distinguishes it.

## Definition of done

- A test with an httptest LLM server that accepts connections and never
  answers (past even the transport's own timeout): the driver logs the
  timeout, runs the idle fallback, and keeps taking turns.
- Existing LLM-mode tests unchanged.

## Comments

Implemented. `runTargets` wraps every `runTurn` in
`context.WithTimeout(ctx, TurnTimeout)` — a new `Config.TurnTimeout`
knob defaulting to `defaultTurnTimeout` = 10 min, the ticket's budget
(honest worst turn ≈ 6.5 min, so it only fires on genuinely-dead
waits). No plumbing was needed downstream: the LLM semaphore acquire
already selects on `ctx.Done()` and `LLMBrain.Decide` already idles when
`ctx.Err()` is set, so the deadline lands exactly on the wedge's two
park sites (semaphore queue, stalled stream) and the brain's existing
retry-then-idle contract takes the fallback. One real trap surfaced:
`runTurn` reads its own ctx's cancellation as "end the run" (the idle
path returns `ctx.Err() != nil`), so the wrapper distinguishes the
**turn's** deadline from the **run's** cancellation — deadline-cut turns
log a new `turn-timeout` event (kind on the census, carries the budget)
and the stop is suppressed; only run-cancel or the turn budget end the
run. `TestDriver_TurnTimeoutCutsWedgedLLM` replays run 2 in miniature
(server never answers, client timeout 100× the turn deadline so only
the deadline can cut): 3 turns, 3 timeouts, 3 idles, 0 acts, run returns
in ~1 s; `TestDriver_RunCancelStillStops` pins that cancellation still
stops. Whole hyfsim + ffi suites green unchanged. (Test authoring note:
the wedged handler must park on a test-owned channel, not
`r.Context().Done()` — a blocked h1 handler is the only party that can
notice a dead connection, so that idiom deadlocks `srv.Close()`.)
