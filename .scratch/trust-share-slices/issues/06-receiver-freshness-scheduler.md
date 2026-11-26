# 06: receiver freshness scheduler — trust-driven roster, stale asks

Type: task
Status: open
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
