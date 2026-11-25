# 07 — Notice delivery: standing REQ leg + on-demand resolve

Status: resolved
Type: task
Blocked by: 04, 06

## Body

Implement notice delivery per spec §Delivery:

- Standing notice-kind REQ from the claim-set (K=2 per subject) on relays already in the plan (forwarders' outboxes) — joins the pump's `subs` with its own watermark set (engine.go startEventPump:1242; shared reader dedup across legs).
- Content on demand: notice-driven resolution of the referenced post from the author's relay via the existing store-and-forward path (`swarm.ResolveBlock` / backfill RequestByID; GetHistoricalRelays for origin discovery). Never content in notices.
- End-to-end: notice ingested → notifier surfaces in-app (existing Notifier concept) → resolve on open.

Spec: .scratch/notif-forwarding/spec.md §Delivery.

## Acceptance

- Follower without standing connection to author's relay receives notice via claim-set leg and resolves the post on demand.
- Blocked-tag notice tombstoned at storage (no leak).
- Pump re-plan with the fourth leg does not starve existing legs.

## Answer

**Notice REQ leg**: `startEventPump` gains the `noticeClaimants func() []string` seam; `standPump` reads `netView.NoticeClaimants(time.Now())` fresh at each replan (flattened across subjects, deduped — the Authors list), and the leg subscribes `Filter{Kinds:[KindPostNotice], Authors: claimants}` with its own watermark stream (`noticesStream`, `pump_watermarks.go` — distinct cursor per the tags-leg rule). The claimants' relays plan through the ordinary author-outbox leg; `GetOptimalRelays` caps a notice-only filter's ranked plan at `BudgetNoticeLegRelays` post-ranking (best hubs kept, long tail dropped — the constant's documented tradeoff). Claim changes replan via the forwarder's `OnClaimsChanged → replanNetPump` (landed with ticket 05); the pump re-reads the claim set fresh at each replan.

**Resolve-on-act, arrival shape**: the noticetrust module's second subscription (`notice-resolution`, kinds 1+1111 — wire-neutral, both kinds already stood) audits every held notice whose referenced post just arrived, by ANY delivery path (notice-driven fetch, feed read, backfill) — the applyAudit funnel's semantics apply unchanged, so an arrived post signed by someone other than the claimed author is the false-attribution lie and costs immediately; the never-arrives case stays with the TTL sweep. The `noticetrust.audit` op remains the explicit resolve-outcome seam. `NoticeTrust.surface` (landed with the covered-set work) raises the in-app `notice.post` notification for subscribed subjects.

Tests: `TestNoticeTrust_ArrivalAuditsHeldNotices` (honest notice verifies, false attribution fakes immediately, once-per-edition dedup holds), `notice_plan_test.go` + planner tests for the cap, full `cmd/hyfae_ffi` suite green with the fourth leg, blocked-tag tombstone is the existing storage gate (audit found it applies at store.Put on every path). Also fixed en passant: the tags watermark stream rode unflushed at pump stop — now every stream checkpoints (comment records the omission).

## Comments
