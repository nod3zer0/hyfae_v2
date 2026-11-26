# 01: named budget constants + measured cell cap

Type: task
Status: done

## Decision

Per the spec §6: every new rate lands as a named constant in
`backend/pkg/v3/network/budgets.go`, following that file's own ratchet
rule ("every emission rate is a named constant… never a literal at the
call site").

## Scope

Add to `budgets.go`:

- `BudgetTrustShareCellsPerEvent` — the per-event cell cap for kind 8803.
  **Measured, not round-numbered**: derive it from the existing bootstrap
  relay `max_message_length` measurements (the same source that set
  `reconciliationFrameLimit = 4096` hex bytes; see its comment in
  `negentropy.go:41-44` and the bootstrap measurement notes it cites).
  The cap must leave headroom under the smallest measured relay ceiling
  after JSON envelope + signature overhead. If the historical measurement
  is not recoverable from the tree, re-measure via a hyfsim/bootstrap run
  before naming the constant — do not guess.
- `TrustStaleWindow = 24h` — receiver ask trigger (per-sender last
  refresh age).
- `EmissionBudgetTrustAsk = N` — per-sender per-window cap on
  trust-refresh asks (new coordination kind), `EmissionBudget*` family
  semantics, window = `EmissionWindow`.
- `TrustAskCoalesceWindow` — sender-side coalescing window; short
  (seconds), sized to make the N→1 amplifier real without making the
  answer feel late. Document the tradeoff in the constant's comment.
- `TrustCellGCDays = 30` — backstop: peer cell unseen in any event from
  its sender for this long dies even without a complete pass.

## Out of scope

- Any wiring of these constants (tickets 02–06 consume them).
- Changing `EmissionBudgetTrustShare` or `TrustShareDebounce`.

## Acceptance

- Constants exist, commented with their rationale and the measurement
  provenance for the cell cap.
- `budgets_test.go` pattern extended where a test can pin a symbol read
  (the cell cap pins whatever sender-side builder consumes it — that
  pin lands with ticket 02; this ticket lands the constants).
