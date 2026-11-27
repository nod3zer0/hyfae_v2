# Trust-share slices + pull refresh

Grilled 2026-11-26 with the owner; every decision below was answered
explicitly (Q&A record at the bottom). Status: agreed, ready for tickets.

## Problem

The trust-share broadcast (kind 8803) ships one **full self-vector
snapshot** per debounced change, with no per-event size bound
(`backend/pkg/v3/modules/rating/rating.go:337-386` — the only ceiling is
the relay's `max_message_length`). Four costs follow:

- **Bandwidth**: a node with a large vector re-sends its entire rating
  history of person-trust up to `EmissionBudgetTrustShare = 12`
  times/hour (`network/budgets.go:295-301`) whether or not anyone needs
  it.
- **No partial delivery**: a lost event heals only because the next
  change re-carries everything (`rating.go:340-342`) — which is exactly
  what makes every event fat.
- **Receiver-side freeze**: peer rows are stored *without stamps*;
  their aging is the sender's job ("trust the refresh cycle",
  `rating.go:352-357`, `wot.go:237-239`). A sender that goes silent
  leaves frozen evidence in every receiver's matrix.
- **Replace-only ingest**: `IngestBulk` replaces each included tag's row
  wholesale — a target absent from the payload is retracted
  (`wot.go:372-381`). Correct only while payloads are complete; any
  truncation silently erases trust rows.

Considered and **rejected** during grilling: receiver-side
reconstruction from the already-public kind-8801 rating stream (lossy —
manual `setTrust` overrides, dispute penalties, and the endorser
alignment slice are not derivable from ratings; `rating.go:942-971`,
`1155-1163`, `1305-1308`); reusing the author-scoped negentropy
machinery for trust cells (solves membership, not changed values on
unchanged keys, and adds a sender-discovery problem the slice design
doesn't have).

## Decision

Two event roles, one kind. Kind 8803 stays the vehicle; its format and
ingest semantics change. No backward compatibility (repo rule).

### 1. Wire format v2

- Cell: `(tag, target) → {r, w, stamp}` — **the sender's own last-write
  stamp travels with every cell**. Stamps make freshness ordering,
  cursor paging, and receiver-side decay all possible.
- **Implementation note (ticket 02, 2026-11-27):** the wire carries the
  sender's **raw aggregate** at stamp, not a decayed-to-send value —
  Q11's "receiver decays peer cells lazily by their stamps" is only
  arithmetically correct against raw aggregates; pre-decaying on send
  plus the receiver's own decay would age the testimony twice over.
  The decay-to-send rows were the stamp-less design's compensation and
  died with it. Decay-to-*now* still decides threshold omission: a cell
  whose decayed mass fell under 0.1 is absent from both roles.
- **Hot slice** (change-triggered, 2s debounce unchanged): capped number
  of cells, ordered by stamp descending (freshest first), each cell
  decayed-to-now before send, sub-threshold mass omitted — tagged
  `partial`. Cold tail rides only when asked for.
- **Full refresh** (on ask): the **complete** vector split across
  continuation events with chunk index/count, last chunk tagged
  `complete`. A verified-complete sequence is the authority for what the
  sender still holds.

### 2. Ingest: merge-only + GC (`IngestBulk` rewrite)

- Merge-only: an arriving cell upserts `(r, w, stamp)`; nothing is ever
  deleted on arrival.
- **GC on verified-complete pass**: when a chunked sequence tagged
  `complete` finishes assembling, any peer cell from that sender last
  seen in an older pass is retracted and dropped. Decayed-below-threshold
  cells vanish from the sender's enumeration and GC the same way — no
  special case.
- **Lost chunks can never fake retraction**: the chunk index/count must
  verify before GC fires; a gap means the pass is incomplete and
  retracts nothing (receiver re-asks immediately, see §4).
- **Backstop**: a peer cell unseen in *any* event from its sender for
  30 days dies, even without a complete pass (sender unreachable).
- **Legacy rows** (pre-cutover shares, unstamped): stamped at first load
  with received-at, retired by normal GC. No migration shim, no
  dual-format parser.

### 3. The Q13 pitfall (binding design note)

Prune key is **absence from a complete refresh**, never the cell's own
stamp age. A two-year-old unchanging opinion is *live evidence*, not
stale data — the 180-day half-life already models aging; a "prune cells
older than N days" rule would delete opinions the sender actively holds.

### 4. Freshness: receiver-driven asks

- Receiver tracks one **last-refresh timestamp per sender** (not per
  cell).
- Ask when a sender's rows still matter to the discount engine (the
  trust-driven roster — senders whose shares passed the gate and whose
  rows the engine discounts through — **not** the follow set) AND the
  last refresh is older than **24h**.
- Ask = new coordination kind, **p-tagged at the author whose table is
  stale**, carrying a **cursor** ("I have everything stamped ≤ T") so a
  refresh never re-sends what the receiver already holds.
- Answer = the ordinary **public** refresh broadcast (§1) — N asks for
  the same sender coalesce into **one** public event on the sender side
  (short coalescing window). The public answer is the N→1 amplifier.
- **Chunk-gap re-ask**: a receiver that detects an incomplete sequence
  re-asks immediately rather than waiting out the stale window.

### 5. Invariants (old → new)

- **Retired**: "a failed publish heals on the next change, because the
  next change re-carries the full vector."
- **New**: partial loss converges within ≤ the stale window;
  verified-complete refresh is authoritative for retraction; detected
  gaps heal immediately via re-ask.

### 6. Budgets (all named constants in `network/budgets.go`)

| Constant | Value | Notes |
|---|---|---|
| Per-event cell cap | 347 | `BudgetTrustShareCellsPerEvent`, derived from the bootstrap relay `max_message_length` floor (strfry's 131072, the smallest the five seeds declare) with 25% headroom, envelope and measured worst-case cell of 280 bytes + 1-byte join separator |
| Stale window | 24h | receiver ask trigger |
| Ask emission budget | 30/h | per-sender per-window cap on trust-refresh asks, `EmissionBudget*` family |
| Ask coalescing window | 5s | sender-side, short; bounds answer latency vs N→1 gain |
| GC backstop | 30d | cell unseen in any event |
| Refresh assembly TTL | 2m | abandoned chunk sequence ages out (ticket 03, landed) |
| Stale sweep period | 1m | receiver roster scan cadence (ticket 06, landed) |

Unchanged: `TrustShareDebounce = 2s`, `EmissionBudgetTrustShare = 12/h`
(now prices hot slices *and* refresh answers), sender threshold 0.1,
quarantine, signed authorship, receive-side emission gate, separate
publish/ingest ledgers, no agreement on the wire, never re-broadcast
received evidence.

### 7. Cutover

One change, hard: new format, merge+GC engine, ask kind added, old
full-snapshot-on-change broadcast and replace-ingest deleted — no dual
parsing, no shims. The owner's-installed-devices migration exception
does **not** apply: shares are gossip; old-format peer rows refill
within one stale window.

## Consequences

- Wire volume scales with *change*, not history: hot slices are small
  for incremental raters; the full vector travels only to peers who ask,
  at most once per stale window per sender, coalesced.
- Receiver aging is unified: peer cells decay by their own stamps under
  the same 180-day half-life as self cells; the silent-sender freeze
  dies.
- Retraction becomes lazy-but-bounded (GC at next verified-complete pass
  or the 30d backstop) instead of instant-on-payload. Accepted.
- Receiver CPU: ingest is per-cell upsert; GC is one walk per completed
  refresh pass. `RecalculateScores` cadence unchanged (on accepted
  ingest / own writes).
- Honest residual gap (pre-existing, **dissolved in implementation**):
  the spec feared a sender whose entire tag's evidence vanished could
  not distinguish "no news" from "everything revoked" for that tag —
  but a complete refresh enumerates the sender's ENTIRE vector across
  every tag, so a tag's omission from a complete pass is a retraction
  like any other (`TestCompletePeerRefresh_IsGlobalAcrossTags`). The
  only un-retracted case left is a sender that never sends a complete
  pass at all, and the 30d backstop bounds exactly that.

## Tickets

01 constants · 02 wire format · 03 ingest merge+GC · 04 ask kind ·
05 refresh responder · 06 receiver freshness scheduler · 07 cutover+ADR.
Dependency order 01 → 02 → 03/04 → 05 → 06 → 07 (03 and 04 parallel).

## Grilling record (abridged)

- Q1 target: bandwidth first. — owner
- Q2 direction: hybrid pull/push; superseded by the slice design below.
- Q4 architecture: A (keep shares as carrier) over B/C (rating
  reconstruction) — lossy on overrides/penalties/alignment. — owner
- Q7 both roles (partial hot slice, paged complete refresh). — owner
- Q8 merge-only + stamps + staleness prune, refined by Q13 into
  absence-from-complete-refresh GC. — owner
- Q9 trust-driven roster, not follows. — owner
- Q10 new p-tagged ask kind + coalesced public answer + cursor. — owner
- Q11 stamps on the wire, receiver-side lazy decay. — owner
- Q12 named/measured constants. — owner
- Q13 GC on verified-complete pass, 30d backstop. — owner
- Q14 accept invariant change + immediate re-ask on gap. — owner
- Q15 hard cutover, legacy rows stamped received-at, GC retires them. — owner
