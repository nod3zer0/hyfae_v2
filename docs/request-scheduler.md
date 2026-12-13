# Request scheduling and interactive reads

The engine's request scheduler keeps ordinary application work responsive while feed refreshes and background ingestion are active. It orders requests without changing module operation types or creating another transport. The main consumers are the native FFI and WebAssembly engine shims in `backend/cmd/hyfae_ffi`.

## Request metadata

Two optional keys in the JSON payload affect scheduling. Module decoders ignore them.

| Key | Meaning |
|---|---|
| `_priority: "interactive"` | A latency-sensitive query opened by the reader, such as a thread, quoted post, profile, boost list, identity, or raw event. |
| `_intent` | A latest-wins scope for visible reads. Feed controllers use scopes such as `feed:<cacheKey>`. The scope also controls supersession and exact-request coalescing. |

The keys are independent. A query can use either one alone or both together. Commands do not use either key for lane selection. `requestMeta` parses both keys in one JSON unmarshal when a query is registered.

## Dispatch order

Before every dispatch, the event loop drains the requests already waiting in its arrival channel into four lanes. Each lane is FIFO. Lane selection uses this order:

1. **Commands** — mutations and publish actions.
2. **Interactive queries** — queries carrying `_priority: "interactive"`.
3. **Visible reads** — queries carrying `_intent`, including feed refreshes.
4. **Ordinary queries** — all other queries, including background reads.

This gives reader-opened post, profile, and raw-event reads priority over feed work without changing the feed's rendering, cancellation, or pagination behavior.

### Ordinary-query aging

An ordinary query older than 250 ms is promoted ahead of visible reads. This prevents a continuous feed from starving background or otherwise unmarked work indefinitely. The check happens after the command and interactive lanes, so it never delays either of those lanes. If no visible read is waiting, ordinary queries dispatch normally regardless of age.

## Latest-wins, coalescing, and cancellation

`_intent` controls request lifetime as well as lane selection:

- A newer query with the same intent key supersedes older outstanding queries with that key. Different cursors or filters intentionally supersede rather than share execution.
- An exact duplicate intent-scoped query—same module, operation, and raw payload—coalesces with the outstanding leader instead of executing twice. Each waiter receives the shared result with its own request ID.
- Commands never supersede or coalesce through `_intent`.
- Cancelling a leader retires its waiters. Cancelling any request is idempotent and prevents a late answer from being delivered.
- Request IDs are registered before the request enters the queue, so cancellation cannot miss a request that has not yet been dispatched. The event loop also skips requests already cancelled before execution.

Interactive priority does not change these rules.

## Execution bounds

Scheduling order is separate from execution admission. At most **eight** foreground operations execute concurrently. A request that cannot obtain a slot within **three seconds** receives `engine busy: queue full`; the frontend converts this into `QueueFullException` rather than retrying the same congestion. Cancellation also abandons the admission wait.

Slow-operation logs distinguish time waiting to enter the scheduler, time waiting for an execution slot, execution time, and total time. This makes feed queueing distinguishable from a genuinely slow module operation.

## Source and regression coverage

- Lane construction and selection: `backend/cmd/hyfae_ffi/request_scheduler.go`
- Metadata, registration, dedupe, cancellation, and admission: `backend/cmd/hyfae_ffi/engine.go`
- Lane-order tests: `backend/cmd/hyfae_ffi/request_scheduler_test.go`
- Signed own-post and quote raw-event coverage: `backend/pkg/v3/modules/post/raw_persistence_test.go`
- Real-WASM interaction coverage, including quote/raw and own-profile reads: `tool/e2e/lib/flows/interactions.dart`

The intended invariant is: **interactive user work may preempt queued feed work, but feed refresh storms and ordinary background work must not change mutation semantics, suppress results, or make reader-opened surfaces unusable.**
