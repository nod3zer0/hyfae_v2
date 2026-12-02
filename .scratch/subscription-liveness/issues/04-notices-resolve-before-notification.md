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
