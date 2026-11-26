# 02: kind-8803 wire format v2 — stamped cells, slice roles

Type: task
Status: done
Blocked by: 01

## Decision

Per the spec §1: one kind, two roles, stamped cells. No backward
compatibility — the old `wireTrustShare` shape is deleted in this
ticket, not deprecated.

## Scope

**Cell and event encoding** (`backend/pkg/v3/modules/rating/`):

- Cell: `(tag, target) → {r, w, stamp}` — stamp is the sender's own
  last-write `MaterializedAt` for that cell (already returned by
  `LoadSelfVectorStamped`, `wot.go:148-151`).
- Hot slice: capped cells (ticket 01's constant), ordered by stamp
  descending, decayed-to-now at build time, sub-threshold mass omitted,
  tagged `partial`.
- Full refresh: complete vector split across continuation events —
  chunk `index/count` fields, last chunk tagged `complete`. Chunk
  integrity must be checkable from the events alone (count + index +
  consistent set identity) so a lost chunk can never fake a retraction
  (ticket 03's GC depends on this).

**Sender-side build** (`broadcastTrustShare` rework,
`rating.go:337-386`):

- Hot slice path: change-triggered, 2s debounce unchanged, capped build
  from `LoadSelfVectorStamped`.
- Refresh path (ticket 05 supplies the trigger): cursor-paged build —
  "cells stamped > T" first, then the remainder to completeness.

**Delete**: the old `wireTrustShare` struct and full-snapshot build.

## Out of scope

- Ingest semantics (ticket 03).
- Ask kind and responder wiring (tickets 04/05).

## Acceptance

- Build/parse round-trip tests: a vector that overflows the cap splits
  into a verifiable chunk sequence; a hot slice is tagged partial and
  ordered by stamp; sub-threshold cells are absent.
- Old-format test fixtures updated or deleted — no test pins the old
  shape (implementation tests of the retired format get rewritten to
  the new contract, never re-pinned).

## Comments

- Implemented 2026-11-27, together with ticket 03 (they are one semantic
  unit — landing wire-02 alone would have fed partial slices into the old
  replace-ingest and deleted trust rows between commits). Wire structs in
  `rating.go`: `wireTrustShare{Mode, Cells, Epoch, Index, Count, Complete}`
  + `wireCell{Tag, Target, R, W, Stamp}`, modes `partial`/`refresh`,
  validated by `parseTrustShare` (framing coherence, empty-target
  rejection; white-box tests in `wire_trustshare_test.go`). Hot-slice
  build in `broadcastTrustShare`: stamp-descending, capped at
  `BudgetTrustShareCellsPerEvent`, sub-threshold (decayed-to-now mass)
  omitted. **Spec deviation, deliberate and principled:** cells carry the
  sender's RAW aggregate at stamp, not decayed-to-send values — Q11's
  "receiver decays peer cells lazily by their stamps" is only
  arithmetically correct against raw aggregates; a pre-decayed value plus
  a receiver-side decay would decay the testimony twice over. The old
  decay-to-send rows were the stamp-less design's compensation and die
  with it. The spec's §1 sentence "decayed-to-now before send" should be
  read as amended by Q11; folded into ticket 07's ADR.
