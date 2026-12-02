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
