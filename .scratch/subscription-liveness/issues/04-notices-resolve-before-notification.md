# 04: Resolve noticed content before notifying the user

Type: task
Status: open

## Change

A received post notice immediately starts content-ID resolution through direct fetch and the two-phase want/fetch path. Deduplicate this against profile gathering, watched-thread recovery, ordinary replay, and other notices naming the same event. A notice remains a hint: it neither proves content coverage nor counts as successful resolution.

Do not emit the ordinary in-app `notice.post` notification on notice receipt. After the referenced event passes ordinary signature, moderation, subscription-match, and module ingestion, emit the notification pointing to that local event. Before then expose pending/degraded request health. A completion arriving after unwatch/unsubscribe must not notify as an active subscription.

Remove notify-only as a product mode from UI, operations, storage usage, and API documentation in the same cutover. No dual encoding or old-mode fallback. Person/tag notice wants may remain as delivery optimizations, but content is always resolved automatically on receipt and they never replace ticket 03's durable thread content want.

Preserve notice-audit evidence: arrival-triggered verification must finish in an order that cannot mark a post missing merely because notification/resolution callbacks raced module writes.

## Acceptance

- Notice arrival immediately resolves content present on an origin relay and content held only by peers.
- Duplicate/collapsed notices and concurrent ID asks produce one effective ingest and one normal notification.
- A normal notification never opens an empty post; failure remains visibly pending/degraded rather than notifying success.
- Unwatch before completion suppresses subscription notification without deleting unrelated ordinary content notifications.
- Existing notice trust audit verdicts still record verified/fake/inconclusive correctly at the ingest boundary.
- No notify-only option or consumer remains in the active UI/API path, and generated API artifacts match the cutover.

## Answer

### Storage/UI/API cutover (the notify-only removal above), done 2026-12-03

- **Backend**: `subscription.set` takes subject+value only (the `notifyOnly` request/response field is gone); `retention_active_interests` lost the `notify_only` column and its CHECK now also accepts `thread-content` (the durable watch scope). `ensureRetentionInterestScopes` triggers on the CHECK not naming `thread-content` — any pre-cutover table (with or without `notify_only`) rebuilds data-preserving. Docs synced: `backend/pkg/v3/API.md` + its `frontend/BACKEND_API.md` copy.
- **Frontend**: `FetchPlanChip` and the notify-only/fetch-everything toggle are gone; `setThreadWatch` writes the durable `thread-content` subject directly; `pinTag` composes the tag subscription (existing one preserved). Subscription surfaces label the row "Subscribed" (`subscriptionsSubscribed`); the four `fetchPlan*` l10n keys were removed and localizations regenerated. `_ThreadWatchRow` selects `kind == 'thread-content'` rows.
- **Sim tests**: the four notice scenarios' `notifyOnly: true` payload fields dropped.
- Tests: retention/sql/network packages green; the 25 subscription-related frontend tests green (`test/notice_subscriptions_test.dart`, `pinned_tags_provider_test.dart`, `tag_subscriptions_test.dart`). The remaining ticket work (immediate resolution, notification gating) stays open.

### Notice resolution and notification gating audit + frontend navigation (2026-12-03)

The backend chain the ticket demands was already in place end to end (`pkg/v3/modules/noticetrust`):
- **Immediate resolution**: `queueNoticeDelivery` spawns `resolveNoticePost` at arrival (not at
  sweep time); `ResolvePost`'s local miss asks the network (direct query + `RequestByID` kick) and
  lands answers through the ordinary `DeliverWireEvent` pipeline — signature, moderation,
  subscription-match, module ingest — before the notification can fire. Duplicate/collapsed notices
  share one resolution per post ID (the waiting/inflight/completed bookkeeping).
- **Gating**: `offerNoticeResolution` fires `notice.post` only when the audit verdict verifies, the
  signer equals the claimed author, the edition is still the latest, AND the subscription still
  matches at delivery time (`matchesNotice` re-check) — the unwatch-before-completion suppression is
  pinned by `TestSurface_UnwatchBeforeResolutionSuppressesNotification`. Unrelated ordinary
  notifications are untouched by a suppressed completion.
- **Trust audit**: arrival-triggered verification rides `applyAudit`'s once-per-edition dedup — a
  callback racing module writes cannot double-earn or mis-mark evidence.

**Frontend half landed now**: a `notice.post` row was non-navigable (no `_targetPostId` case) —
it now renders its own title (`notificationsSubscriptionPost`, en+cs) and opens the payload's
`postId` exactly like the ordinary post rows. The post is guaranteed held (the backend never
notifies before ingest), so the row never opens an empty surface.
Test: `notification_center_tap_test.dart` "a subscription notice row opens the post it names"
(title renders, tap pushes PostScreen with the named id).

Acceptance now covered: "a normal notification never opens an empty post" (navigation arrives at
held content), "no notify-only option or consumer remains" (the earlier cutover), generated API
artifacts match. The pending/degraded request-health readout stays with the request-status surfaces
(tickets 07/08).
