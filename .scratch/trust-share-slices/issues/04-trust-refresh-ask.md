# 04: trust-refresh ask kind + sender-side coalescing

Type: task
Status: open
Blocked by: 01, 02

## Decision

Per the spec §4: a new coordination kind carries the ask; the answer is
the ordinary public kind-8803 refresh (ticket 05). The ask is p-tagged
at the author whose table is stale and carries a cursor.

## Scope

- **Ask event**: new kind constant in the coordination family
  (`network/note.go` neighborhood naming, after `KindReconciliation =
  21009`); content carries the target author pubkey and the **cursor**
  ("I have everything stamped ≤ T"). Parse/validate helpers mirroring
  `ParseReconciliationFrame` (`negentropy.go:84-89`).
- **Subscription**: rating module declares the ask-kind subscription
  (shape of the existing `"trust-shares"` sub, `rating.go:1361-1366`),
  handler gates on signed authorship, `EmissionBudgetTrustAsk`, and
  quarantine, then triggers the coalesced refresh.
- **Coalescing**: asks for the same author within
  `TrustAskCoalesceWindow` trigger one public refresh — the N→1
  amplifier. The cursor the answer honors is the oldest cursor among the
  coalesced asks (the most conservative), so no asker is answered with
  less than it asked for.
- **Self-ask guard**: a node must not answer its own ask echoing back on
  a shared relay (same rule as `RecordReconciliationFrame`'s
  `f.From == self` check, `negentropy.go:197-201`).

## Out of scope

- The refresh answer's paging build (ticket 05).
- The receiver-side scheduler that decides *when* to ask (ticket 06).

## Acceptance

- Tests: ask parses/validates; over-budget ask dropped silently
  (welcome-allowance posture); N coalesced asks → one refresh; oldest
  cursor wins; own echo ignored.

## Comments

- Implemented 2026-11-27 (with 05 — the coalescer's effect is the
  responder, so they landed as one unit). `network.KindTrustAsk = 21010`
  (events.go, after KindReconciliation; in IsCoordinationKind and
  CoordinationKinds so it rides capable-peer relay plans and the Mirror
  never re-broadcasts it). Content shape lives in the rating module
  (`wireTrustAsk{Author, Cursor}` — Cursor 0 = "send everything",
  omitted from the wire when zero; the year-1 `time.Time{}.Unix()`
  encoding bug was caught by the chunk-gap test before it shipped).
- Subscription "trust-asks" + `ingestTrustAsk`: self-skip, foreign-author
  skip (only the table owner answers), `EmissionBudgetTrustAsk`, then the
  coalescer. Coalescing runs inside Run's select (a second timer beside
  the hot-slice debounce) so all timers die with the engine's context —
  no AfterFunc leaks past Shutdown. Conservative cursor wins: zero beats
  any stamp cursor. Deadline is the FIRST ask's window, never pushed —
  the TrustShareDebounce no-push rule, applied to asks.
- `AskCoalesceWindow` module var seams the budget constant for tests
  (same shape as TrustShareDebounce). Tests: coalesced N asks → one
  verified-complete sequence (black-box, RecordingNet), foreign ask
  answered by nothing.
