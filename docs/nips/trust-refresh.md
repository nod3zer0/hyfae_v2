# Trust refresh: sliced shares, stamped cells, and the pull protocol

`draft` `optional`

How Hyfae nodes gossip **person trust** — who they rate, and how
confidently — without re-sending whole histories. The mechanics live in
`backend/pkg/v3/modules/rating/rating.go` (wire + coalescing), 
`backend/pkg/v3/wot/wot.go` (merge + GC), and the constants in
`backend/pkg/v3/network/budgets.go`. Design record: ADR 0053.

## The event

One kind, **8803** (`KindTrustShare`), public and signed, permanent
(never replaceable, never sealed). Its content is JSON:

```json
{
  "mode": "partial" | "refresh",
  "cells": [
    {"tag": "golang", "target": "<64-hex pubkey>",
     "r": 1.5, "w": 0, "stamp": 1764100000}
  ],
  "epoch":  "<hex>", "index": 0, "count": 3,
  "complete": true
}
```

- **`cells`** — the sender's **raw evidence aggregates** `(r, w)` per
  `(tag, target)` as of `stamp`, the sender's own last-write time. Never
  pre-decayed: the receiver ages every cell itself from the stamp (the
  180-day half-life), so a pre-decayed value would decay twice over.
  Agreement is never carried — it is not part of a trust vector (ADR 0009).
- **`partial`** — the change-triggered **hot slice**: at most
  `BudgetTrustShareCellsPerEvent` cells, freshest first, emitted on a
  debounced (2s) local change, cells whose mass decayed below the
  0.1 threshold omitted. Never retracts anything.
- **`refresh`** — one chunk of a **complete-vector sequence**: the
  sender's entire held vector across every tag, split into `count`
  chunks of an `epoch`, `index` numbering from zero, the last chunk
  flagged `complete`. A sequence that verifies complete is the
  authority for what the sender holds — **cells it does not name are
  retracted** by the receiver (merge-only ingest never deletes on
  arrival; a gap in the sequence retracts nothing, so a lost chunk can
  never fake a retraction).

## The ask

**21010** (`KindTrustAsk`), ephemeral, p-tagged at the author whose
table is requested:

```json
{"author": "<64-hex pubkey>", "cursor": 1764100000}
```

`cursor` means *"I hold everything stamped ≤ cursor"* (0 = "send
everything"). Only the named author's node answers; the answer is the
ordinary **public** 8803 refresh — the ask is the trigger, never the
payload, so N askers for one author cost the answerer one broadcast
(asks coalesce for `TrustAskCoalesceWindow`, most conservative cursor
wins). The cursor orders the answer — the asker's missing cells land in
the first chunks — it does not filter, because other listeners may lack
what the asker already has.

When does a receiver ask?

- its last heard trust event from a sender it still discounts through
  is older than `TrustStaleWindow` (24h) — checked by a sweep every
  `TrustStaleSweepPeriod`; the ask itself resets that clock, so a slow
  answer never becomes an ask flood; or
- a refresh sequence opened a hole (a later chunk arrived without an
  earlier one) — re-ask immediately, once per sequence.

## Budgets and gates

Both ends price the traffic (all constants in `budgets.go`):

| Constant | Value | Meaning |
|---|---|---|
| `BudgetTrustShareCellsPerEvent` | 347 | measured cell cap per event |
| `EmissionBudgetTrustShare` | 12/h | 8803 events, publish and ingest ledgers separate |
| `EmissionBudgetTrustAsk` | 30/h | asks per unknown-trust sender |
| `TrustAskCoalesceWindow` | 5s | asks → one answer |
| `TrustStaleWindow` | 24h | receiver ask trigger |
| `TrustStaleSweepPeriod` | 1m | sweep cadence |
| `TrustCellGCDays` | 30d | backstop: cell unheard for this long dies |
| `TrustRefreshAssemblyTTL` | 2m | abandoned refresh sequence assembly |

Admission (receiver side) is unchanged from the pre-slice protocol:
signed authorship, the emission ledger, quarantine, and the WoT
engine's own sender threshold — a share only lands from a sender the
receiver scores ≥ 0.1. Received evidence is **never re-broadcast**:
the web is one discount hop over peers' own stated opinions, and that
is what keeps propagation loop-free (ADR 0009).
