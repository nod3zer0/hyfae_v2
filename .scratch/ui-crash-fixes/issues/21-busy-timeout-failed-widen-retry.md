# 21 — the missing busy timeout; failed widens don't cool down

Date: 2026-12-11 ~18:00. Two fixes from the 16:3x Linux log.

## 1. The native DSN's `_busy_timeout` was documented but absent

`dsn_other.go`'s comment described `_busy_timeout` as "the same
backstop the js DSN carries" — the DSN parameter itself was never
added; only `_foreign_keys=on` rode the wire. Every writer collision
on the multi-connection pool surfaced as an instant `SQLITE_BUSY`:

- `ERROR subscription handler error module=post ... database is locked`
  (the posts pump's ingests)
- `profile: persist kind-0 event ... database is locked` (metadata
  writes lost — retried only if another event arrived later)
- `Discovery ring ingest: database is locked`
- `queued widen tag=news err="... database is locked"` (the widen's
  save burst dying mid-ingest)

WAL gives readers-writers concurrency but ONE writer; the pool's
write transactions serialize on it. A 10s busy timeout per connection
(the js DSN's own value) absorbs those collisions — a writer waits
out another's commit instead of failing the user-visible op. No
semantic change: the wait is bounded and the alternative was the
error the log is full of.

## 2. A failed widen cooled down its tag anyway

The worker's defer stamped `LastDone[tag] = now` unconditionally, so
news's widen — which died ON the storage lock mid-burst — then
blocked every re-enqueue for its 5-minute cooldown while the tag
stayed empty and the queue kept reporting "queued". The worker now
marks the job failed on any member error and the defer skips the
stamp: the next enqueue runs immediately. The cooldown's purpose is
bounding a SUCCESSFUL fetch's cadence, not punishing a failed one.

## Why the 8-at-once tags loaded and the later news didn't

Eight tags fired at once: the first backfill held the semaphore, the
other seven abandoned (ticket 20's pre-queue shape) — but they were
re-fired by the reads' staleness gates and the widen queue over the
following minutes, and each successful widen stamped its cooldown.
news arrived later: its hook fire (ticket 20) enqueued correctly, but
its worker fetch died on the lock and the cooldown then locked it
out — the one shape ticket 21's second fix addresses.

## Verification

post + sql suites green; wasm rebuilt. The live check: no
`database is locked` lines in the next Linux session, and a failed
tag's re-enqueue runs without waiting out a cooldown.
