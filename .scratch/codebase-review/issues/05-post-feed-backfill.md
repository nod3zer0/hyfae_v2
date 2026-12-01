# 05 — post/feed: sort tiebreak, block/unblock symmetry, backfill bookkeeping, unbounded growth

Type: task
Status: open
Priority: P0
Source: review P0 #8, #9, #17, #18

- `post.go:2637` author-feed sort lacks the (timestamp, event-ID) tiebreak its cursor contract (`:627-631`) and the tag-feed sort (`:3540-3545`) require — same-second cohorts skip/duplicate across pages.
- `blockTag` resolves the alias group (`:1981-1998`), `unblockTag` doesn't (`:2001-2008`) — resolve the same group in `handleUnblockTag`.
- Backfill: tick-path sweep bypasses the `inFlight` guard (`backfill.go:507-516` vs `934-955`); `checkRepliesReady` deletes off a stale snapshot (`:1287-1325` — use `completePendingID` compare-and-delete shape); random eviction contradicts "oldest evicted" (`:1569-1588`, `:1629-1634` — copy `Fulfiller.servedRequesters` FIFO); Backfill/Fulfiller tickers never `Stop()`ed (`backfill.go:500`, `fulfiller.go:1352`).
- Unbounded state: `wantTargetPending` never pruned (`:1410-1414`); `subscriber.seen` grows forever (`subscriber.go:70-71,413-417`); `servequeue` verdicts/junkAt never removed (`servequeue.go:53-55`); `wiki.handleFeed` unbounded revision fan-out (`wiki.go:977-1001`).

Acceptance: pagination test with same-second cohorts; block/unblock symmetry test; growth capped under a long simulated run.

## Comments

## Comments
### 2026-12-01 — part 1 landed
- Author-feed tiebreak: the drifted site was the TAG-feed sort in `notesByTagSet` (post.go:3542), not listAuthorFeedNotes — the author and object sorts already had it. Tag feed now matches the FeedCursor contract.
- `handleUnblockTag` resolves the same acceptedAliases group as `handleBlockTag` — they are inverses now.
- Backfill: `Loop`'s tick path routes through `sweepNow`'s inFlight guard (was calling sweep() directly — two concurrent sweeps); `checkRepliesReady` uses completePendingID's compare-and-delete so a re-registered ask survives a stale-snapshot completion; `pendingClaims` and `deliveredPeers` evict FIFO (order slices + compaction, Fulfiller.servedRequesters discipline) instead of random map picks.
- Backfill/Fulfiller tickers are `*time.Ticker` and `Stop()` now stops them (runtime-timer leak; the four siblings already did).
Status: still open — unbounded-growth half remains (wantTargetPending prune, subscriber.seen cap, servequeue verdict GC, wiki handleFeed revision fan-out).
