# Ticket 09: codebase-review round 2 — fix-regression batch

## Context

The fix-regression reviewer re-reviewed the four round-1 changes
(pnytnzwx ticket 05, svpylunr ticket 06, ppqlkwls ticket 07,
tsvyqtpp ticket 08) — not for new features but for regressions and
incompleteness in the fixes themselves. Every finding re-verified by
hand against the code before fixing (the standing rule). The report
also verified a long list of round-1 fixes as correct (topic
publishEdition, relay handleList dedup, postAuthor, media precache,
requestId counter, wasm tier, provider guards, wasm bridge buffer,
shutdown ordering, and more) — those need no action.

## Findings and verdicts

### 1. The refused-send path leaked its listener (CONFIRMED, FIXED)

`EngineHelper.sendRequest`'s refused-send branch threw BEFORE the
`try`/`finally` that owns `unawaited(subscription.cancel())`, while
its comment claimed "The subscription is still cancelled below" — the
exact listener leak ticket 07 set out to fix, reintroduced on the
full-buffer/torn-down-engine path. Verified by reading
engine_helper.dart:85-98 (the old shape).

Fix: the whole send + status check + await moved INSIDE the
`try`/`finally` — the finally's cancel now covers the refused-send
throw (and an `engine.send` itself throwing, a case the old shape
also missed). Pinned in engine_helper_test.dart's refused-send test:
a broadcast controller with `onCancel: () => detached = true`, the
flag asserted after the throw (pumpEventQueue first — the cancel is
deliberately not awaited).

### 2. StateError escaped every `on Exception catch` (CONFIRMED, FIXED)

`StateError` implements `Error`, not `Exception` — the ticket-07
refused-send throw (and the onDone `completeError(StateError(...))`
at stream close) sailed past every `on Exception catch` in the app
(~30 sites: wiki providers, settings, composers, tag providers...)
and crashed the screen instead of showing its error state. Verified
by grep: 30+ `on Exception catch` sites; the file's own convention
(sendQuery at 138/147) is plain `Exception`.

Fix: both runtime throws are now `Exception(...)`. The FFI/wasm
engine-init `StateError`s (hy_init failed, send-before-initialize)
stay `StateError` deliberately — startup invariants, not runtime
failures an error branch should swallow. Test updated to match, with
the assertion tightened: `allOf(isA<Exception>(), isNot(isA<TimeoutException>()))`
— TimeoutException also implements Exception, so the isNot guard is
what pins fail-fast vs a timed-out wait.

### 3. TestEnqueueRequestReportsRefusal raced the live eventLoop (CONFIRMED, FIXED)

The full-buffer leg filled `reqQueue` with `q <- "not json"` while
InitEngine's unconditionally-started `go eventLoop` drained it — the
fill might never complete, the leg could hang. Verified by reading
InitEngine (line 518 starts the loop unconditionally) and the test.

Fix: `startEventLoop` is now a package var (default: the real `go
eventLoop(...)` launch); the test swaps in a no-op for its engine so
the fill owns the queue exclusively, restoring the real loop after.
A restored loop that drained malformed filler is inert either way
(log and continue, no handlers, no events). Green -count=25.

### 4. Healer.Stop's wait could stall hy_shutdown N×10s (CONFIRMED, FIXED)

The ticket-05 fix made `Healer.Stop` wait on `loopDone` — correct
(the heal must not outlive teardown) — but the FFI root's
`shutdownLocked` calls it while holding lifecycleMu AND pumpMu, and
a heal pass probes every pooled relay with a WSS timeout up to
defaultWSSTimeout = 10s. A pass of hung relays stalled shutdown
N×10s under both locks. Verified: shutdownLocked's Stop call at
engine.go:1529-1530, the wait in healer.go Stop, the per-relay probe
in heal.

Fix: the heal pass is now done-aware (Convergence's converge rule) —
a `select { case <-h.done: return; default: }` before each probe.
The wait contract stands (Stop still waits on loopDone, so the
in-flight probe finishes before teardown proceeds); the stall is
bounded to the ONE probe already in flight. Pinned by
TestHealer_HealAbandonsRemainingProbesAfterDone: two pooled relays
whose probes gate on shared channels (map iteration order is
irrelevant — exactly one probe can park while the other is in
flight), done closed mid-probe, heal must return after the parked
probe releases AND never probe the second relay (a synchronous
signal-post into a buffered channel makes the never-two assertion
deterministic). Green -count=5 -race.

### 5. Composing-slice FAB accent ignored an active language filter (CONFIRMED, FIXED)

Ticket 08's accent tracked dial neutrality only on composing
slices, but the understood-languages filter is every-slice (the
sheet's own design) — a language filter active on a composing slice
left the FAB unaccented. Fix: neutral = dials neutral (composing
slices only) AND no languages narrowed (every slice).

### 6. Bridge pendingEvents unbounded + sink never cleared on shutdown (CONFIRMED as defense-in-depth, FIXED)

The pre-sink buffer's window is real but bounded (boot to onEvent
attach); the cap (MAX_PENDING_EVENTS = 500, oldest-first drop with a
loud warn) is the backstop for the pathological never-attaching-sink
case. shutdown() now clears eventSink and pendingEvents — a
post-shutdown flush into a stale sink would deliver events from an
engine that no longer exists (the Dart side tears its subscription
down at shutdown too; this is the glue-side half).

### 7. Stale comment hid a fail-open on a store outage (CONFIRMED — and the code under it was wrong too, FIXED)

`checkSelfLabel`'s `if err != nil { return nil // not held as a
note }` predates the wiki-revision leg of postAuthor (ticket 06):
with revisions resolvable, err != nil is now ONLY genuine store
failures, and returning nil there silently skipped the author
exemption on a store outage — fail-open on an integrity rule, not
just a misleading comment. Fix: the error propagates wrapped
(fail-closed, the module's own error discipline). An id held
nowhere still resolves to ("", nil) inside postAuthor and reaches
the no-author-rule path.

## Not fixed / recorded

- None outstanding from this report. All 7 findings processed: 7
  fixed, 0 refuted.

## Suites

Backend full tree serial (build + vet + go test -p 1) green; wasm
tier builds with nop2p; frontend tests + analyze (recorded on
landing).
