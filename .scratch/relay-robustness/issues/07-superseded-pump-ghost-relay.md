# 07 - A removed relay can stay "connected" until Convergence's next tick

Type: bug
Status: resolved 2026-11-06
Found by: `TestRelayModuleFfiRoundTrip`, seen again on relays-as-trackers
ticket 03 (2026-11-01) while classifying a full-suite failure whose test name had
been lost to log flooding.

## Symptom

`cmd/hyfae_ffi/engine_test.go:495` fails with the removed relay still in
`relay.list` after the full 5 s poll:

```
{"url":"wss://pinned.example","isCustom":false,"relayType":"inbox",
 "source":"discovered","connected":true}
```

The test already polls (engine_test.go:461-470), so this is not scheduling
jitter: the ghost is a **stable state** that persists for at least five seconds,
and by the code's own comment it is only reconciled by Convergence's next
five-minute tick. A user who removes a relay keeps seeing it as a connected
relay for minutes.

Two details in the payload are load-bearing:

- `relay.list` rows are built from `r.conn.ConnectedRelayIDs()`
  (`pkg/v3/modules/relay/relay.go:338`) — the **connection pool**, with `source`
  computed from the pin table at read time. So `source:"discovered"` is not
  evidence of a stray store row: the unpin landed, and the row reads "discovered"
  precisely *because* it landed while the pool still holds the wire. The
  `relayType:"inbox"` survives because it comes from `view.RelayByID`, which
  removal does not delete.
- The failure is bimodal (0.17 s pass, 5 s fail) per relays-as-trackers ticket
  02's measurement — an interleaving, not a timeout that is merely too short.

## Frequency, measured rather than remembered

| Observation | Rate |
| --- | --- |
| 2026-11-01, three `go test -count=2 ./cmd/hyfae_ffi/` runs on ticket 03's change | fail, fail, pass |
| relays-as-trackers ticket 02, `-count=2`, this change **and** its parent `omsqotny` | 2 of 8 invocations |
| `code-quality/review-2026-10-27.md` finding 1 | ~1 in 3 full-suite runs |
| `user-testing-readiness/issues/10` ("fixed in the same push", change `voyxomrx`) | ~1 in 5 |

The last row is the one to distrust: that file records the race as fixed, and the
same race is now reproducing at a *higher* rate than the file measured before the
fix. Either `voyxomrx` closed a different window or it regressed. Verify by
mechanism, do not inherit that file's conclusion — and note that a test which
polls for 5 s cannot distinguish "never fixed" from "fixed the wrong path".

## The three paths that could each be the hole

`relay.list` answers from the pool, so the bug is "who failed to call
`Disconnect`". Three candidates, all confirmed present in the code today:

1. **`handleRemove`'s disconnect is a point-in-time check.**
   `pkg/v3/modules/relay/relay.go:606` unpins, fires the pump replan
   (synchronous teardown, deliberately) and then disconnects *only if*
   `view.Health(url).SubCount == 0` (:623). Any subscription still counted at
   that instant — including one belonging to a pump generation that is still
   dialing and therefore not yet assigned to `stopNetPump`, so nothing tore it
   down — skips the disconnect outright.
2. **`replanNetPump`'s teardown drops subscriptions but never the pool.**
   `cmd/hyfae_ffi/engine.go:1403` increments `pumpGen`, calls `stopNetPump()` and
   drains `netPumpDone` — and calls no `ForgetIdle`. The `ForgetIdle` sweep lives
   only in `standPump`'s *self-cancel* branch (:1609-1628), i.e. it runs for a
   stand that cancelled itself, not for the pump that was current when the
   removal landed.
3. **`dialed()` reports subscription relays, not pooled connections.**
   `startEventPump` builds `dialedList` from `ps.sub.Relays`
   (`cmd/hyfae_ffi/engine.go:1139-1148`) — the relays its subscriptions ended up
   live on. A relay that is pooled without a pump subscription standing on it
   (Convergence's dial plan, a publish or backfill leg, the fallback union) is
   therefore invisible to that sweep, whatever its pool state.

Worth checking before touching any of them: whether `sub.Cancel()` decrements
`subCounts` synchronously. `standPump`'s cleanup does `stop()`, then `<-pumpDone`,
then `ForgetIdle(id)` — and `ForgetIdle`
(`pkg/v3/network/connection_manager.go:693-700`) returns without disconnecting
while `subCounts[relayID] > 0`. If the decrement lands after the pump goroutine
has exited, that ordering makes the existing fix a no-op in exactly this case,
which would explain a "fixed" race at a higher reproduction rate.

## Definition of done

- `go test -count=10 ./cmd/hyfae_ffi/ -run TestRelayModuleFfiRoundTrip` green
  (and `-race -count=5` green). Looping is the *gate*, never the fix: a fix that
  only lowers the probability leaves the state reachable.
- Lengthening the test's 5 s poll is not a fix and must not appear in the diff —
  the bound is what makes the failure read as a state rather than as jitter, and
  raising it hides the product's five-minute recovery instead of removing it.
- A deterministic test at the seam, not a loop: a fake dialer whose dial blocks
  until the test releases it, so the interleaving
  "stand A dialing → remove lands → stand A subscribes/stands down" is
  *scheduled* by the test rather than waited for. It should fail on today's code
  by name, before any product change.
- The fix named by mechanism in the ticket: which of the three paths above was it,
  and why the other two were not — including whether `voyxomrx`'s `ForgetIdle`
  sweep is retained, moved or made unconditional.
- `user-testing-readiness/issues/10`'s "fixed in the same push" paragraph
  corrected (it currently records a closed bug that is open), with the measured
  rates above rather than a fresh guess.

## Notes

- Not caused by relays-as-trackers ticket 03: that change touched no pump, pool or
  relay-module file, and ticket 02 saw the same assertion fail on this ticket's
  parent revision.
- The consequence is user-visible, which is why this is a bug and not a test
  problem: `relay.list` feeds `relayListProvider`, whose `connected` flag the
  notification centre renders as a per-relay status dot and a "connected relays"
  count (`frontend/lib/modules/notifications/notification_center_screen.dart:233`,
  `:247-251`). So a relay the user just removed is reported as connected for
  minutes afterwards, and a removal that visibly "did nothing" invites them to
  press it again.

## Resolution (2026-11-06)

The ghost from a still-starting pump is **path 1**, completed by the retained
self-cancel `ForgetIdle` sweep. `handleRemove` makes its disconnect decision
before the blocked dial inserts a connection and `Subscribe` increments the
sub count. The old stand later observes that its generation was superseded,
cancels its subscriptions, and must then remove its now-idle pooled dials.
Cancelling alone does not evict the pool.

The other two paths do not require another change for this interleaving:

- **Path 2, already-assigned pump:** `replanNetPump` calls its stop handle and
  drains `netPumpDone` synchronously, before `handleRemove` checks `SubCount`.
  Its teardown therefore already lets the removal-time disconnect run. No
  duplicate pool-wide sweep is added there.
- **Path 3, ownership of `dialed()`:** the list is the deduplicated union of
  `ps.sub.Relays` across this stand's subscriptions. The scheduled target is in
  that union and is forgotten. A connection independently pooled by a publish,
  backfill or Convergence has a different owner and is not silently claimed as
  this stand's dial; this test does not make `dialed()` a general pool sweep.
- `Subscription.Cancel` closes `done`, invokes the per-relay cancels, and calls
  `decSub` synchronously before returning. The later `wg.Wait` only closes the
  output channel. `TestSubscribe_CancelDropsSubCountSynchronously` checks the
  zero count *before draining Notes*, then unpins and successfully forgets the
  connection. Deferred cleanup therefore does not make the sweep a no-op.

`voyxomrx`'s `ForgetIdle` behavior remains in `standPump`, conditional on the
stand being superseded. `ForgetIdle` still preserves live subscriptions,
re-pinned relays, and the fallback fleet. Ordered pin listeners also remain:
refreshing the self relay list before replanning prevents a removed relay from
being planned again from stale self-list state. The scheduled regression below
specifically isolates the pooled late-dial cleanup; listener sorting alone was
not accepted as a demonstrated reproduction of this bug.

`TestRelayRemovalWhileSupersededPumpIsDialing` drives the public FFI add,
remove and list operations. It holds `startMu` so a pump cannot reuse the
initial `relay.add` connection, disconnects that direct connection, arms a fake
target dialer, and releases pump starts. The target `Dial` is then blocked until
after `relay.remove` returns. A second gate waits for the subsequent
`Conn.Subscribe`: without this, an immediate list response could falsely report
absence before the late goroutine inserted into the pool.

- With the production cleanup: the scheduled regression passed `-count=10`.
- Negative control with only the `ForgetIdle(id)` call replaced by `_ = id`:
  the same scheduled test failed after five seconds with the target reported as
  `source:"discovered", connected:true`. The production call was restored.
- `go test -tags sqlite_fts5 ./cmd/hyfae_ffi -run
  '^TestRelay(ModuleFfiRoundTrip|RemovalWhileSupersededPumpIsDialing)$'
  -count=10`: passed.
- The same selection with `-race -count=5`: passed after protecting the
  `Rendezvous.coord` interface with `coordMu`. The first run had found a real
  read/write race between the running relay-list worker's `recorder()` and the
  composition root's `SetCoordRecorder`; locking that install/read pair was
  required to make the ticket's race gate green.
- `TestPinsChangedListenersFireInRegistrationOrder` and
  `TestRemoveUnpinsAndDisconnectsWhenNoLiveSubscription`, each `-count=10`:
  passed.
- `go test -tags sqlite_fts5 ./pkg/v3/network ./pkg/v3/modules/rendezvous
  ./pkg/v3/modules/relay`: passed. `go test -tags 'sqlite_fts5 nop2p'
  ./cmd/hyfae_ffi`: passed.

The five-second bound was not lengthened. These are process-level regressions
with fake relay transports; no claim is made here about a rendered frontend or
a live remote relay. Earlier untagged broader-suite commands failed their
SQLite fixtures because `sqlite_fts5` was missing; the corrected tagged runs
above are the recorded results.
