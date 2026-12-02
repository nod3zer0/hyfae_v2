# 05 — post/feed: sort tiebreak, block/unblock symmetry, backfill bookkeeping, unbounded growth

Type: task
Status: resolved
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
Status: done

### 2026-12-01 — part 2 landed (unbounded growth): ticket RESOLVED
- `wantTargetPending`: prunePending now frees the target when its want ages out — prunePending's own comment ("its target frees for a later re-issue") was the contract; TestBackfill_WantOutcomesMeasuresSilenceCost pinned the leaky shape (expected 2 where its own message described the freed-target behavior) — re-pinned to 1 with the reasoning inline.
- `subscriber.seen`: bounded at maxSeen=100_000 with FIFO eviction (order slice); a duplicate of an aged-out note costs one idempotent store upsert, which is the store's own dedup contract.
- `servequeue` verdicts/junkAt: lazy GC on the admission path (classifyVerdictsLocked), throttled to once per ClassificationTTL — verdicts past TTL and junk strikes past the demote window have no reader left.
- `wiki.handleFeed`: FeedRequest gained `Limit` (default WikiFeedDefaultLimit=200, applied newest-first after the sort). Wire-additive; the frontend's newest-per-article reduction loses nothing.
Verification: `go test -tags sqlite_fts5 ./pkg/v3/network/ ./pkg/v3/modules/wiki/ ./pkg/v3/modules/post/` green.

### 2026-12-02 — closed (part 2 already landed all four items)
wantTargetPending prune, subscriber.seen 100k FIFO cap, servequeue lazy
GC, and the wiki handleFeed Limit field all landed in part 2 — the
stale status line just never moved. The wiki fan-out item is moot: the
wiki module is deleted (ticket 22). Post + network suites green.
