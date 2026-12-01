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
