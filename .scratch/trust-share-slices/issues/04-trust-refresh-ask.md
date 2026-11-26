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
