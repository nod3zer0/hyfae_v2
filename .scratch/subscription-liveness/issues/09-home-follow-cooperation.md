# 09: Reconcile the follow roster through Home cooperators

Type: task
Status: open
Blocked by: 08

## Change

Extend the existing kind-30009 follow-observed evidence rather than creating a parallel roster protocol. Each followed author entry carries latest observed timestamp and current/previous-ISO-week per-kind counts, with deterministic coverage of the declared 1,000-author workload. Unknown/zero entries remain distinct from an absent roster entry. Update report producer, parser, comparator, wire fixtures, and count-source/end-of-week tests together; no legacy dual encoding.

Add a bounded hub reconciliation batch above the current kind-21009 machinery. Capability discovery selects Home-connected trusted co-followers. One batch can cover the entire follow roster over one Home socket and one shared response lease while its cryptographic sessions stay author-scoped: `ReconciliationFrame.Author`, per-author claimant lock, set/range, completion, and freshness verdict remain intact. Bound simultaneous child frames and memory, and do not spawn one response socket/goroutine/lifetime per followed author.

Per-author results are explicit: equivalent/fresh, peer-ahead/deficit, unsupported, no evidence, timed out, failed. Summaries select cheap candidate work but are not a permanent proof that two differing event sets are equal. Re-evaluate during the one-hour follow window and set-reconcile detected discrepancies or authors whose pool representation needs more candidates. Count-only evidence cannot silently hide interior/same-count gaps behind a global feed-success claim.

The difference/fetch step respects the pool-representation stopping rule. Reconcile/fetch the bounded candidate slices required for representation rather than turning ordinary follows into full archives. Opening a profile still reaches every source with its own archival gather. Fulfilled event IDs go through ordinary signature, module and dedup ingest; only locally admitted content satisfies the pool deficit. Remote summaries/claimed Haves alone never do.

Use ticket 08 for all frames, fallback plain wants, Have/fetch and response-listener cleanup. The Home listener can remain because it is an anchor; temporary hub cooperators/response connections share one lease and close after reconciliation plus grace. Home silence, peer absence, unsupported capability, first-frame timeout, hub disconnect or a stale verdict invokes bounded direct relay/pool deficit repair, never a global “nothing exists” conclusion or hidden starvation of quiet authors.

## Acceptance

- A 1,000-author roster reconciles over the existing Home socket with bounded child concurrency and no per-author connections; quiet and high-volume authors each get an independent verdict.
- Peer-held differences produce only missing IDs/candidate work, respected per-author scope and pool limits; a later profile can still recover the intentionally unfetched archive.
- Latest/count/latest-week transitions, absent roster authors, empty peer sets, two peers with complementary coverage, and same-count differing sets have deterministic outcomes.
- CapNegentropy peers use frames; incapable peers use plain wants; capable-but-silent peers enter fallback after the same bounded response deadline and never pool a second claimant into an established author session.
- Home anchor connectivity remains unchanged. A temporary response listener closes after its final request plus grace, and disconnect/restart resumes durable work without minting duplicate handles.
- Hostile/malformed frames, forged/nonsensical counts and wrong-author content do not satisfy a deficit or reduce future recovery.
- The one-hour per-author budget includes hub time plus fallback; inability to complete either is reported as stale/degraded rather than healthy hub coverage.

## Answer

### Per-kind weekly counts and the bounded hub batch (2026-12-03, first pass)

**Kind-30009 report extended (no dual encoding — producer, parser, comparator, fixtures updated together):**
`FollowStamp` gained `Counts map[string]int64` keyed `"ISOweek|kind"` (e.g. `2026-W49|1`) by the
EVENT's own timestamp — not arrival time, so two observers' windows line up and a late backfilled
event lands in the week it belongs to. The window retains at most the current and previous ISO week,
anchored at the author's newest observed event (`stampCountsPrune` in `RecordFollowObserved`), so an
old backfill can never wipe fresh weeks. The wire shape (`followStampWire`) is the same map —
producer and parser cannot drift. Unknown/zero stays distinct from absent: a tracked author with no
observations has `Latest` zero-value + nil counts; a quiet-but-observed author carries the week key
with its count. `SnapshotFromReport`/`ReportFromSnapshot` ride the map through unchanged.
Tests: `TestFollowObserved_CountsWindowAndWeeks` (per-kind counts, window pruning, quiet/absent
boundary), `TestFollowObserved_CompareTellsAbsentFromZero`, wire round-trip extended.

**Bounded hub-reconciliation batch (`Backfill.ReconcileFollowBatch(coFollowers)`):**
- Selection: co-followers (follow-graph edges supplied by the composition root, same seam as
  `SetFollowSource`) that published `CapNegentropy` AND are hub-reachable — an advertised relay the
  pool currently holds a connection for. Cap `followBatchCofollowCap = 4`.
- The batch opens at most `followBatchMaxConcurrent = 8` child frames per pass over the round-robin
  peer assignment (two complementary co-followers split the roster); the rest of the roster is next
  pass's work, never silently starved (the bound is the pass's, the roster is re-walked).
- The per-author sessions, claimant locks, handles, and fetch paths are the existing
  `RequestAuthorReconciliation` machinery — the batch adds selection, bounding, and verdicts, not a
  second protocol. Frames ride the standing coordination REQ (one shared listener; no per-author
  connections by construction).
- Per-author verdicts (`recordReconciliationVerdict` / `FollowReconciliationVerdicts`, TTL =
  2× answer window): `fresh`, `peer-ahead`, `unsupported`, `no-evidence`, `failed` — written at every
  session conclusion (frame done, error, capability-timer silence). A current `fresh` verdict skips
  its author that pass (cheap evidence, re-evaluated next pass — never a permanent equivalence proof);
  count-only evidence never hides a set difference, because the verdict comes from the frame exchange
  itself, not from the report's counts.
- Unsupported/empty peer rosters degrade the whole roster to real author-shaped plain wants
  (`RequestAuthorSince`), recorded as `unsupported` — an honest degrade, not a skip.
Tests: `TestFollowBatch_BoundedSessionsOverOneHub` (1,000-author roster, bound, round-robin peers,
fresh-skip), `TestFollowBatch_UnsupportedPeersDegradeToPlainWants`,
`TestFollowBatch_EmptyPeerSetDegradesFully`.

**Still open (next pass):** wired composition-root co-follower source + the one-hour per-author
budget accounting (hub time + fallback combined), the direct relay/pool deficit-repair invocation on
Home silence/first-frame timeout (the existing `ReconciliationAnswerTTL` fallback covers the
per-session path), and hostile-frame verdict hardening tests at the batch level.

### Composition wiring (2026-12-03, second pass)

The batch is live in both composition roots:

- **`social.FollowGraph.Mutuals(pubkey)`** — the two-way edges, sorted
  (the "trusted co-followers" the ticket's capability discovery names:
  a peer that both reads this node and is known to it).
- **`Backfill.SetCofollowers(peers)`** + **`reconcileFollowBatchIfDue`**
  in the sweep: at most one pass per new `FollowReconcileWindow`
  (budgets.go, one hour, matching the spec's follows-row per-author
  maintenance budget; a test-shrinkable var). The window anchor is
  in-memory — a restart runs the batch on its first sweep, which is
  also what the verdicts' own TTL wants. The nil seam keeps the batch
  off entirely.
- **Wired**: FFI root (`startBackfill` → `netFollows.Mutuals(self)`) and
  the sim (`standSimCatchup` → `stack.follows.Mutuals(self)`).
- Focused test: `TestFollowBatch_SweepGatesOnePassPerWindow` (first leg
  runs, inside-window call blocked, expired window re-arms).
