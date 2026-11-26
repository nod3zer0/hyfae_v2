# 03: IngestBulk merge-only + GC on verified-complete pass

Type: task
Status: done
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

## Comments

- Implemented 2026-11-27. Engine (`wot/wot.go`): `IngestBulk` deleted;
  `MergePeerCells(cells)` (sender-keyed cells, per-sender gate, stamp
  arbitration: newer stamp wins, equal stamp wins only on more mass,
  LastSeen adopted unconditionally), `CompletePeerRefresh(sender, keep)`
  (retracts omissions from a verified-complete pass; returns the dropped
  cells so the module persists the deletion — an in-memory-only retraction
  resurrected on restart, found and fixed by the black-box chunk test),
  `PrunePeerCellsBefore(cutoff)` backstop (same persistence rule).
  `computeTag`/`ExplainScore`/`PeerTrustIn` decay peer cells by their
  stamps — both halves of the fused view age now. `peerMatrix` cells are
  `wot.PeerCell{Sender, Tag, Target, Ev, Stamp, LastSeen}`.
- Storage: `wot_peers` gains `stamp` + `last_seen` (schema + 
  `ensureWoTPeerColumns`; legacy rows stamped at migration time as
  received-at, the only honest date a stamp-less row has); queries
  `LoadPeerCells`/`SavePeerCell` (the SQL upsert mirrors the engine's
  arbitration exactly; note: keep comments in `wot.sql` plain ASCII —
  this sqlc build slices query source by bytes over runes and a
  multibyte comment character ate 3 trailing bytes off the generated
  constant); `repository.WoTRepository` reshaped
  (`SavePeerCells`/`LoadPeerCells`). Tests: migration + arbitration pins
  in `wot_stamps_test.go`; Q13 guard (`StaleStampIsNotStaleData`),
  global-across-tags complete pass, silence backstop, arbitration, all in
  `wot_test.go`; black-box chunk-assembly/GC in `rating_test.go`.
- Spec note worth carrying to ticket 07's ADR: the "phantom tag" residual
  gap dissolved — a complete refresh enumerates the sender's ENTIRE
  vector across all tags, so "tag omitted entirely" from a complete pass
  is a retraction like any other; the only un-retracted case left is a
  sender that never sends a complete pass at all, and the 30d backstop is
  that bound. `TestCompletePeerRefresh_IsGlobalAcrossTags` pins it.
- `TrustRefreshAssemblyTTL = 2min` added to `budgets.go` (abandoned
  refresh sequences age out lazily on the next ingest).
