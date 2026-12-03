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

## Answer (2026-12-03, routing half)

The want projection (`subscriptionWantList`'s `WatchScopeThread` shape), the persisted ledger, and
the retraction paths existed; this pass closed the two gaps the sim scenario exposed:

- **SQL filter cutover**: `DesiredSubscriptionWants`/`OrphanedSubscriptionWants` filtered
  `kind IN (person, tag, thread)` — a `thread-content` subscription's want was never published and
  its ledger row never orphaned on unwatch. Both queries now include `WatchScopeThread`.
- **Thread-home routing**: a RefEvents-shaped want published only to the requester's own audience
  (outbox + coverage + tag relays), which never includes the hub a peer-held reply lives on. The
  emission paths now stamp the root's `note_origins` into the published Note's relay hints
  (`Backfill.SetWantOrigins`, `stampWantNote`) — `GetPublishRelays`' existing hint leg turns them
  into publish targets. Wired at both composition roots (FFI `startBackfill`, sim
  `standSimCatchup`). Hints lost (no origins row, resolver error) degrade to the plain audience
  plan, never a failure.

Scenario: `pkg/hyfsim/thread_watch_test.go` — the watcher holds the root, watches durably
(`thread-content`), the want lands in the durable ledger with its deterministic handle, a peer-held
reply is recovered through the want→fetch→ingest chain, and the unwatch clears the ledger row. The
scenario also drove the capable-peer serve-recorder wiring into the sim (`SetPeerServeRecorder`).
