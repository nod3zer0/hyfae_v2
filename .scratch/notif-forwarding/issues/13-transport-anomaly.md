# 13 — Testbench transport anomaly: deaf pooled sockets under connection churn
Status: open — isolated and instrumented; root cause not yet identified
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
## resolved-adjacent findings (fixed this session, see nmvrksyl/tvmxxwrw)
- rendezvous planned against a stack-private FollowGraph (the negotiation
  never converged); ack freshness borrowed presence and starved; the
  coordination reception leg was empty; claims did not join their
  subject's hubs; slicestore replay capped at 500; relay-list publish
  debounce (5min) inside a 90s study run.
