# 03: Make watched threads durable content subscriptions

Type: task
Status: open

## Change

Project every explicit thread watch into a durable content-shaped `WantList` for the thread root and eligible reply kinds. Do not substitute a `KindPostNotice` projection. Use one stable handle per root, a persisted reconciliation/delivery state, and exact-handle retraction on unwatch/renegotiation.

Bootstrap with at most the latest 100 comments, but continue all post-subscription backlog with resumable forward paging. Include direct and nested descendants, not only one reply level. Direct relay replay and two-phase Have/fetch may run concurrently with the live pump, but their ingestion and in-flight requests dedupe.

Fix durable publication semantics: recording a handle before an in-memory enqueue currently allows restart to suppress a want or retraction forever. Retrying must reuse the same replaceable edition/handle until a relay accepts it or reconciliation supersedes it; no duplicate handles merely for unconfirmed delivery. Every published want/fetch owns the response leases in ticket 08 on its actual accepted endpoints plus Home; they are shared per relay and renewed on bounded recheck, not one dead connection per watched thread. Queue acceptance, listener attachment, peer Have/content answer, local ingest, and healthy coverage are separate telemetry fields.

## Acceptance

- More than 100 post-subscription comments converges without a middle gap.
- Peer-only comments recover through content wants; direct and nested replies share the same exact root oracle.
- Killing after record but before physical delivery recovers the same pending want; the same test covers pending retraction.
- Eight days offline plus restart retains progress and renegotiates stale coverage without duplicate handles.
- Unwatch stops scheduling and suppresses late completion notifications; retained content remains subject to ordinary retention rules.
- 100 watched roots meet the 15-minute healthy-network recheck ceiling.
