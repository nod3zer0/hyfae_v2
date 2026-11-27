# 06: receiver freshness scheduler — trust-driven roster, stale asks

Type: task
Status: done
Blocked by: 03, 04, 05

## Decision

Per the spec §4: the receiver asks when a sender whose rows still matter
is stale beyond `TrustStaleWindow`.

## Scope

- **Per-sender last-refresh timestamp**: one timestamp per sender,
  updated on every accepted event from that sender (hot slice or refresh
  chunk) and at each completed GC pass.
- **Roster selection**: senders whose rows the engine actually discounts
  through — the peer-matrix senders whose shares passed
  `IngestBulk`'s gate — **not** the follow set (grilling Q9: you can
  trust someone you don't follow; follow-only asks would starve exactly
  the rows the engine discounts through).
- **Ask scheduling**: a background pass (the rating module's existing
  `Run` loop cadence, or a new bounded background service in the
  module's declared shape) scans the roster; any sender whose last
  refresh is older than `TrustStaleWindow` gets one ask (cursor = that
  sender's newest known stamp). Asks are emission-gated
  (`EmissionBudgetTrustAsk`) — the scheduler must shed gracefully when
  the budget is exhausted (retry next pass, never busy-retry).
- **Gap re-ask**: chunk-gap detection from ticket 03's assembly triggers
  an immediate re-ask (cursor = last *verified* stamp), bypassing the
  stale window but still emission-gated.

## Out of scope

- Any frontend surfacing of staleness (the backfill status bar pattern
  exists if wanted later — out of scope here).
- Answer-side behavior (ticket 05).

## Acceptance

- Tests: stale sender in roster → one ask with correct cursor; fresh
  sender → no ask; non-roster sender (gated out) → no ask regardless of
  staleness; budget exhaustion → no ask this pass, retry next; chunk
  gap → immediate re-ask.
- A sim-scale hygiene check: the scheduler's per-pass work is
  roster-sized, not matrix-sized (no N×cells walk per pass).

## Comments

- Implemented 2026-11-27. `sweepStaleTrust` runs off Run's select (a
  `TrustStaleSweepPeriod` ticker — the third timer beside the hot-slice
  debounce and the ask window, all dying with the engine's context).
  Roster = distinct senders with stored cells (`LoadPeerCells`) —
  exactly what the discount engine reads through, not the follow set.
  Ask cursor = the newest stamp held from that sender, so the answer's
  first chunks carry what is missing. Ask emission is self-priced on a
  dedicated `askEmission` EmissionLimiter at `EmissionBudgetTrustAsk` —
  a huge roster sheds instead of flooding.
- Flood guard: `lastAsked` per sender — the ask resets the staleness
  clock, so a slow answer earns one ask per window, not one per sweep
  (`TestRating_StaleSweepAsksOnceThenWaits`).
- Chunk-gap re-ask: `assembleRefresh` detects a hole (a later chunk
  arrived with a lower one unseen), latches one re-ask per assembly, and
  the ingest publishes it immediately with a zero cursor
  (`TestRating_ChunkGapReasksImmediately` — which also caught a real
  bug on the way: a zero cursor must serialize as 0, not
  `time.Time{}.Unix()`).
- Clock seams: `StaleWindow` and `StaleSweepPeriod` module vars over the
  budget constants, same test-only shape as TrustShareDebounce.
