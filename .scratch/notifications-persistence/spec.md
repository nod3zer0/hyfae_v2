# Notifications persistence in hyfsim

## Problem

fame6 and fame7 both measured zero notifications for every persona
(notificationBacklog 0 in every snapshot, empty notification tables in
every store) despite 3,083 comments and 3,269 ratings landing in
fame7 — plenty of `post.commented` and `post.rated` events whose
ingest paths call `ctx.Notify.Notify`.

Root cause (verified against the fame7 stores): the engine's default
notifier is `module.MemoryNotifier` — an in-memory test double that
never drains anywhere. The FFI production root installs its
`sinkNotifier` via `engine.WithNotifier`; hyfsim's world bootstrap
never installs anything, so every notification a persona's engine
emits on ingest evaporates.

## Decision

hyfsim installs a store-backed notifier at persona boot: the same
author-awareness and idempotent content-derived row id the FFI
`sinkNotifier` uses, minus the live-app event forward (hyfsim has no
push consumer — the stored rows are the whole story). One small type
in world.go, wired as one more `engine.WithNotifier` option where the
persona's engine is built.

## Consequences

- The notification center finally measures something: snapshot
  backlogs, the report's notifications-per-persona invariant, and the
  brain's notableEvents prompt block all read real rows.
- fame6/fame7's zero-notification numbers are explained as a harness
  gap, not an engine gap — thesis text must not cite them as system
  behavior.
- Validation is a unit test (a comment on alice's post persists a
  `post.commented` row in alice's store); a full-run re-measurement
  rides the next overnight, not this change.
