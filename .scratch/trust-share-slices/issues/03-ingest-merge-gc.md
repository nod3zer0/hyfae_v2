# 03: IngestBulk merge-only + GC on verified-complete pass

Type: task
Status: open
Blocked by: 02

## Decision

Per the spec §2: merge-only ingest, retraction via GC. The
replace-wholesale semantics (`wot.go:372-381`) die with this ticket.

## Scope

- **Merge**: an arriving cell upserts `(r, w, stamp)` into the sender's
  row; nothing deletes on arrival. A cell with stamp older than the
  stored one must not regress the stored cell (late-arriving old slice
  vs newer refresh — stamps arbitrate).
- **Peer-cell stamps**: peer rows gain stamps (from the wire; legacy
  rows default to received-at at first load, per spec §7). Receiver-side
  lazy decay applies the same 180-day half-life to peer cells that
  ticket 08 applied to self cells — the "peer rows carry no stamp"
  comment (`wot.go:237-239`) and the "trust the refresh cycle" comment
  (`rating.go:352-357`) get rewritten, not left stale.
- **GC on verified-complete pass**: when a chunk sequence tagged
  `complete` assembles cleanly (index/count verify), every cell of that
  sender last seen in an older pass is retracted and dropped.
  Decayed-below-threshold cells vanish from the sender's enumeration and
  GC identically — no special case.
- **Backstop prune**: a peer cell unseen in any event from its sender
  for `TrustCellGCDays` dies.
- **Q13 guard test**: a stable old opinion (cell with an old stamp that
  the sender still holds and re-enumerates) must survive GC — the prune
  key is absence-from-complete-refresh, never stamp age.

## Out of scope

- Sender-side freshness bookkeeping and asks (tickets 04/06).
- `RecalculateScores` cadence — unchanged.

## Acceptance

- Tests: merge upsert; late-old-cell does not regress; complete pass
  retracts omitted cells; gap-interrupted pass retracts nothing; 30d
  backstop; the Q13 guard; legacy unstamped rows get received-at stamps
  and retire via GC.
- Existing tests that pin the old replace/retraction semantics are
  rewritten to the new contract, never re-pinned.
