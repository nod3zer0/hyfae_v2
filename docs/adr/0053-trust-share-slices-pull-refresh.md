# Trust shares become capped slices with stamps; retraction moves to GC on a complete refresh

Date: 2026-11-27
Status: accepted

## Context

The trust-share broadcast (kind 8803, ADR 0009's own-opinion broadcast,
made public by ADR 0050) shipped one **full self-vector snapshot** per
debounced change with no per-event size bound — the only ceiling was the
relay's `max_message_length`. A node with a large vector re-sent its
entire rating history of person-trust up to
`EmissionBudgetTrustShare = 12` times an hour whether or not anyone
needed it. Two quieter defects rode along:

- **Receiver-side freeze.** Peer rows were stored without stamps;
  their aging was the sender's job ("the sender re-broadcasts its
  decayed-to-at-broadcast vector on every share"). A sender that went
  silent left frozen evidence in every receiver's matrix forever.
- **Replace-only ingest.** `IngestBulk` replaced each included tag's row
  wholesale — a target present before and absent from a new payload was
  retracted. Correct only while every payload was complete; any
  truncation or diff would have silently erased trust rows.

Alternatives were considered and rejected during a design session
(recorded in `.scratch/trust-share-slices/spec.md`): receiver-side
reconstruction from the public kind-8801 rating stream (lossy — manual
`setTrust` overrides, dispute penalties, and the endorser-alignment
slice are not derivable from ratings), and reusing the author-scoped
negentropy reconciler for trust cells (it reconciles set membership,
not changed values on unchanged keys, and adds a sender-discovery
problem the chosen design does not have).

## Decision

**One kind, two roles, stamped cells. Merge-only ingest; retraction by
garbage collection on a verified-complete refresh; a receiver-driven
ask closes staleness.**

- **Wire format v2** — every cell carries `(tag, target, r, w, stamp)`,
  where `stamp` is the *sender's own last-write time* and the counts are
  the sender's **raw aggregate** at that stamp. The receiver ages every
  cell itself from the stamp — the same lazy 180-day half-life fold its
  own self-vector cells already get (ticket 08's discipline, now
  uniform across both halves of the fused view). The old format's
  decayed-to-broadcast rows were the stamp-less design's compensation;
  with stamps they would decay twice over, so they die with it.
- **Hot slice** (change-triggered, `TrustShareDebounce` unchanged): the
  capped freshest cells — `BudgetTrustShareCellsPerEvent`, derived from
  the measured bootstrap relay `max_message_length` floor with 25%
  headroom — stamp-descending, tagged `partial`, decayed-below-threshold
  cells omitted.
- **Full refresh** (on ask): the complete vector split across
  continuation events, one random epoch per build, chunk `index/count`
  on each, the last tagged `complete`. A verified-complete sequence is
  the authority for what the sender still holds. The ask's cursor
  ("I hold everything stamped ≤ T") is a *priority* — cursor-fresher
  cells land in the first chunks — never a filter: the answer is public
  and other listeners may lack what the asker already has.
- **Ingest is merge-only.** An arriving cell upserts by stamp
  arbitration (strictly newer stamp wins; an equal stamp wins only on
  more mass — a re-broadcast must never regress the stored value) and
  adopts `last_seen` unconditionally. `last_seen` — when this receiver
  last heard the cell in any event from its sender — is a distinct
  clock from the stamp: a stable two-year-old opinion the sender keeps
  re-enumerating is old-stamped but recently-heard, and only silence
  kills it. The arbitration rule exists identically in the engine
  (`wot.MergePeerCells`) and in the SQL upsert (`SavePeerCell`); the
  two must never diverge.
- **Retraction is GC, not arrival.** When a chunk sequence assembles
  verified-complete (index/count integrity — a gap retracts nothing),
  every cell of that sender not named in the pass is retracted, in the
  engine *and* in the store — an in-memory-only retraction would
  resurrect on restart. The pass enumerates the sender's entire vector
  across every tag, so "tag omitted entirely" is a retraction like any
  other; the old per-tag residual gap dies with per-tag payloads. A
  cell unseen in any event for `TrustCellGCDays = 30` dies even without
  a complete pass — the sender-unreachable backstop. **The prune key is
  absence, never stamp age**: pruning cells older than N days would
  delete stable opinions their authors still hold.
- **Freshness is the receiver's job.** A background sweep
  (`TrustStaleSweepPeriod`) scans the roster — senders with stored
  cells, exactly the set the discount engine reads through, *not* the
  follow set — and asks (new coordination kind `KindTrustAsk = 21010`,
  p-tagged at the author, carrying the cursor) when a sender's last
  heard event is older than `TrustStaleWindow = 24h`. The ask itself
  resets the sender's staleness clock (a slow answer must not become an
  ask flood). Asks for the same author coalesce into one answer
  (`TrustAskCoalesceWindow`, most conservative cursor wins). A detected
  chunk gap re-asks immediately — once per assembly — instead of
  waiting out the window.

**Retired invariant:** "a failed publish heals on the next change,
because the next change re-carries the full vector." Replacement:
partial loss converges within ≤ the stale window, or immediately on a
detected gap; a verified-complete refresh is authoritative for
retraction. Budget degradation is honest: an ask answered after the
publication allowance is exhausted gets one freshest partial slice —
something rather than silence, and a partial can never retract.

## Consequences

- Wire volume scales with *change*, not history: hot slices are small
  for incremental raters; the full vector travels only to peers who ask,
  at most once per stale window per sender, coalesced across askers.
- Receiver aging is unified: peer cells decay by their own stamps under
  the same half-life as self cells; the silent-sender freeze dies.
- `wot.IngestBulk` is deleted; its gatekeeping (sender score ≥
  `IngestThreshold`) lives on unchanged in `MergePeerCells`, as do the
  quarantine and emission gates around the trust-share subscription.
- ADR 0009's "own-opinion broadcast, debounced" sentence stays true;
  its full-snapshot implication is amended by this ADR. ADR 0050's
  public-visibility posture is unchanged: hot slices and full refreshes
  are public broadcasts; the ask is new but non-content.
- `wot_peers` gains `stamp` and `last_seen` (migration stamps legacy
  rows received-at — the only honest date a stamp-less row has — and
  normal GC retires them; no dual-format parsing anywhere).
- Constants all live in `network/budgets.go` per the ratchet rule:
  `MeasuredRelayMaxMessageLength` (the derivation's floor),
  `BudgetTrustShareCellsPerEvent`, `TrustStaleWindow`,
  `EmissionBudgetTrustAsk`, `TrustAskCoalesceWindow`, `TrustCellGCDays`,
  `TrustRefreshAssemblyTTL`, `TrustStaleSweepPeriod`.
