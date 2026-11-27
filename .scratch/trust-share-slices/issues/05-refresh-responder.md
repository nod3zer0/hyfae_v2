# 05: full-refresh responder — cursor paging, chunked complete answer

Type: task
Status: done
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

## Comments

- Implemented 2026-11-27. `publishTrustRefresh(author, cursor)`:
  enumerates the sender's live view (decayed-below-threshold cells
  absent, so the receiver's complete-pass GC retires decayed evidence
  with no special case), orders via `orderRefreshCells` — cursor-fresher
  cells first (stamp-desc), then the cursor-stale remainder — chunks at
  `BudgetTrustShareCellsPerEvent`, one random 8-byte epoch per build,
  last chunk `complete`. **Ticket-text deviation, deliberate:** the
  cursor is a PRIORITY, not a filter — the acceptance line "no re-send
  of cells ≤ T" is wrong for a public answer, because other receivers on
  the same relays may lack what this asker already has; completeness
  always wins. Budget degradation as specified: exhausted
  `EmissionBudgetTrustShare` mid-sequence degrades to one freshest
  partial slice, tagged partial — never a sequence claiming a
  completeness it did not finish (a partial can never retract).
  `publishShareEvent` shares the sign-and-publish path with hot slices;
  a mid-sequence publish failure just stops — the receiver's gap
  detection and re-ask are the recovery, not a sender retry loop.
- Tests: coalesced asks → one sequence, complete, chunk count == Count
  field; budget degrade → exactly one more 8803 event, mode partial.
