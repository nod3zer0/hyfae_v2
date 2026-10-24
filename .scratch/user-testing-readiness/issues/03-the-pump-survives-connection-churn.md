# 03: The ingestion subscription must survive connection churn

Type: task
Status: resolved

The standing event pump (`cmd/hyfae_ffi/engine.go`, `startEventPump`) stands
three raw subscriptions — `conn.Subscribe` at `:815` (kind:1, author-scoped),
`:826` (posts REQ) and `:846` (the ADR 0036 control REQ). A raw
`conn.Subscribe` is bound to that connection: when the socket drops — laptop
lid, network handoff, relay restart — the subscription dies with it and nothing
re-stands it. The only churn-tolerant path in the file is the want-list
subscriber (`network.NewSubscriber`, `:1490`).

Compounding it, `:796` computes `since := time.Now().Add(-time.Minute)`. So on
reconnect the app asks for the last sixty seconds, and everything that landed
during the gap — including DMs — is gone from that node's view until some other
path pulls it. There is no such path yet: the pull side is
`relay-topology/issues/06`, and this ticket deliberately does not pre-empt it.

On the browser tier this is the normal case rather than the exception: a tab
backgrounded for ten minutes, or a mobile browser evicting a socket, currently
means a silently stale feed for the rest of the session.

## Do

- Move the pump's three subs onto the churn-tolerant subscriber (the same
  `network.NewSubscriber` the want-list uses), so a dropped socket re-stands
  the subscription on the replacement connection instead of going quiet.
- Persist a per-stream watermark (last event time actually delivered, per
  subscription) and use it as `Since` on the next stand, so the reconnect
  window is "since I last saw something" rather than "since one minute ago".
  Cap the catch-up (a tab closed for a week must not replay a month on the next
  open) and say where the cap lands.
- State the residual in the pump's `Known limitations` comment (`:750-757`):
  a gap wider than the cap is a pull-path problem, and name ticket 06.

## Tests

- A scripted two-hub test: stand the pump, kill the connection, publish,
  reconnect, and assert the event arrives (it does not today).
- A watermark test: an event delivered at T moves the next stand's `Since` to
  T, and the catch-up cap is honoured.

## Answer

### The premise was wrong, and the wrongness mattered

The ticket says "the only churn-tolerant path in the file is the want-list
subscriber". There is no churn-tolerant path. Three doc comments promised one —
`ConnectionManager.Subscribe` ("callers that want the stream kept alive across
relay churn should use Subscriber instead of calling this raw"), `Subscriber`
("re-establishing them on the ConnectionManager whenever relays drop or rotate")
and `Subscription` ("managed, kept alive across relay churn") — and nothing
re-established anything. All three are corrected as part of this change.
`Subscriber.Subscribe` calls the same `conn.Subscribe` and forwards the channel.

What actually happens on a socket drop: go-nostr closes `sub.Events`,
`wssConn`'s forwarding goroutine returns, and the *per-relay leg* inside
`Subscribe` returns with it — while `Subscription.Notes` stays open, because only
`Cancel` closes that one. So the caller keeps holding a live-looking subscription
that will never deliver again for the life of the process, and **the drop is
visible only on the leg channel, which nothing outside `pkg/v3/network` holds**.
That is the reason the fix lives in the network layer rather than in the pump:
the pump cannot re-stand what it cannot detect. Moving it onto `Subscriber` would
have changed nothing about churn, while costing the pump the per-subscription
identity it needs (which stream a note arrived on drives both the per-stream
cursor and the discovery-ring routing) and trading `range sub.Notes` for
`Subscriber.Drain()`'s poll queue. Checked, not assumed: no module subscribes the
coordination kinds `Subscriber.ingest` swallows (congestion, migration, 21000-21005
— only `pkg/v3/modules/rendezvous`'s *test* mentions them), so ingestion was not
the obstacle; the obstacle was that the ticket's fix did not exist.

### What was built

Two layers, because a dropped socket and an absent process are different failures
with different owners.

**`pkg/v3/network/subscription_liveness.go` (new).** `ConnectionManager.Subscribe`
now owns each endpoint's leg for the subscription's whole life: when the push
stream dies it records the failure in `NetworkView` (which is what `RelayHealth.LastErr`
and ticket 02's `SeedReport` read — this layer has no logging, so a recorded reason
is the only way the event is visible at all), releases the dead leg, evicts the dead
connection from the pool, backs off (`subRetryBackoff`: 1s → 1m), re-dials and
re-stands the REQ **from its own watermark** into the same merged channel. It returns
only on cancel, which is what makes the caller's `WaitGroup` — and therefore
`Subscription.Notes`' close — mean "cancelled" rather than "the relay hung up".

Three boundaries, each tested:
- **A bounded filter is not re-stood.** `Until` set, or `QueryHistorical`: a stream
  that closes after delivering a finite result is the relay finishing the job, and
  re-standing it would re-run a completed query once per backoff step forever. Every
  standing subscription this app has (the pump's live tails, the want-list responder)
  is open-ended, so the asymmetry is free.
- **Cancel wins the race.** The backoff wait and the in-flight REQ both check `done`,
  so cancelling during a re-stand stands nothing further and leaks no orphan REQ.
- **No leg is released twice.** `Conn.Subscribe`'s cancel promises to close its
  channel, so a double call is a closed-channel panic; the entry leg belongs to the
  subscription's own `cancelAll` and only legs this file stands are its to release.
  (This file got this wrong first and a test fake's panic said so.)

Eviction is not tidiness: `dial` hands back whatever is pooled without probing it,
and go-nostr's `Relay` never redials itself — its read loop nils its own connection
on teardown, after which every REQ on that object answers `not connected to <url>`
for the rest of the process's life. A re-stand that reused the dead pooled socket
would fail and back off forever on a relay perfectly willing to talk on a fresh
connection. It is deliberately *not* closed: one pooled connection per relay is
shared by every subscription's leg and every in-flight query on it.

**`cmd/hyfae_ffi/pump_watermarks.go` (new) + engine plumbing.** Each watermarked
stream remembers the newest event it *delivered* (not merely received — a note the
engine never saw has not been read, and moving past it makes the loss permanent) and
asks from there next stand. Two streams, two cursors (`pump_watermark_posts`,
`pump_watermark_control` in the `settings` kv — the store's only string-keyed value
slot, so no new table for two integers), written through a 5s throttle with an
unconditional flush on stop. The one-minute overlap survives as the **floor**: the
cutoff is the older of watermark and "a minute ago", so a node that was current a
second ago still asks its skew window and a node back after a week asks for the
week. Duplicates are free (the pump dedups by note id before delivering).

The discovery sub is deliberately **not** watermarked: its ring holds the newest
`discoveryRingSize` strangers' posts precisely so a cold graph is not silence, so
resuming it from a week-old cursor would spend the whole ring on samples the reader
has forgotten and re-dial the firehose the posts sub's authors filter exists to
avoid. It keeps the plain one-minute tail.

### The cap, and where it lands

Seven days (`network.DefaultSubscriptionCatchUpCap`), measured from the moment of
the stand rather than the moment of the drop, and shared by both layers so they
cannot drift. A week of the control kinds (replies, ratings, labels, wiki
revisions, gift wraps — low-rate kinds) is a retrievable amount; past a week, "catch
me up on the live tail" has stopped being a subscription's job and become the pull
path's (want-list broadcast, backfill, ADR 0015), which is what
`relay-topology/issues/06` is for. That residual is now stated in the pump's own
`Known limitations` comment, per the Do list.

### A bug the tests caught before it shipped

`since()` compared a never-used stream's **zero** watermark against the overlap
window, and the zero time is Before every instant there is: every first run of a
fresh install would have asked each relay for the full catch-up **week** instead of
the minute — the "a relay streams its whole database at app start" regression,
arriving through the fix. Existing pump tests could not see it because they pass
`nil` marks (the nil receiver returns the overlap early); it only fires with a real
store and no row, i.e. every real first run. `TestPumpWatermark_WithoutMemoryItAsksTheOrdinaryOverlap`
pins all four no-memory shapes now.

### Tests

`pkg/v3/network/subscription_liveness_test.go` (new; a `dropConn` whose feed the test
hangs up by hand, since nothing in the existing fakes can express "this stream died
while its subscription is still standing"):
`DeliversAcrossADroppedConnection` (the ticket's kill-the-connection-then-publish
demand, plus that the stream keeps delivering afterwards and closes only on Cancel),
`DeadConnectionIsEvictedSoTheReStandRedials` (two dials, then an ordinary `Connect`
reuses the re-stood one), `KeepsRetryingThroughDialFailuresAndRecovers`,
`ALostStreamIsRecordedAsAFailedRelay` (marks not-alive, names the reason, clears it
on the next successful dial), `ReStandAsksFromTheLastDeliveredEvent`,
`ReStandNeverAsksBeyondTheCatchUpCap`, `BoundedRequestIsNotReStood` (both bounded
forms), `CancelDuringBackoffStandsNoNewRequest`, `NoLegIsReleasedTwiceAcrossReStands`.

`cmd/hyfae_ffi/pump_watermarks_test.go` (new): the window shape (no memory, watermark,
older- and future-stamped events, overlap-as-floor, cap, production cap == network
cap), two independent cursors, the checkpoint surviving a store close-and-reopen,
an unreadable row degrading to a first run, the write throttle plus flush-catches-up,
and `TestStartEventPump_ResumesEachStreamFromWhatItReadTo` — a real pump, real engine
and real file store, where a kind:1 delivered at T makes the restarted posts REQ ask
from T while the control REQ, which saw nothing, keeps the ordinary window. It builds
a fresh `pumpWatermarkSet` for the second stand, so the assertion travels delivery →
settings row → read-back → wire rather than only the in-memory half.

### Verification

Each package green at `-count=5` (19.6s network, 11.3s FFI), and both packages green
in a single invocation at `-count=2` — the packages share fixed test ports, so the
combined shape is the one worth repeating (see remainders). `go build ./...`,
`go vet ./cmd/hyfae_ffi ./pkg/v3/network ./pkg/hyfsim`, and the browser tier's
`GOOS=js GOARCH=wasm go vet -tags nop2p ./cmd/hyfae_ffi ./pkg/v3/network` all clean.

### Two pre-existing flakes fixed on the way

Both in `connection_manager_test.go`, both live only because `fanOutEndpoints` dials
a plan's endpoints concurrently: `multiConnDialer` advanced its slot counter and
called `onDial` unsynchronised, so `TestSubscribe_EmptyPlanIncludesPinnedRelays`
intermittently reported a fallback set with the pinned relay missing (a lost append,
not a missing dial — it reproduced within ~10 runs and is gone now); and
`TestDial_ConcurrentDialsToTheSameRelayCollapseToOnePooledConnection` passed a nil
`*fakeConn`, so when the race went the interesting way the loser's `Close()`
dereferenced nil and took the whole package down with a SIGSEGV.
`fakeConn`'s lazy subscription channel and its close counter are now under its
existing mutex for the same reason.

### Remainders, stated rather than hidden

- **The merged channel closes on Cancel only.** A bounded subscription whose stream
  finished leaves `Notes` open with nothing more coming, so a caller reading one
  should Cancel rather than range and wait for a close that means intent, not
  exhaustion. Predates this change; now documented on `Subscription` and pinned by
  a test.
- **One idle socket per relay-CLOSE.** A relay that ends a single REQ while keeping
  the websocket open leaves that shared socket open and, for this subscription,
  unreferenced; this layer has no refcount on the pool to decide otherwise. Chosen
  over closing, which would kill other readers' live paths on the same relay.
- **Plan-level churn is still each owner's trigger.** Re-standing keeps a *planned
  endpoint set* alive; a plan that has gone stale (a relay rotated out, new outbox
  knowledge) is a replan — the pump's pins/follows/convergence hooks, a `Subscriber`
  caller's own re-subscribe. `Subscriber` itself has no such trigger, and the
  corrected comments say so instead of implying one.
- **`-race` is not a usable gate on this package.** 8 warnings, all go-nostr v0.52.3
  racing its own `Relay.Connection` teardown write against `Relay.close`'s read,
  reached from every live-dialer test (`WSSDialer.Dial` + `wssConn.Close`); none in
  this ticket's code. Worth an upstream issue, not a local workaround.
- **One FFI-suite failure, unreproduced.** The first combined `go test` after the
  new tests failed once, with no `--- FAIL:` recoverable from the output tail. The
  run immediately before it had ended in the SIGSEGV described above — a test binary
  killed mid-flight while the yggdrasil test service had its fixed ports 4001/4002
  bound — so a leftover listener is the likely cause; 8 subsequent runs, including
  three with both packages in one invocation, passed, and nothing is bound there now.
  Recorded as the likely cause rather than closed: the suites' fixed ports are a
  standing isolation hazard if anyone wants this made deterministic.
