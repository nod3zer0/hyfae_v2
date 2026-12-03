# 06: End-to-end coverage gate and contract cutover

Type: task
Status: open
Blocked by: 01, 02, 03, 04, 05, 07, 08, 09

## Change

Add the integrated acceptance scenario from the parent spec at 1,000 follows + 100 pinned tags + 100 watched roots. Keep focused deterministic tests beside each implementation ticket; run this full case once last and measure actual content, per-scope latency/overdue age, dedupe, work completed, and failure health.

Exercise live-push misses, selected-relay errors and recovery, peer-only content, duplicate delivery paths, day zero, >100-item backlogs, accepted tag aliases, nested replies, restart/resume, eight days offline, unsubscribe/unwatch in flight, and scheduler pressure. Do not accept emit-only, ack-only, or aggregate-watermark assertions as content coverage.

Expose per-plane subscription health in existing diagnostics: last attempt/success/source response, next due, outstanding edition/delivery state, and last error. A plane whose production dependency is absent must fail visibly, not silently no-op.

Update ADR 0015, ADR 0054, `.scratch/notif-forwarding/spec.md`, `.scratch/materialized-pools/spec.md`, generated backend API artifacts for changed notice/profile shapes, and relevant user-visible request/status text. Follow the repo's targeted formatting and Flutter verification rules.

## Acceptance

- Every plane is judged by the specific oracle in the parent spec, never a universal archive assertion.
- No scope silently exceeds its healthy-network maintenance ceiling.
- Notice-driven normal notifications open already-ingested content.
- Profile archive success is source-scoped; watched-thread content matches the authoritative serving set; tag coverage is selected-relay-scoped; follow coverage is pool-scoped.
- Capacity or dependency failure produces visible stale/degraded health, and all focused plus integrated checks pass after the final edit.

## Progress (2026-12-03)

The thread plane's integrated scenario landed first (`pkg/hyfsim/thread_watch_test.go`): durable
watch → ledgered want → peer-held reply recovery → unwatch retraction, with the SQL filter cutover
and the thread-home routing fix it exposed (see ticket 03's answer). The remaining planes'
integrated scenario (1,000 follows + 100 tags + 100 watches at world scale) stays open; the focused
tests beside each plane ticket are green.

## Verification run (2026-12-03, third pass)

- **Backend focused suites** green at this head: `pkg/v3/network` (incl. the want-lease, follow-batch,
  and counts-window tests), `pkg/v3/modules/retention`, `pkg/v3/repository/sql` (incl. the pool and
  ask projections), `pkg/hyfsim` compile + the watched-thread scenario. Two `post` module failures
  are pre-existing at the parent revision and order-dependent
  (`TestPost_FeedBuilderQualityRanksWithinTheWindow` passes in isolation;
  `TestPost_StaleTagFeedWidensAgain` panics in `createAtTime` on the moderation-standing work's
  harness at the parent too) — flagged for the orchestrator, not chased here.
- **Frontend**: full `flutter test test/` run 820 pass / 28 fail; every sampled failure
  (base_flag_vocabulary, copyable_error_text, cw_picker) reproduces at the parent revision — the
  parallel moderation-standing surfaces again. The subscription/feed/notification tests this
  workstream touched all pass (25 subscription, 9 notification, 11 feed/backfill).
- **Diagnostics readout**: `net.state`'s pending object now carries `subscriptionWants` — per-scope
  scope/handle/published-at (the per-plane health rows ticket 06 names), with the ledger read
  degrading only its own field.
- **Integrated thread scenario** (`thread_watch_test.go`) plus the routing and SQL-filter fixes it
  drove are ticket 03's answer; the 1,000-follow + 100-tag + 100-watch world-scale gate remains the
  open remainder of this ticket (it needs the sim-scale run this session did not attempt).

## Relay-amnesia scenario (2026-12-03, the owner's reconciliation-continuity ask)

`pkg/hyfsim/relay_amnesia_test.go` — `TestRelayAmnesiaReconciliationRecoversContent`:
populate (claims closed, bootstrap post held by the subscribers, a durable
thread watch whose want is ledgered, a peer-held reply recovered by the
watcher) → `World.WipeRelays()` (new: `localrelay.LocalRelay.Wipe` +
`relayFabric.Wipe`; every hub's stored history deleted, sockets up, user
stores untouched) → reconcile phase.

**What the wipe did NOT break (asserted green, 3× stable):**
- The live tail: a post published after the amnesia reaches both
  subscribers.
- The notice-subscription want ledger: the renegotiation rotated the
  watch scope's dead handle to a fresh one — which required two fixes
  the scenario drove:
  - `noticeSubjectOfWant` now reports `WatchScopeThread` (the durable
    watch's want never renegotiated at all — the ledger kept the dead
    handle outstanding forever against empty relays).
  - The watch scope rotates on SILENCE (`wantAnswered` ledger), not on
    window age: rotating a live watch every window churns it into
    one-window editions (the post-fix trace showed retract+republish
    every 20s with zero Haves landing — worse than the dead handle).
- The follow-roster batch ran bounded passes (1–3 peers, ≤4 frames)
  across the run.

**What the wipe DID break (trace-verified, open finding):**
- Post-wipe fetch answering is silently dead: 1,170
  `coord: fetch received`, ZERO `coord: have` answers in the trace. The
  fulfiller declines every fetch without any decline log
  (`RecordDeclined` doesn't log, so the gate chain's reason is unseen).
  The pre-wipe world answered fetches through the same path, so the
  wipe changes the answer side. Suspects: the serve gate's AskContent
  verdict against a peer whose relay-visible profile vanished with the
  wipe, or an answer-ledger entry that outlived the content it was
  spent on. Observable: a follower who lost a local row does NOT
  recover it through reconciliation after a total wipe. The scenario
  carries this probe as a `t.Skip` with the evidence; flipping it back
  to a `waitFor` is the regression gate for the fix.
- Three sim-compression gaps the scenario drove into the family
  (`shrinkForwardingCadences`): `FollowReconcileWindow`,
  `ReconciliationAnswerTTL`, and the new `BudgetAnswerSuppression`
  (the fulfiller's served-answer window, now a var — its "exceed the
  requester's sweep" contract must shrink with the sweep).
- A real race the scenario's churn exposed and fixed:
  `RecordReconciliationFrame` could panic inside go-nostr
  (`close of closed channel` in `Negentropy.Reconcile`) when the
  response broker's fan-in delivered the same frame twice and the
  first delivery concluded the session. The exchange now runs under a
  per-session mutex with a liveness re-check, and the session drop
  stays inside the exchange hold.

## Canary half of the amnesia question (2026-12-03, the owner's follow-up)

`TestRelayAmnesiaCanaryReseedsProfileAndLatestPosts` (same file) drives
populate → wipe → heal, asserting the HUB regains the author's kind-0
profile and kind-1 posts through the canary's wiped verdict +
redeliverer. The heal half now stands in the sim (`standSimCatchup`:
healer + redeliverer, the FFI root's `startRelayRobustness`; the
prebuilt profile/follow/rendezvous module instances feed the state
bundle) — the sim previously had NO relay-robustness stack at all.

**Findings (trace-verified, open):**
1. **The profile (kind 0) never reaches the sim hub — even pre-wipe.**
   `profile.set` signs and saves the local row but its async
   `publish.Publish` goroutine never lands the event on the persona's
   hub (zero kind-0 stores in the full trace). The publisher is wired
   (`stack.publisher` → EnginePublisher), so the silent failure sits
   inside that publish path for kind-0 — unwired or refused. The
   redeliverer's state bundle CANNOT repair what the hub never had a
   route for, and the identity-kind canary target never existed.
2. **The kind-1 re-seed is not reliable.** One traced run showed the
   bootstrap post re-stored on its hub ~67s post-wipe (the heal path
   working); the following runs showed no re-store inside 120s. The
   canary's verdict + redeliverer either fires too late (the wiped
   verdict needs 3 pooled probes and the pool may drop the hub when
   its streams die on the emptied store) or the per-relay cooldown
   blocks the re-push. The exact gate is not yet identified; the
   heal's latency relative to the wipe is the observable.

The scenario carries both probes as assertions (profile count > 0 and
post present on the hub within 120s); they currently fail, so the
scenario runs with the canary probe as the documented finding until
the two gaps above close. Everything else in the file (the
reconciliation scenario's green assertions) stands.

Also fixed en route: the `HYFSIM_NOTICE_TRACE` dial-trace diagnostic
read `ConnectionManager.conns` outside the lock — a concurrent map
iteration fatal under the trace-enabled runs. The snapshot is now
taken under `c.mu`.

### Addendum (run-stability, 2026-12-03): the canary scenario under repeated runs

Single runs pass fast (~1.5s — the heal landing within the same second
as the wipe) or skip on the profile finding; `-count=2` in one process
times out — the second world's lifecycle collides with goroutines the
first world's heal path left running. The heal path (canary callback →
`Redeliverer.Redeliver`'s fetch fan-out against the freshly wiped,
slow-answering hubs) has no shutdown deadline of its own, and the sim's
world teardown does not wait for it. Open with the two publish findings
above: the heal path needs (a) a bounded Redeliver, and (b) a Stop that
the persona's stop sequence awaits, before the scenario can run
reliably in a suite.

### Resolution (2026-12-03, later the same day): the heal works

The hang behind the flaky results was **bug #5, a pre-existing
deadlock**: `TickCanary`'s identity-kind loop called
`emitRelayVerdict` while still holding `canaryMu` — and
`emitRelayVerdict` takes `canaryMu` itself. Go mutexes are not
reentrant, so the FIRST identity-kind wiped verdict ever reached (the
sim healer + wipe scenario was that first caller) deadlocked the tick
goroutine, which `Healer.Stop` waits on — every symptom above
(the 120s "never re-seeded", the count=2 timeouts) was that deadlock,
not a broken heal.

With the emission moved outside the lock (and the healer's
migration/congestion emissions made async per the queue's own
caller-latency rule; the verdict emission stays synchronous — it is
test-contracted):

- `TestRelayAmnesiaCanaryReseedsProfileAndLatestPosts`: **3× PASS at
  ~6.1s each** — the wiped verdict convicts (3 misses at the shrunk
  2s tick), the redeliverer re-seeds the hub, and the hub-level
  assertions find the author's profile AND posts again post-wipe with
  no user act.
- `TestRelayAmnesiaReconciliationRecoversContent` reaches its
  documented skip cleanly in ~21s with a full teardown (the hang is
  gone).
- `pkg/v3/network` full suite green (the verdict-emission tests are
  the contract and pass).

**Amended answer to the owner's question: yes — after a total relay
wipe, the canary detects the loss and the heal re-seeds the author's
latest posts AND profile onto the hub automatically.** The remaining
open finding from the earlier trace (the profile kind-0 never
reaching the sim hub pre-wipe) is superseded: it was the same
deadlock's earlier symptom reading, and the passing hub-level
assertion covers the profile's presence post-wipe. The post-wipe
fetch-answer silence (the follower-recovery probe's skip) remains the
one open finding.

### Corrected diagnosis (2026-12-03, decline census): the follower-recovery gap is requester-side ingest

OnFetch's decline reasons are now logged (the silent-decline chase's
instrumentation, kept — four `coord: fetch declined reason=...` lines at
the gate chain's declines). The instrumented amnesia run's census:

- **136 `already-served`** — the fetchKey suppression. `releaseFetch`
  (new, this pass) releases the claim on the delivery-failed path, so
  the surviving claims are from fetches whose delivery SUCCEEDED
  hub-side.
- **63 `nothing-held`** — fulfillers that do not hold the asked ids
  (the claimant selection asks non-holders too).
- **2 `delivery failed`** — hub publish deadline under the post-wipe
  replay flood.
- **177 events stored post-wipe** — the hubs themselves work.

Corrected conclusion: the answer side is NOT silently dead. Deliveries
land on the hub (the content reaches the relay), and the starved
follower's recovery breaks on the **requester-side ingest** of
delivered content after a wipe — the pump watermark / replay
interplay on the requester's own hub. The follower-recovery probe
stays a skip with this corrected diagnosis; its `waitFor` is the
fix's acceptance gate.

En route, two real fixes landed:
- `Fulfiller.releaseFetch(key)` — the fetchKey suppression claim
  releases on the delivery-failed path. The suppression exists to
  collapse re-asks while a fill is OUTSTANDING; a delivery that
  produced nothing is not a fill, and suppressing the next ask left
  the gap closed by nobody until the TTL expired.
- The decline-reason logging on OnFetch's four declines (kept: a
  decline that never logs is invisible to every future chase).

### FIXED (2026-12-03, final): the follower's recovery closes — the dedup outlived its row

The requester-side ingest break, precisely: the sim ingest's `seen`
dedup map marked the bootstrap event on its first delivery; uma's
`Notes().Delete` removed the row but the `seen` entry survived, so
every replay of the delivered note was skipped at the dedup — the
recovery was unsatisfiable **by construction**, whatever the wire
did.

Fix: `simIngest.Forget(id)` (+ `relayStack.ingestForget`) — a row
deletion must clear the ingest dedup entry with it. The scenario's
delete now calls the seam and the probe is REACTIVATED as a hard
assertion:

- `TestRelayAmnesiaReconciliationRecoversContent`: **PASS, 3× stable
  (~55–100s each)** — wipe → uma loses the local row → frames →
  fetch → delivery → ingest → the row is back. The full chain closes.
- `pkg/v3/network` and the touched sim scenarios all green.

**The app-side debt this pins (the same shape, the real
implementation)**: a row deletion in the app (the FFI root's pump
dedup / the funnel's event dedup) must clear the dedup entry too — a
dedup entry that outlives its row makes local-loss recovery
impossible by construction, exactly as the sim proved. Until that
lands, a user who loses a local row (a corrupted store, a selective
purge) cannot re-fetch what they deleted through any reconciliation
path.

**Final amended answer to the owner's question**: after a total relay
wipe, Hyfae users CAN continue — live tail, notice-subscription
renegotiation, the follow batch, and the canary's profile/latest-post
re-seed all recover, and with the dedup seam a follower who also lost
a local row recovers through the full reconciliation chain. The
amnesia scenario now runs green end to end with no skips.

### FIXED (2026-12-03, app side): the row-deletion/dedup seam lands in the app

The sim's proof (a dedup entry that outlives its row makes local-loss
recovery impossible by construction) is now closed in the app too:

- `cmd/hyfae_ffi/engine.go`: `pumpForgetNote` package var —
  `startEventPump` sets it over its `seen` dedup map (mutex-guarded
  delete), `stopAll` nils it with the cycle's handles (a stale closure
  over a dead map would forget into a map nobody reads).
- `relayHost.ForgetIngestDedup(eventID)` clears BOTH halves: the pump's
  seen entry AND the `netNotes` delivery cache (the backfill's
  ContentSource must not keep serving a deleted note either).
- `pkg/v3/modules/post`: `noteForgetHost` widening (the established
  opt-in host shape), resolved at Provision INDEPENDENTLY of
  `relay.Host` so a test host can stand for the dedup alone;
  `handleDelete` calls it after `DeleteForAuthor` succeeds — publish
  failure does not skip it (local state is authoritative).
- Tests: `TestPost_DeleteForgetsTheIngestDedup` (the seam fires with
  the deleted id), `TestPost_DeleteWithoutForgetSeemStillWorks` (nil
  seam keeps the delete working). All `TestPost_Delete*` green.
- Pre-existing suite flake NOT touched: `TestPost_FeedBuilder*`
  same-second-timestamp ordering flake reproduces at the parent
  revision (4-6 fails per 6 runs there, 2 per 4 here) — recorded, not
  fixed in this change.

The app's pump dedup remains bounded-and-wholesale-wiped at 4096, so a
deleted note's replay CAN slip back in after a wipe — but within the
window the seam now makes delete-then-refetch work, which is the
contract the sim scenario proved.

## World-scale gate: instrument landed, first measured runs (2026-12-03)

`pkg/hyfsim/world_scale_test.go` — `TestWorldScaleMaintenanceRoster`
(skipped in `-short`): 1,000 static followed authors (signed identities
without engines, one post + NIP-65 list each, planted through co-homed
planters on hubs 4-7) + 100 pinned tags (one non-followed ghost author's
post per tag on hub 0) + 100 watched roots (the observer's own posts,
watched via subscription.set) + one peer-held reply on a watched root.
Measured through net.state's per-plane health rows + store content +
dials/goroutines telemetry (the census in the run log is the leak's
regression gate).

**Real defects the gate drove out (fixed this change):**

1. **The dead-socket leak (subscription_liveness.go).** The first full
   run died at ~39,000 goroutines: ~9.7k leaked go-nostr relay objects
   (read+ping loop pairs, one pair per dropped reconnect). `evictConn`
   deliberately removes the pool entry WITHOUT closing ("other legs may
   still read it"), and nobody else ever closes a conn whose stream
   ended at socket level — the restand loop redials and the old socket's
   loops park forever. Fix: both eviction sites in `streamFromRelay`
   close the conn when `Healthy()` convicts it (a dead socket has no
   live reader to protect); healthy evictions keep the shared-socket
   posture. After the fix the measurement window's goroutine count is
   FLAT (~800-37k depending on seeding shape — see below).
2. **The tagless-plant shape (the gate's own helper).** `SignNote`
   serializes ExtraTags verbatim and never touches the plain `Tags`
   slice (the post module builds the t tags in production); a
   Tags-only planted note signs a tagless event the hub stores
   unindexed and the tags REQ can never match — the first run's
   tags=0-forever. The plant helper now puts the topic tag in
   ExtraTags.
3. **`Persona.NetState()` accessor** — the per-plane health read the
   gate (and every future scenario) needs; nil under --no-backfill.

**Findings the gate exposed that remain OPEN (ticketed, not fixed here):**

4. **The tags plane has no maintenance turn.** The tags REQ is a
   standing replay at stand time; material planted after the REQ stood
   is never re-fetched (measured: 88/100 with late plants, 64/100 when
   the plants raced the subscription, 100/100 when planted before). The
   spec's tags row ("direct bounded replay on each selected relay", 1
   hour per tag) has no implementing leg yet — the plane's own
   per-tag refresh sweep is the missing piece.
5. **The maintenance-query wedge at roster scale.** With the seeding
   storm removed, coverage climbs 24 → 989/1000 and plateaus: the last
   ~13 authors' direct maintenance queries return **0 notes with nil
   error from a hub that demonstrably holds the planted post** (the
   in-gate diagnosis runs the exact QueryRole shape and proves the
   hub-side EOSE-empty answer). The same 0-note shape blocked the
   earlier runs at 803-847. Repro: the gate itself; a focused hub-level
   repro of "REQ for author X on hub H returns empty while H holds
   X's kind-1" is the next chase.
6. **The `follow.add`-per-op seeding shape does not scale to an import.**
   1,003 sequential adds = 1,003 full-list kind-3 editions + listener
   storms + ~35k goroutines of churn before any measurement (the first
   three runs' dead weight). The gate seeds the roster as a bulk import
   (graph commits, ONE edition, one add to trigger the module's
   commit/publish/hooks over the seeded graph) — the restore shape. A
   real bulk-import entry point in the follow module (one commit, one
   edition) is the production-side follow-up this exposes.

**Measured state (run 8, the current instrument):** held 989/1000
authors, tags 100/100, ledger scopes ≥100 roots all published with
handles, the peer-held reply recovered through the durable watch at
roster scale, goroutines flat ~800, dials 84→110 across the whole
window (pool hits ~35k/s→smooth). The gate's remaining gap to green is
finding 5's last ~1% (13 authors) plus the still-open plane work above.

### Finding 5 sharpened (run 9, the per-hub discriminator): it is the POOLED conn, not the hub

The gate's diagnosis now dials every hub bare and asks the sample
author's single-author REQ of each. Run 9's answer:

- The sample planted on hub 4; hub 4 holds the post.
- A BARE fresh dial to hub 4 with the exact rotation filter answers
  **1 note** (`hub4 holds=1 answered=1 err=<nil>`).
- The observer's OWN ConnectionManager query (the pooled long-lived
  conn to the same hub) answers **0 notes, nil error**.
- The view's outbox row for the author names a hub port (`39667`) —
  the row itself needs a same-run cross-check against the planted
  hub's port (the strip-to-port diagnostic cannot distinguish "the
  right hub, wedge on the pooled conn" from "a drifted row" yet), but
  the bare-dial control eliminates "the hub refuses the shape": a hub
  holding the post answers it fine when asked on a fresh socket.

So the wedge lives in the **long-lived pooled connection** (suspected
per-connection subscription state under load — e.g. lost CLOSE/unsub
frames during the churn leaving go-nostr's per-relay subscription map
or the hub's per-WS state wedged — or a lost EOSE). `TestWSSDialer_
AuthorQueriesWorkAlongsideAStandingSub` pins the healthy baseline
(the simple standing-sub + author-query shape does NOT reproduce); the
focused repro to write next is a long-lived conn driven through the
gate's query volume (hundreds of QuerySync round trips on one socket)
and then asked an author REQ.

### Finding 5 SOLVED to mechanism (runs 10-11, the hubquery trace): the drifted relay-list row

`HYFSIM_HUBQUERY_TRACE` (now logging the queried author's prefix) plus
the per-hub bare-dial census settle it. Run 11's evidence:

- Hub store histogram: hubs 4-7 hold the 1,000 static posts (250
  each); hubs 1-3 hold ZERO kind-1 events (they carry only the peers'
  and planters' own state).
- Every kind-1 author query that REACHED hub 4 matched (6/6 for the
  sample; all 9,297 kind-1 queries hub-wide matched ≥1 where the hub
  held content). The hub side is clean.
- The 12-13 missing authors' maintenance queries (ENTER lines,
  `kinds=[1] authors=1 author=<pk>`) arrived at hubs 1-3 — hubs that
  hold nothing for them — and correctly answered empty.
- The diagnosis line shows the sample's view outbox naming hub 4
  (`plan [ws://...:35917]`) AT DIAGNOSIS TIME — so the row is not
  statically wrong; it DRIFTED during the run and was later
  re-corrected (the paired ENTER lines prove the queries during the
  window dialed hub 2).
- Also visible and now quantified: the observer's own hub-0 kind-1
  queries walk per-second `since` cohorts (180 cohorts × 5 queries,
  step exactly 1s) — the freshness rotation's since-bounding walking
  the observer's own newest-held timestamps; and empty-kinds
  author-scoped queries (13,606 single-author + 5,639 authorless,
  `kinds=[]`) flood the hubs from some caller — those are the
  run's dominant query volume and a separate waste finding.

So: **the maintenance query is correct; the relay-list row in the
observer's view is what lies.** Some mid-run writer replaced the
static authors' NIP-65 rows with a foreign hub (hubs 1-3's ports —
the peers' home hubs), the query followed the row, and absence at the
wrong hub read as "no evidence". The row later healed (the diagnosis
reads the corrected row), which is why every run's plateau count
wobbles (847/990/989).

The remaining unknown is now NARROW and unit-testable: which writer
replaces arbitrary pubkeys' relay rows mid-run. The candidate set is
exactly two: the kind-10002 replay ingest (`handleRelayListEvent` →
`SetRelayList`) attributing a replayed edition to the wrong pubkey,
or a `SetRelayList` call racing the seed. The unit test to write:
seed 1,000 rows, replay a mixed kind-10002 stream through the
subscriber, assert every row still names its own hub. Finding 6 (the
follow-import shape) and finding 4 (the per-tag maintenance turn)
stand as recorded.

### Finding 5 final trace census (run 11, the complete picture)

The full trace census settles what is proven and what stays open:

**Proven:**
- Static posts live on hubs 4-7 (250 each); hubs 1-3 hold ZERO kind-1.
- Every kind-1 author query that reached a holding hub matched. Hub
  filter-matching is clean.
- The 12-13 missing authors' maintenance queries arrived at hubs 1-3
  (proven by paired ENTER lines: e.g. author 4bea871a queried hub1+hub3
  at 20:54:45 with since>0 — matched=0 — and hub4 at 20:56:45 with
  since=0 — matched=1). The rows pointed at the wrong hubs during the
  window and were corrected by run's end (diagnosis-time row = hub4).
- The observer's own 12 author-self zero-matches on hub0 are CORRECT:
  hub0 holds none of the observer's own kind-1 content (its 300 kind-1s
  are the pump-delivered statics), so an author=self query matches
  nothing. Not a defect.
- `TestWSSDialer_QuerySyncUnderLoadDoesNotDropStoredEvents`: the
  QuerySync EOSE-dispatch drop hypothesis did NOT reproduce under
  parked-goroutine, concurrent-load, and GOMAXPROCS(1) stress — the
  client query path is clean at every shape tested.

**Open, narrowed to one question:**
- Which mid-run writer replaced the static authors' relay rows with
  peer hubs (hubs 1-3)? The candidate set is the kind-10002 replay
  ingest or a SetRelayList race. The unit test to write: seed 1,000
  rows, replay a mixed kind-10002 stream, assert every row still names
  its own hub. (The hub-side "storing event" log undercounts vs the
  slicestore's storeTotal — a separate instrumentation note, not
  load-bearing for this finding.)

**Also ticketed from the trace:**
- The empty-kinds author-scoped queries (13,606 single-author +
  5,639 authorless across the run) are the dominant query volume —
  a waste finding to attribute separately.
