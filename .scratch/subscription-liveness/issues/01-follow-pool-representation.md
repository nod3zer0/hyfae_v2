# 01: Replace author freshness rotation with pool-representation maintenance

Type: task
Status: open
Fixes: day-zero infinite loop, duplicate asks, and quiet-author starvation

## Change

Replace `Backfill.rotateAuthorFreshness`'s emission-driven loop with a bounded roster pass whose stop condition is authors visited, not wants emitted. One sweep visits each selected roster position at most once and emits at most one repair per author. The implementation must handle all-day-zero and fewer-than-eight rosters without wrapping.

The follow plane reads materialized trusted-pool representation and does only enough scoped relay replay to meet that author's current representation target. Pool depth/minima come from `.scratch/materialized-pools/spec.md`; do not duplicate those constants here. Latest-observed timestamps and current/previous ISO-week counts may identify a deficit or avoid an unnecessary read but do not turn this into an archival sync.

Persist per-author schedule/start/cursor, attempt, successful source response, next due, and last error. A quiet author and a cold author get the same fair one-hour healthy-network maintenance ceiling as a firehose author. Follow changes, restart, and resume reconcile immediately without replaying an unrequested archive.

Ordinary follows do not maintain an open content-want archive. Opening a profile changes scope and is ticket 05.

## Acceptance

- All-day-zero, 1/7/8/9-author, list shrink/growth, and mixed quiet/firehose tests terminate and never duplicate within one pass.
- A stalled store/replay source produces an error/degraded state, not a stuck scheduler or false success.
- 1,000 follows all receive a maintenance turn within the declared healthy-network ceiling; measured per-author overdue age proves it.
- Retrieved candidates are enough for representation; remaining old posts are demonstrably still absent until profile entry.
- Sweep ticker, live pump, and subsequent backfill legs continue after every day-zero case.
