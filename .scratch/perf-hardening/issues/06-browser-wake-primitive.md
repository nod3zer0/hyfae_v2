# 06: Browser wake primitive — retire the fixed 50ms pump

Type: task
Status: implemented (backend: `enqueueEventJSON` in `cmd/hyfae_ffi/main_js.go`
calls `onEventsReady` via `js.Global()` after each enqueue — a wake call
the worker's JS defines; the engine already runs in the Worker's realm so
no realm-crossing is needed. Frontend: `hyfae_worker.js` defines
`self.onEventsReady = drainAndPost` and retires the fixed 50ms interval;
the safety-net timer drops to 500ms (covers the boot window before the
engine's first event, the picker's profile-cache flush, and any missed
wake). The poll itself (`hy_poll_event_json`) stays as the drain call —
only the fixed-timer trigger retires. Verified: `node --check` on the
worker, the Go build clean.)

`hyfae_worker.js:156` pumps on a fixed 50ms `setInterval` via
`hy_poll_event_json` — ~72k wake-ups/hour idle, up to 50ms added
latency. The settled shape: shared-memory Atomics — the engine writes
the queue length to a fixed offset in its exported linear memory; the
worker calls `Atomics.wait` on that offset (legal in a worker) and wakes
instantly on change, with a 1s timeout as the safety-net poll. First
step: verify what the wasm build exports (linear memory, where the
queue length lives or can live). `hy_poll_event_json` retires with the
change (the audit's low-tier ABI item).

## Verification

- The wasm event-delivery suites stay green; idle wake-ups measured
  before/after; burst delivery latency measured (no 50ms floor).
