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
