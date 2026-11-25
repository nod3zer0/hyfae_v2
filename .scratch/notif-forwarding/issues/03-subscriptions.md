# 03 — Subscription scopes + persistent want projection

Status: resolved
Type: task
Blocked by: 01

## Body

Implement active subscriptions per spec §Active subscriptions:

- Extend `retention_active_interests` (schema.sql:1097) with notice scopes: `person-notice`, `exact-tag-notice`, `thread` (thread keyed on `Note.ReplyTo.Root`; thread scope is a new scope kind).
- Wire projection: persistent wants `Kinds=[noticeKind]` + `Authors` / `Tags` / `RefEvents=[rootId]` (existing WantList.Match() covers all three).
- Want-lifecycle carve-out (audit): dedicated ledger + cadence in Backfill following the `fillSavedArticleGaps` outstanding-check pattern (backfill.go:562) — published ONCE per change (each re-publication burns EmissionBudgetDiscovery=10/hr at every responder), Retracted edition published on change/unsubscribe (retraction = supersede; stale wants otherwise answer Haves forever).
- Notify-only vs fetch-everything distinction per subscription (backend field; UI consumes in ticket 09).

Spec: .scratch/notif-forwarding/spec.md §Active subscriptions.

## Acceptance

- Subscribe/unsubscribe person/tag/thread publishes want + retracts superseded edition.
- Wants persist across Backfill sweeps without re-emission or retraction.
- Existing exact-tag/person content retention scopes unaffected.

## Comments

## Answer

Implemented (all under `backend/`, on top of ticket 01's `KindPostNotice`=30011):

- **Notice scopes in the single active-interest mechanism** — `repository/sql/schema.sql`: `retention_active_interests` CHECK extended to `('exact-tag','person','person-notice','exact-tag-notice','thread')` + `notify_only INTEGER NOT NULL DEFAULT 0` column; new ledger table `retention_subscription_wants(scope PK, handle, updated_at)`. `store.go` `ensureRetentionInterestScopes` rebuilds pre-ticket-03 tables data-preserving (legacy CHECK would reject the new kinds; CHECK cannot be altered in place — `ensureLabelMultiplicityKey` shape). Kind constants live in `network` (`NoticeScopePerson/Tag/Thread`) so wire shape and SQL filter cannot drift.
- **Repository** — `repository.RetentionRepository` gains `SubscribeNoticeInterest` / `UnsubscribeNoticeInterest` (delete, not soft-off: thread roots are unbounded); `ActiveInterest.NotifyOnly` rides the existing reads. `SQLStore.SubscriptionWants()` exposes the ledger as `network.SubscriptionWantLedger` (`DesiredSubscriptionWants` = subscribed notice scopes LEFT JOIN ledger handles; `OrphanedSubscriptionWants` = ledger rows with no subscribed notice interest; record/clear writes).
- **Want projection** — `network/subscription_wants.go`: `Backfill.SetSubscriptionWants` + `Backfill.RefreshSubscriptionWants`. Per scope: desired-and-unrecorded → publish `WantList{Kinds:[KindPostNotice], Authors|Tags|RefEvents}` at a fresh handle and record it; desired-and-recorded → outstanding, nothing emitted (no re-emission per sweep or restart); recorded-but-unsubscribed → `WantList{Handle, Retracted}` at the recorded handle (supersede), then clear. Uses `emitWantLiteral` deliberately (not `emitWant`): one exact subject under one ledgered handle — accepted-group expansion would mint alias handles the ledger could not retract. Sweep leg calls it each tick (the ledger check IS the once-per-change discipline); `cmd/hyfae_ffi/engine.go` wires the seam in `startBackfill` and fires `retentionMod.OnSubscriptionsChanged → backfillRef.RefreshSubscriptionWants()` so a change publishes/retracts immediately.
- **Backend ops (ticket 09's input)** — retention module: `subscription.set` (subject person|tag|thread + value + notifyOnly), `subscription.remove`, `subscription.list`; `OnSubscriptionsChanged` is a separate listener set from `OnInterestsChanged` (a subscription change must not re-plan the pump's delivery scope).
- **Unaffected paths** — `SubscribedTags`/engine tags REQ still filter `kind='exact-tag'`; `ReplaceExactTagInterests` wholesale replace touches `kind='exact-tag'` rows only; retention policy tiering matches `person:`/`exact-tag:` scope keys, which notice scopes never collide with (`person-notice:alice` ≠ `person:alice`).

Verification: `go build ./...`; new tests `pkg/v3/network/subscription_wants_test.go` (publish-once-per-scope incl. sweep, retract-on-unsubscribe reusing the recorded handle, tag/thread shapes, pre-recorded-handle restart case, nil-seam no-op), `pkg/v3/repository/sql/subscription_wants_test.go` (legacy-table rebuild migration + ledger round-trip incl. orphan-after-unsubscribe and mode-flip keeping the handle), `pkg/v3/modules/retention/subscription_test.go` (ops persist + fire hook once per change, reject bad subjects, interest.set leaves notice scopes alone, tags REQ set stays content-only). Full suites green: `pkg/v3/network`, `pkg/v3/repository/sql`, `pkg/v3/modules/retention`, `pkg/v3/modules/storage`, `pkg/v3/engine`, `cmd/hyfae_ffi` (FTS5-tagged runs). Regenerated gated docs: `pkg/v3/API.md`, `frontend/BACKEND_API.md`+`.json`, `docs/ERD.mmd` (+ ERD-notes entry).
