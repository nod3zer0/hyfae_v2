# 05: full-refresh responder — cursor paging, chunked complete answer

Type: task
Status: open
Blocked by: 02, 04

## Decision

Per the spec §1/§4: the answer to an ask is the **complete** vector,
split across continuation events tagged `complete` on the last chunk,
honoring the asker's cursor, published publicly through the ordinary
publish plan.

## Scope

- **Responder** (rating module, triggered by ticket 04's coalescer):
  build the refresh from `LoadSelfVectorStamped` — cells with stamp >
  cursor first (that is what the asker lacks), then the remaining held
  cells to completeness. A cursor at zero means "everything".
- **Chunking**: respect `BudgetTrustShareCellsPerEvent`; emit chunk
  `index/count`; last chunk tagged `complete`. The sequence must
  self-identify (same sender + refresh epoch) so receivers can verify
  completeness independently of arrival order.
- **Emission**: refresh answers count against `EmissionBudgetTrustShare`
  alongside hot slices; when the budget is exhausted, answer with the
  freshest single partial slice rather than nothing (a stale asker is
  better served by something than silence) — document this degrade
  order in the responder's comment.
- **Public by construction**: the answer rides the ordinary publish
  plan; no per-asker targeting beyond the ask's own p-tag (which
  influences nothing — the answer is a broadcast).

## Out of scope

- Receiver-side assembly/GC (ticket 03 consumes the events).
- Deciding when to ask (ticket 06).

## Acceptance

- Tests: cursor honored (no re-send of cells ≤ T); a vector larger than
  one event splits into a verifiable complete sequence; budget
  exhaustion degrades to a partial slice; N coalesced asks produce one
  sequence, not N.
