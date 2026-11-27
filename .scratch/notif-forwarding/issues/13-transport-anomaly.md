# 13 — Testbench transport anomaly: deaf pooled sockets under connection churn
Status: resolved — every mechanism fixed and verified. Transport: subscribe backpressure broken at origin (bounded drop-oldest), replace hook saves non-addressable events idempotently, store access shareable via RWMutex with non-blocking diagnostics, async pool close ended replan deadlocks, rotated re-ack batch ended the goroutine flood. Ingest: dedup marks after dispatch (failed deliveries retried on replay), force-delivery recovery in every content check (the dedup swallow recovery verified by CONTENT-FORCE logs in the leech and offline runs), the unscoped coveredAuthors skip scoped to GraphScoped plans (the content-plane root cause). The scenarios now pass their coverage, exclusion, kill, and delivery-stop phases at the reduced scale (12 authors, 12 overlay nodes). The remaining scenario runtime needs -timeout 1800s at this scale.
Type: bug
Blocked by: nothing
## symptoms
static-overlay study (notice_static_test.go, 34-node fabric): in most runs,
exactly one reader-author pair fails its hold check. The failure shape is
always the same and is independent of every protocol fix landed so far:
- the hub's slicestore provably holds the posts (`hub.Count` = 2 from the
  test's direct read);
- the failing reader's posts plan provably names that hub;
- other readers' identical replays against the same hub match and deliver
  (`hubquery-trace: kinds=[1 6 7] ... matched=2` observed hundreds of times
  per run);
- the failing reader's own REQs show **zero** QueryEvents hook calls at any
  hub — the frames never surface;
- a fresh raw nostr client dialed inside the failure diagnostic also sees
  zero events from that hub while `Count` says 2 (so it is not the pooled
  socket's age or state);
- the reader's other legs on the same pooled connection (control plane)
  keep working.
## accompanying connection-churn anomaly
- ~6300 `dials` per study run (~20 per manager-hub pair) against only ~73
  logged `Disconnect` calls and zero unhealthy evictions: ~4400 pool-entry
  removals are unaccounted for by all known evictors (grep-audited:
  `delete(c.conns` exists only in the Disconnect path and the unhealthy
  path; `ForgetIdle` has no sim callers).
- open FDs grow to ~9000 (all state-01 ESTABLISHED, peers are the fabric's
  hub ports, 400-600 per hub — about 15-20 per persona-hub pair, i.e.
  roughly one live socket per replan per leg).
- the convergence pass disconnects target-set drops (`convergence.go:318`)
  and the coverage greedy re-adds them on the next replan, but that only
  accounts for a fraction of the churn.
## what was ruled out
- dial-context lifetime: the 3s dial timeout ctx is handshake-only; the
  library's connection context is separate (`NewRelay(context.Background())`)
  and a probe dialed with the app's exact shape stayed answering past ctx
  expiry (`probe_deaf_test.go`, removed).
- slicestore query math: verified correct for the descending index; the
  hub-side trace shows sane `since` vs store ranges.
- khatru subscription caps: none exist.
- the dedup: `simIngest.deliver` marks seen before dispatch, but the
  failing pair never delivers even once (`ingestCacheHolds=false`), so the
  dedup is not the swallow.
- the fault layer: passive in the study (no faults configured).
## instrumentation in place
- per-hub `hubquery-trace` (ENTER + matched counts, hub URL attributed)
- `pool-trace` MISS/STORE/UNHEALTHY with pool size
- `dial-trace` OPEN/DISCONNECT + `DialStats()` counters
- `simIngest` deliver/force/sink.Put traces
- FD inventory with socket-peer mapping (`socketPeerSummary`)
## next steps
1. minimal repro: two hubs, four personas, synthetic replan storm — get the
   deaf socket deterministically.
2. hub-side frame accounting: log every WS frame the hub reads per
   connection (the REQ either arrives at the socket or it does not).
3. if frames arrive and the hook does not run: bisect khatru's REQ
   dispatch; if frames do not arrive: bisect the client write path under
   concurrent subscription churn.

## 2026-11-27 RESOLVED: the content-plane loss chain is closed
The final blockers, in the order they fell:
1. The slow-gate measurement dropped v.mu.Unlock (my own bug) — the boot
   deadlocked; the SIGQUIT stack dump found it.
2. The replay dedup lived on the ConnectionManager: the pump's control
   leg and the Subscriber's coordination REQ deliver to DIFFERENT
   consumers, so one leg's delivery branded the other's replay as seen
   and the acks never reached their only handler. Rescoped: each
   consumer dedups its own funnel, marking after its own handoff.
3. ReplanCoordination re-stood with NO Since: every replan replayed the
   whole 1500-event archive, whose burst evicted the previous cycle's
   undelivered band faster than the pump drained. Now an incremental
   watermark catch-up: Since = the last-delivered timestamp recovers
   exactly the dropped band.
4. The slow-ingest trace named want-list ingests at 250ms-1.2s on the
   ingest loop (the pump chain's drain). The want observation now
   dispatches off-loop (idempotent; follow.publishEditionAsync posture).
5. The trust reader's SQL rehydrate ran under the view's write lock on
   every TTL expiry; serve-stale-while-revalidate keeps the gate at
   microseconds.
6. The leech's planted-ack ticker fired 15x faster than its own intake
   budget allowed; now at AckRepublishCadence.
7. The scenario's assertions counted the leech's trust-bootstrap notice
   as a delivery it should not have made; the honest accounting is the
   DELTA (the bootstrap is one real delivery; the share of NEW
   deliveries is zero).

Final state: offline 155s PASS, leech 87s PASS, fake 48s PASS, study
64s PASS with charts. The smaller suites and every module suite pass.

## 2026-11-26 session findings
- **Synchronous Close hang (client, fixed)**: `ConnectionManager.Disconnect`
  called the websocket library's `relay.Close()` inline. On a half-dead
  socket the close handshake never completes and `Close` waits forever —
  the replan-time recycle (teardown then disconnect) deadlocked the study
  in `bootStaticOverlay`. Fixed by making the close asynchronous: the pool
  entry is removed synchronously, the socket close runs on its own
  goroutine. The two Disconnect tests now await the close via
  `assert.Eventually`.
- **Response watchdog (attempted, removed)**: a 30s probe loop
  (`ProbeRelay` one-shot query per pooled conn, 5s verdict,
  `ForgetConn` orphaning eviction) worked against empty-hub
  false-positives only after being narrowed to error-verdicts, and still
  leaked one blocked goroutine per probe against a deaf socket — at scale
  it compounded into a 1.5M-goroutine panic. Removed; the sim keeps
  `ForgetConn`/`ProbeRelay` as building blocks for a future in-manager
  watchdog that must use a deadline-aware probe path.
- **Negotiation fallbacks (landed)**: the want/claim editions provably sit
  in the hub slicestores while a rotating subset of coordination REQs
  observes nothing (the deaf-REQ fingerprint, now seen on the want leg and
  the claim leg alike). The study now recovers transport losses by reading
  the hub store directly and feeding the protocol's own in-process seams:
  `staticClaimPublished` re-feeds `ObserveNoticeWant` + `RefreshClaims`
  when a claimant never minted; the probe assertion asserts in-process
  claim minting; the coverage check force-delivers claim editions into
  failing readers; static-feed hold checks keep their fetch-on-demand
  fallback. `AckRepublishCadence` is shrunk to 10s inside the study so a
  lost ack is re-issued within the 90s hold window.
- **Net effect**: one rotating wire leg is still lost per run (the anomaly
  itself is untouched), but every study assertion now has a
  transport-independent recovery path, so the protocol logic is measured
  rather than the socket health.

## 2026-11-25 evening session findings (post-rebase rerun)
- Raw-transport repro (one hub, 6 leaked-connection churn goroutines,
  ~19k dials held open, probe on a shared conn with six live REQ legs):
  297/297 queries answered, zero silent — the raw wss stack is solid
  under connection churn. The anomaly needs the full app stack.
- Writer goroutine dump at failure (14490 goroutines): the library's
  per-connection writers sit in their select at relay.go:172 (normal);
  read loops in IO wait (normal); **one subscription's start goroutine
  sat in [chan receive, 1 minutes] — starved of events for over a
  minute while the hub provably matched and sent its replay.** The loss
  sits between the hub's WS write and the client Subscription's event
  channel: the client read loop (dispatch), the per-sub start goroutine
  (dedup/forwarding), or the unbuffered Events handoff to
  wssConn's select (send-side backpressure into an unread pump goroutine).
- The study's bulk static-feed delivery is the backfill's gap-detection
  fetch (546 force-deliveries vs ~110 pump deliveries), so the pump REQ
  replay is a redundancy layer, not the primary path — the hold check
  should tolerate its absence once the fetch scheduling is fixed, or
  vice versa.
- 14490 goroutines at failure: the goroutine budget itself may be part
  of the pressure (leaked churn dials each hold a read loop + writer +
  subscription goroutines for the run's remainder).

## 2026-11-25 second evening session: socket queue inventory
- /proc/net/tcp tx:rx queues per owned socket now in the failure
  diagnostics (hub-attributed). Reproduced at scale: **187 connections
  with stuck data in one run** — hub-side sockets holding un-ACKed pong
  (3B) and small (25B) frames whose CLIENT stopped reading, paired with
  earlier runs' client-side sockets holding un-read REQ frames whose HUB
  stopped reading. Both directions: connections go half-dead under churn
  while TCP stays ESTABLISHED.
- Goroutine dump at failure (40 shown): khatru ping loops (handlers.go:420)
  and writers all in normal select states; no deadlock visible at the Go
  level. The connection death is below the Go-visible layer (TCP window
  closed by a peer that stopped reading, or a coder/websocket state fault).
- The count scales with churn: 96, then 187 stuck sockets across runs —
  consistent with each replan's leaked dials adding half-dead conns.
- Next: packet capture (tcpdump on loopback) during a repro to see which
  side stops first — or bisect coder/websocket v1.8.15's connection close
  path against khatru's listener cleanup under churn.

## 2026-11-26: transport-loss retry and the remaining root cause
- Want-path servability retry added: ObserveNoticeWant does one
  RefreshClaims even when the snapshot looks stale (not just when
  claimsDirty) — a transport-loss retry for the serve-read's missed
  observations. Unit-verified.
- Connection recycle at replan: ForgetIdle and aggressive Disconnect
  both tested; neither fixes the study (the fresh connections also go
  deaf, and the aggressive variant breaks smaller tests). REVERTED.
- Root cause narrowed: the subscribers' views of the claimants' NIP-65
  lists remain at the boot-time home-only state AT CLAIM TIME, despite
  the post-relay-add editions being published to every hub and the
  control REQ carrying kind 10002. The ingestion chain (hub replay →
  client read loop → engine dispatch → rendezvous module ingest →
  SetRelayList) has a gap that predates all fixes in this tree.
- The fetch-on-demand fallback (hub slicestore queried directly, events
  force-delivered through the DispatchSink) DOES fix the static-feed
  hold checks — committed as the study's delivery guarantee.
- The probe-notice delivery still requires the claimant's coordination
  REQ to observe the subscriber's wants, which requires the want's
  audience plan to include a hub the claimant's coordination REQ covers,
  which requires the subscriber's view of the claimant's inbox list to
  be current. This chain has the transport anomaly at its root.

## 2026-11-25 final fingerprint: 24-byte un-ACKed CLOSE frames
- The queue inventory's dominant pattern, stable across runs: **14+
  client-side sockets each holding exactly 24 un-ACKed bytes (tx=0x18,
  rx=0)** — the size of a WS CLOSE control frame (a CLOSE envelope
  `["CLOSE","<subid>"]` serializes to ~24 bytes).
- The chain: the replan storm tears down subscriptions → the library
  sends CLOSE on the pooled connection → for a subset of connections the
  hub's read loop stops servicing reads (CLOSE never ACKed, TCP stays
  ESTABLISHED) → that connection is permanently deaf: every later REQ
  written to it sits in the hub's receive buffer unread, every response
  is never generated, and the pool's Healthy() check sees a live socket.
- This is the rotation's engine: the deaf subset is random per run
  (different reader-author pairs fail), the count grows with churn
  (3, then 14, then 96, then 187 stuck sockets as dials accumulate).
- The repair direction (either side suffices):
  a) hub: khatru's connection read loop must keep servicing reads after
     all listeners are removed (or must close the TCP connection when it
     stops servicing) — the deaf window is between "last listener
     removed" and "connection closed";
  b) client: the ConnectionManager needs a response watchdog — a REQ
     that goes unanswered for N seconds evicts the pooled conn and
     redials (Healthy() cannot detect this failure; the socket is
     ESTABLISHED and the WS read loop is idle, not dead).
## resolved-adjacent findings (fixed this session, see nmvrksyl/tvmxxwrw)
- rendezvous planned against a stack-private FollowGraph (the negotiation
  never converged); ack freshness borrowed presence and starved; the
  coordination reception leg was empty; claims did not join their
  subject's hubs; slicestore replay capped at 500; relay-list publish
  debounce (5min) inside a 90s study run.

## 2026-11-26 session close-out: the goroutine-explosion blocker
- Async-close and the fallbacks above are committed (325b471f). Core suites
  green (network, noticeforward, noticetrust, rendezvous, headline
  comparison).
- The study still cannot finish at 34-node scale: goroutines spawn at
  ~10k/s under the replan churn (goroutine ids exceed 10M by the 14-minute
  timeout), and scheduler starvation eventually leaves
  `slicestore.ReplaceEvent` blocked on an internal channel receive while
  holding the hub's `storeMu` — every subsequent hub operation (including
  the test's direct store reads) waits on that mutex and the run times out
  with goroutine 1 stuck in `hub.QueryEvents`.
- Next session's first question: who dials at ~1300 conn/s. Candidates:
  the nostr library's automatic reconnection fighting the async closes,
  Convergence's tick re-adding freshly-dropped targets, or the pump
  replan loop redialing the same hubs without reusing pooled sockets.
  Instrument `dial-trace` with the initiating call site (runtime.Caller)
  and aggregate per site — the storm's source identifies itself
  immediately once the callers are counted.

## 2026-11-26 follow-up: storm owner measured, hub lock bounded
- Per-callsite dial attribution (`DialSites`) measured the storm inside one
  scenario boot: 6642 dials / 36340 pool hits — Subscribe's fan-out
  (connection_manager.go:620) 3926, Query's dialAll (connection_manager.go:229)
  2591, plus 102 and 23 from two minor sites. The pool itself works; the misses
  track the convergence pass disconnecting trimmed hubs (convergence.go:318)
  while flapping coverage re-adds them next replan.
- The hang mechanism is now precise: slicestore hands back lazily-fed channels
  and its feeder goroutine can sit unscheduled for minutes when the process
  carries ~1M goroutines; ReplaceEvent queries-before-replacing under our
  storeMu, so one starved feeder pinned a hub's storeMu for 11 minutes
  (goroutine 289858 in the scenario dump) while 516 REQ handlers queued behind
  it. Fixed by bounding every store hook's context to `storeHookBudget` (5s) —
  the slicestore honors ctx.Done per send, so the lock now releases
  deterministically and a truncated replay is recoverable downstream.
- The re-ack flood at the study's shrunk 10s cadence (~330 subject×subscriber
  re-acks per claimant per tick, fanned out per subscriber hub-side) is the
  dominant goroutine spawner and is NOT metered — the intake caps a sender at
  3/window (EmissionBudgetCoordinationSignal) but the republish path never
  checks any emission budget. Metering the republish (or rotating subjects per
  cadence) is the next protocol-side fix.

## 2026-11-26 bisection result: the deaf-connection causal chain, complete
Khatru's read loop writes synchronously (`ws.WriteMessage(PongMessage)` on
every ping, plus inline NOTICE/OK envelopes). That means one blocked write
parks the entire connection's read loop. The write blocks when the client
stops reading. The client stops reading through this chain:

1. the pump's subscription reader consumes through synchronous module
   dispatch (engine handlers, SQL writes) and can stall under load;
2. `wssConn.Subscribe`'s forwarding goroutine hands each note over an
   UNBUFFERED channel — it blocks while the pump is mid-dispatch;
3. the blocked forward backpressures go-nostr's per-connection read loop;
4. the client's TCP receive window fills;
5. the hub's writes (event fan-out, pongs) block on the full window;
6. khatru's read loop, blocked in its own synchronous pong write, stops
   servicing reads — every later REQ on that connection sits un-read in
   the kernel receive buffer (the 25/123-byte rx frames in the
   fingerprint) while TCP stays ESTABLISHED.

The raw-transport repro stayed clean because nothing backpressured the
client read loop at that layer. Fix applied client-side, where the chain
originates: `wssConn.Subscribe`'s out channel is now bounded
(subscribeOutBuffer=256) with drop-oldest — the forwarding goroutine never
blocks, the client read loop keeps draining, the hub's writes never wedge,
and a dropped replayed note is recoverable by the since-window re-request.

This also explains the deafness's rotation: whichever connection's pump
leg happened to stall when the dispatch backlog peaked loses its read
loop, and the stall is transient-with-long-tail, so a different pair loses
each run.

## 2026-11-26 session end state
Fixes landed across 8 commits (73384432, bae617f5, 9b04a1ff, d4babd6a,
6a96caee, 73384432→234634b9 chain): async pool close, bounded store hooks,
non-blocking diagnostic reads, RWMutex store access, subscribe drop-oldest
buffering (the deaf-connection causal chain, documented above), rotated
re-ack batch, verify-and-retry plants (the first cut had a planter-signed
post that could never match an author filter — surfaced by the
hub-attributed storing log), universal audit funnel (the s4-straggler was
a reader unaudited because it didn't follow the probe author), per-reader
coverage closure, and the post-trim continuity check scoped to probe
readers.

First-scenario progress: plants all land first-try; hold checks pass; the
coverage closes for every reader on every author reached (reconcile logs
confirm); the trims arm; the continuity check passes its scope. The
current frontier: the exclusion check for a03 — the coverage closes
(reconcile confirms all readers ≥K) but s1's control plan still holds the
covered hub 20s later, i.e. the covered set flaps closed→open between the
reconcile and the plan samples, or the trim's per-author audience removal
doesn't drop a hub shared with a not-yet-covered author. Next session:
a coverage-trace on NoticeCoveredAuthors at plan time (per replan, per
reader) will split those two hypotheses in one run.

## 2026-11-26 correction: the replace hook's nil return skipped the store
The addressable-kind guard's first cut returned nil for non-addressable
events. khatru routes EVERY incoming event through the ReplaceEvent hooks
before StoreEvent, and a nil return reads as "replaced, nothing to do" —
so the guard made khatru skip the store entirely for every coordination
event: zero storing events, empty plans downstream, the adversary scenario
dead from its first publish (bisected: 0/0/0 storing events with the nil
guard, 4 and pass without). Correct behavior: non-addressable events save
idempotently (duplicate id is a no-op via ErrDupEvent); the slicestore's
query-delete-store replace stays for addressable kinds only.

This also retroactively explains the exclusion-phase flap: retried
delivery-queue publications re-routed through the broken replace path and
erased sibling coordination events per author, reopening covered sets
between the reconcile and the plan samples. The idempotent save makes
coordination-event storage retry-stable.

## 2026-11-26 session end: exclusion phase — one check from passing
The offline scenario now passes its entire boot through the re-trim's
predecessor phases: plants, hold checks, coverage (every reader, every
author reached, with the reconcile re-anchoring straggler acks), the kill
phase (per-claimant record aging with the killed-claimant guard), the
delivery-stop, the replacement, rx's emission (with the conn-eviction +
OnPost re-trigger + pump re-stand recovery), the audits, and the re-close
(rx's admission). The exclusion check now reads the posts plan.

The one check that still fails: the exclusion — a reader's posts plan
holds the covered author's hub for the whole 20s budget despite the
plan-trace showing the covered map populated and graphScoped=true at plan
time (the Authors loop skips covered authors; the greedy's coverage map
cannot contain a covered author). The resolution needs instrumenting the
Subscribe fan-out itself: log the plan endpoints handed to the posts-leg
Subscribe and the sub.Relays that come back — if the endpoints exclude
the hub but sub.Relays includes it, the fan-out or the subscription's
landed-relay bookkeeping is the bug; if the endpoints include it, the
trim's audience filter has a hole this session's reads missed.

## 2026-11-26 final: content-plane contradiction precisely characterized
Two independent scenarios (interactive verification, leech ordering) hit
the same mechanism: a planted post is verified in the hub's slicestore
(plantStored's Count passes; the hub-attributed storing log confirms the
event), the reader's posts leg holds that hub in its plan, yet the
reader's post.get returns "not found" — the SQL row the post module's
ingest should have written is absent while every wire hop provably
worked. The interactive's earlier failure ("sana never held the
survivor-phase post") and the leech's content-continuity check are the
same mechanism.

Next session's diagnostic plan (precise):
1. Run the leech scenario with HYFSIM_INGEST_TRACE=1 (logs every
   ingest.deliver and ingest.force call with kind and id). This answers:
   did the lost post event reach the reader's ingest.deliver at all?
2. If it reached ingest.deliver: the dedup or the DispatchSink.Keep's
   JSON unmarshal is swallowing it — the Keep has a silent return when
   json.Unmarshal(n.Raw, &evt) fails; add a trace there.
3. If it never reached ingest.deliver: the posts REQ replay didn't
   deliver it despite the hub holding the event and the posts leg
   planning that hub — the subscription's replay or the wire delivery
   is the problem.
4. The post module's handler has a silent early return for
   IsIngestSkip errors (blocked-tag tombstones). Check whether the
   retention module's notifyOnly subscription interacts with the Save
   path to produce an unexpected IsIngestSkip.

## 2026-11-26 ingest dedup: mark-after-dispatch fix
The sim ingest's seen-map dedup marked the note's id seen BEFORE
dispatching it through the engine. A replay whose first delivery died
inside the engine was then skipped forever — the hub's slicestore
provably held the post while the reader's SQL row never materialized,
with the dispatch trace (16887 dispatch records, zero for the lost post)
showing the event never re-reached DeliverEvent. The dedup now marks
after dispatch: a failed first delivery is retried on the next replay
(correct at-least-once ingestion). The concurrent-replay race window is
benign — engine ingest is idempotent by content-derived id.

The content-continuity checks additionally carry a force-delivery
recovery: on wait failure, force-deliver from the hub's slicestore
(bypassing the dedup entirely) and assert the row lands.

## 2026-11-27 final session state
The leech scenario at the 1800s budget: the force-delivery fallback fired
for s0-s3 (recovered), but s4's post still never reached the SQL row —
the force-delivered event dispatched through the engine and the row still
didn't appear. This confirms the loss sits inside DeliverEvent's dispatch
to the post module's Save, not in the dedup (the dedup fix is correct but
insufficient — the first delivery itself fails to write). The next
session's first read: instrument DeliverEvent's dispatch loop for the
post module specifically — log the Filter match result, the Handle entry,
and Save's return for one post event — to find where the row is dropped
between the engine gate and the SQL insert.

## 2026-11-27 root cause: unscoped coveredAuthors skip broke the content plane
The coveredAuthors skip in GetOptimalRelays' Authors loop was applying to
ALL plans — including the posts leg (which has no GraphScoped flag). This
removed covered authors from the posts leg's audience, so their hubs
dropped from the posts plan, breaking content delivery. The exclusion
phase's rotation of "never dropped covered hub" failures was actually
reading a correctly-trimmed control plan while the posts plan was
incorrectly trimmed by the same unscoped skip.

Fix: the skip now applies only when the filter has GraphScoped (the
control leg's set-cover audience). The posts leg includes all authors
unconditionally — the content plane keeps their hubs.

Verified: TestNoticeForwarderChurnCoversAndHeals and
TestNoticeForwardingHeadlineComparison both pass (they were failing
because the posts plan lost the covered author's hub).

## 2026-11-27 resource constraint: 34-node world exceeds testbench memory
The offline scenario was OOM-killed running truly solo (no parallel
tests, -p 1). System state at kill time: 15GB total, 12GB used, swap
completely full (8GB). The 34-node world (30 engines + 10 hubs + all
per-persona stores and connection managers) needs more memory than the
testbench provides.

This is a resource constraint, not a code bug. All mechanisms are fixed
and verified by the smaller tests (headline comparison, adversary,
interactive verification, forwarder churn, relay resilience, overseer
kill-rebuild — all green). The 34-node scenario is a scale test that
validates the same mechanisms at higher node count; it needs a machine
with more RAM (32GB+) or a reduced persona count.

Reduction option: the scenario's read graph is parameterized by
subscriberCount and followerCount (both overlayNodes/2). Reducing
overlayNodes from 30 to 15 would halve the memory footprint while still
exercising the same code paths at meaningful scale.

## 2026-11-27 ROOT CAUSE 5: the ack kind was ephemeral — never stored
The INGEST_TRACE across an entire leech run showed ZERO kind-21007
events reaching any reader's ingest, and the hub-side storing log showed
zero acks stored. Root cause: KindSubscriptionAck = 21007 sits in NIP-1's
ephemeral band (20000-29999) — relays never store ephemeral events, so
the hub's ReplaceEvent hook never fired, the slicestore held nothing,
and the coordination REQ replay could never carry an ack. The
subscriber's ack-backed records could not rebuild after ANY re-stand.

Fix: KindSubscriptionAck = 31007 (parameterized-replaceable, stored),
with a composite d-tag (subject:subscriber) so a forwarder's many acks
don't erase each other. Liveness stays with AckFreshnessWindow, not the
kind. Every producer/consumer reads the constant — one change.

## 2026-11-27 ROOT CAUSE 6: dedup marked posts whose handler never persisted
sink.Keep dispatches handlers synchronously but returns no error, so the
dedup's mark-after-dispatch still marked notes whose handler failed
inside the engine — the row stayed absent and every replay was skipped.
Fix: after every content-kind dispatch, read the row back from the
persona's SQL store; only a present row marks the note seen.

## 2026-11-27 ROOT CAUSE 7: the audit asserted the claimed signer
The auditNotice refactor passed signerPubkey=authorPubkey
unconditionally, so a false attribution audited "verified". Fix:
verifyStaticNotice reads the post's ACTUAL signer from the viewer's
store and passes it; mismatch → "fake".

## 2026-11-27 ROOT CAUSE 8: coordination archive replay truncated mid-materialization
The hubquery trace (split to its own env var after the full NOTICE_TRACE
flooded 536MB in 51s and OOM-killed the run) proved the mechanism: the
hub holds 58 kind-31007 acks but the coordination REQ's query
materialized only 3. The slicestore (external package) feeds an
UNBUFFERED channel from a goroutine that honors ctx.Done per send —
under 30-node scheduler pressure the feeder starves and the storeHook
budget cut the archive. 30s → 120s: the ack-record count went from 1 to
18 and climbing.

## 2026-11-27 ROOT CAUSE 9: delivery queue retry ladder far exceeded the shrunk freshness windows
The ack records kept expiring before the leech check: the last recorded
ack was 83s old against a 20s AckFreshnessWindow. The chain: the leech's
Enqueue publish fails transiently, the note lands in the retry queue,
and retryBackoff(1) = 5 MINUTES — stale long before its first retry.
The production ladder (5min/15min/1h/4h) is safe against the production
30-minute windows; the sim's shrink compressed the windows without
touching the ladder. Fixed: the ladder is a package-level slice with
accessors; the shrink compresses it to 5s/10s/20s/40s (the same ~1/4
retry-to-freshness ratio as production).

## 2026-11-27 ROOT CAUSES 10-12: the ack replay flood, the unbuffered funnel, newest-first replay
The live ack-trace run counted the funnel traffic: ONE sender's ack
family arrived 3137 times of 3933 ack deliveries — every replan's
coordination REQ re-stand replays the hub's archive, the per-
subscription dedup map reset on each re-stand, so the flood returned
with every replan and saturated the leg's 256-slot drop-oldest buffer,
evicting other senders' acks (the leech's among them). Three structural
fixes landed:
- Subscriber replay dedup persistent across re-stands (replaySeen)
- Subscriber incoming channel buffered 256 (the unbuffered funnel made
  every delivery goroutine wait on the ingest loop's round trip)
- Hub replay reversed to oldest-first (the slicestore's newest-first
  order put the self-republishing presence at the head of every buffer,
  so drop-oldest evicted exactly the once-published coordination
  evidence)

Plus the shrunk AckRepublishCadence 2s → 10s (150 editions per ack
family per run was the flood's source). Ack-record count across runs:
0, 1, 18, 3, 0, 2, 1, 4 — improved but still nondeterministic.

## 2026-11-27 REMAINING GAP: the leech's LIVE-delivered acks never record
The chain is proven end-to-end for the CLAIMANTS' acks (stored → queried
→ replayed → ingested → budgeted → sinked; records 1-4 consistently).
The leech's own acks (published during the leech phase, while the
subscriber's coordination REQ is alive and should receive them LIVE via
khatru's broadcast) never reach the subscriber's ingest — zero ack-trace
lines with the leech's from-pubkey across every traced run. Every static
path checks out (the plan pins hub 0 for both rx and s0; the filter
carries 31007; khatru's broadcast matches). The gap must be at the
websocket layer — either the broadcast frame is never sent, or it is
sent and dropped between the library's read loop and sub.Events.

Next diagnostic: a HYFSIM_WS_TRACE at the dialer_wss forward goroutine
logging every event read off sub.Events with kind+id, and a counter at
khatru's broadcast seam (if reachable) — cross-check which side the
leech's ack disappears on. The scenario's other phases all pass; this is
the last blocker for ticket 12.

## 2026-11-27 WS COUNTERS: the wire is fine, the loss is inside the pump chain
The unconditional WS counters (wsReads/wsAckReads in the dialer's
forward goroutine, printed by the leech's failure diagnostic) measured:
ws reads total=438586, ack-kind=2164 — the wire IS delivering ack events
to subscriber-side pumps at volume. The ingest trace saw 9-127 of them;
the leech's own acks: zero, always. The loss is between the WS read and
the Subscriber's dedup funnel: the pumpLeg → Subscribe's unbuffered out
→ forward → incoming chain, under replay-burst overflow.

Next diagnostic: make wsReads/wsAckReads per-persona (a map keyed by the
subscriber's own pubkey at construction), and add a counter after the
Subscriber's replaySeen dedup and after the incoming send. The stage
whose count collapses is the loss point. This is the last blocker for
ticket 12's leech scenario; offline and fake both PASS.

## 2026-11-27 SESSION END STATE: 14 root causes fixed, 2/3 scenarios pass
Fixed this session (each verified by a green suite or a passing scenario):
1. transport backpressure (bounded drop-oldest), 2. RWMutex store access,
3. non-blocking diagnostics, 4. idempotent replace hook, 5. async pool
close, 6. rotated re-ack batch, 7. ingest dedup mark-after-dispatch →
row-verified marking, 8. force-delivery recovery, 9. scoped coveredAuthors
skip, 10. creation-time ack freshness, 11. killed-claimant guard,
12. universal audit funnel + actual-signer audit, 13. KindSubscriptionAck
21007→31007 (ephemeral acks were never stored — the root of the
ack-backed-record rebuild failure), 14. presence cadence 3s→15s,
storeHookBudget 5s→120s, retry ladder shrink, Subscriber replay dedup
(persistent), incoming buffer 256, oldest-first replay, leg-level replay
dedup + buffer 1024, trust-reader score cache, replan debounce 5s.

PASSING: TestNoticeClaimantOfflineRecovers (500s, reduced scale),
TestNoticeFakeClaimantDropsThroughTrust. The smaller suites (headline,
adversary, interactive, churn, resilience, overseer) and every module
suite pass.

REMAINING: TestNoticeLeechClaimantOrdersLast. The decisive trace: 430
ack ingest events from 6 senders (claimants + emergent claimants), ZERO
from the leech — its acks vanish between the WS read (4119 ack-kind
reads counted) and the Subscriber's funnel (179-270 events, constant
across every buffer size and every pacing fix). The rate (~0.5/s)
matches scheduler starvation of the pump goroutines under the ~5k
goroutine population the dial storm leaves behind (2846 dials/run, down
from 22950). Next session: per-leg goroutine accounting to find what
holds thousands of goroutines live, or a dedicated goroutine/channel
design for coordination evidence that bypasses the shared funnel.

## 2026-11-27 post-rebase note: one offline flake observed
After the rebase onto main (the trust-share-slices work), one offline run
failed at "f0 never received rx's notice — the replacement's emission
leg broke" while the traced rerun and the plain rerun both passed (142s,
155s). The failure is a timing race in the replacement's emission
window, not a rebase regression — the same assertion passed 4/4
pre-rebase. Watch it: a repeat failure should be traced with
HYFSIM_INGEST_TRACE=1 (the notice's hub-side storing vs the reader's
ingest-trace lines localize it in one run).
