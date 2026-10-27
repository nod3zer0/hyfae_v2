# 05 - Per-turn deadline in the hyfsim driver

Type: task
Status: open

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
