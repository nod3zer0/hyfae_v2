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
