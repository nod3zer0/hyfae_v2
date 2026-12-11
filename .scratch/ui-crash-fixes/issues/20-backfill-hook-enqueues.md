# 20 — the backfill hook enqueues; the locked-db session storm

Date: 2026-12-11 ~17:50. Report: "Linux version also has empty news,
but logout/login and its full and loads no problem" + the log:
SEVEN `tag history backfill: tag X fetched (consulted [])` in one
second, then `database is locked` errors on the subscription
handlers.

## Root cause (the hook bypassed the queue)

The subscription hook (engine.go OnInterestsChanged) fired all seven
newly-subscribed tags in one instant, each launching a raw goroutine
running `BackfillTagHistory` against `backfillSem` — capacity ONE.
Six of seven took the non-blocking abandon (`default:` branch),
reported "fetched (consulted [])" as SUCCESS, and were never retried:
the hook only fires on newly added tags, so those six tags were
silently skipped for the whole session. That is the empty news. The
logout/login "fix" was accidental: re-login re-read the
subscriptions, `OnInterestsChanged` fired again for every tag, and
this time the semaphore was free — the batches went through and the
feed filled. The queue already existed and handles exactly this
shape; the hook was the one caller that bypassed it.

## Fix

`BackfillTagHistory` now enqueues into the widen queue
(`queueWidenForce` — the subscription IS the gate, so the cooldown
must not swallow the first ask for a freshly pinned tag; the in-flight
dedup stays). The queue's Pending map is the retry structure the hook
needed: jobs wait for the single worker, deduped by key, every fetch
budgeted 5s, every save breathed. The engine hook's log line now
reports "queued" (the consulted report rides the next read via
LastConsulted, as with every other widen).

The ffi routing test aligned to the reads-never-network contract:
a cold tag's read answers with the empty wire shape immediately (the
widen enqueues); the enqueue-time plan is what the next read
carries.

## The `database is locked` errors (native tier, same log)

The native pool's WAL gives readers-writers concurrency but ONE
writer: the backfill's save burst + the pool projection's DELETE+INSERT
+ subscription ingests collided on it. Transient — the handlers log
and move on — and the queued-backfill fix removes the sharpest edge
(seven simultaneous bursts become one serialized worker with breaths).
The lost kind-0 write retries on the next metadata event; no separate
retry machinery is warranted at this evidence level.

## Verification

post suite green ×2; ffi routing test green; the 6 pre-existing ffi
failures (DemoSeed ×2, FollowDoesNotFreeze, InitDoesNotBlock,
BootNetworkBackfill, NetState) verified identical at the parent
commit; wasm rebuilt; analyze 0.
