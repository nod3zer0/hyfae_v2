# 05: backend core infrastructure — codebase-wide review round 1

Parent: map-codebase-review.md. Source: the backend core infrastructure
reviewer (network/ minus fulfiller+backfill, module/, social/,
repository/, FFI root) plus the change-scoped findings from the
tickets 01-03 and 04 reviewers, every finding re-verified by hand
before fixing.

## Fixed

1. **handleRequest nil-pointer race at shutdown** — `cmd/hyfae_ffi/engine.go`
   read the package `eng` var bare while `shutdownLocked` nils it under
   `lifecycleMu`; a request goroutine racing a shutdown panics a cgo
   process. Fixed the `EnqueueRequest` pattern: snapshot under
   `lifecycleMu`, nil-check, log-and-emitError when shutdown won.

2. **Healer relay migration dead code** — `network/healer.go`
   called `h.reroute(Relay{ID: relayID})` with a zero-Type Relay, so the
   RelayOutbox/RelayInbox branch (publish + ApplyMigration, "we follow
   our own move") was unreachable — a congested own outbox relay only
   ever produced a transient CongestionNotice. Fixed: resolve the full
   Relay via `view.RelayByID` before rerouting; unknown id keeps the
   zero-Type fallback (a transient hint is the honest degrade).

3. **Ticker handles discarded** — Healer/Convergence/DeliveryQueue's
   `Start()` kept only `time.NewTicker(...).C`, dropping the handle so
   no Stop() could release it — one leaked runtime timer per service
   per init/shutdown cycle. Fixed: a `ticker *time.Ticker` field next to
   the channel, stopped in Stop(). A nil tick injected by tests keeps
   working (Start only creates when nil).

4. **Stop() never waits for the loop goroutine** — Healer and
   DeliveryQueue's Stop was `close(done)` only, so a mid-run
   heal/drainDue kept running past DisconnectAll. Fixed: a
   `loopDone chan struct{}` closed by the loop goroutine on exit; Stop
   closes done then waits on it (the Subscription cancelAll pattern).
   Convergence deliberately does NOT wait: its first converge dials
   every planned relay and a dial can hang for the connect timeout, so
   a waiting Stop would hang shutdown itself (a waiting version failed
   TestInitDoesNotBlockOnPumpDials). Instead converge() is
   done-aware — it checks `<-c.done` before each Connect and abandons
   the pass, the same self-cancel the pump's own dials follow.

5. **Pump dedup wipe re-arms duplicate notification pushes** — the
   pump's `seen` map is wiped wholesale at 4096, and `sinkNotifier`'s
   store Save is idempotent (INSERT OR IGNORE) but the eventSink
   forward is unconditional, so a note re-observed after the wipe
   re-fires module ingest and a duplicate "notification" push. Fixed:
   `SaveNotification` returns rows-affected (`:execresult`), the
   repository interface returns `bool` (stored fresh), and
   `sinkNotifier` forwards only fresh rows. The notification module's
   handleRaise ignores the bool (its digest is user-retry idempotence,
   not dedup).

6. **shutdownLocked order** — `eng.Shutdown()` ran after
   `netConn.DisconnectAll()`, so an in-flight module handler publishing
   mid-shutdown wrote into connections already torn down. Shutdown now
   runs before the disconnect (engine quiesce, then transport).

7. **repobridge store ops had no deadline** — Get/Snapshot passed the
   caller's context straight into the pool; a stuck SQLite call held
   the heal/fulfill pass indefinitely. Fixed: 5s `storeOpTimeout` on
   both (best-effort surface, the heal loop retries on its own tick).

8. **FulfillOn kept hammering a failed relay** — after a publish
   failure it `continue`d the note loop, which re-read the same relay
   from the plan for the next note too. Now `break`s to the next relay
   (one failure forfeits that relay's remaining notes this pass, the
   heal loop re-plans).

9. **nodes Get/List/Search dropped updated_at** — the repository rows
   read the column but the mappers never copied it onto Node, so the
   stale-replay guard (compare stored updated_at against the incoming
   event) had nothing to compare. Mappers fixed.

10. **widenAuthorFeed error discipline** — both non-blocked Save error
    branches returned nil, silently ending the fetch loop on the first
    bad note (strangers' feeds truncated by one malformed row). Now
    logs and continues, preserving the consulted/widen gate.

11. **ingestComment merge-request leg** — resolveRoot gained the
    third leg (GetMergeRequest) in ticket 03, but ingestComment — the
    subscription path a FEDERATED comment rides — still knew only
    notes and wiki revisions, so a peer's comment on a merge request
    was dropped on arrival (no notification, not in the thread).
    ingestComment now mirrors resolveRoot's three legs; pinned by
    TestComment_IngestAcceptsMergeRequestRoots (alice comments on
    bob's MR via subscription Handle).

12. **ListByDTag SQL fragility** — GROUP BY author+d_tag with
    MAX(created_at) leaned on SQLite's bare-column quirk, and a
    same-second revision pair made the tied rows BOTH appear. Now a
    correlated id-selection subquery (ORDER BY created_at DESC, id
    DESC LIMIT 1 tie-break).

13. **queryByReferences doc seam** — the top-level-only pool
    convention (the DeleteByKindOutsideAuthors rule) was implicit;
    documented at the seam. Latent only: no production caller of
    QueryByTagValues yet.

14. **TestFollow_AddReturnsBeforeSlowListener flake** — the test's
    own select raced `started` (listener goroutine's close) against
    `done` and treated a listener scheduled-before-done as "ran on the
    request goroutine" — a claim the test cannot make; the listener
    runs on its own goroutine (fireFollowsChanged). Rewritten to pin
    the contract that matters: the add returns within 2s while the
    listener is parked on `<-release`, and the fan-out still fires
    asynchronously. Green under `-count=25 -race`.

## Not fixed (recorded, deliberate)

- **Convergence's first converge can race Subscribe's fan-out window**
  — converge's disconnect guard reads `view.Health(id).SubCount`, but
  `incSub` only runs after the fan-out returns, so a pooled-but-not-
  yet-counted relay can be disconnected mid-Subscribe. PLAUSIBLE, narrow
  window at startup. The fix (incSub inside the fan-out) would change
  incSub/decSub balance on failed attempts — needs a dedicated pass with
  tests around the failure accounting; not this batch.
- **`defer cancel()` after RelayConnect** — REFUTED: go-nostr v0.52.3's
  RelayConnect doc states the ctx is used only during the connection
  phase ("Once successfully connected, cancelling ctx has no effect").
- **repobridge ctx bound** — superseded by item 7's 5s timeout.
- **FulfillOn multi-failure bookkeeping** — cosmetic failure counting;
  item 8 fixed the behavioral half (relay hammering).

## Verified clean (per the reviewer, spot-checked)

replanNetPump/standPump/shutdownLocked lock order; NoteStore,
FollowGraph, NetworkView, module registry locking; all ToNote/Parse
wire pairs; withTx rollback and ReplaceAll stale-edition guards.

## Next reports (round 1 continuation, separate tickets)

- Ticket 06 (this directory): the backend uncovered-modules reviewer's
  findings (media precache pinning, relay.add invisible pin, topic
  adoptFor re-dialing user-disabled relays, topic signal-state
  mutation-before-publish, retention stranger budget, dead ops).
- Ticket 07: the frontend shared-plumbing reviewer's findings
  (engine_helper requestId collisions, timeout listener leaks,
  provider race guards, wasm event-race, EnqueueRequest queue-full
  silence, dead aggregated-context flow).
- Ticket 08: the ticket-04 change reviewer's finding (the FAB gating
  removed the every-slice language-filter entry).
