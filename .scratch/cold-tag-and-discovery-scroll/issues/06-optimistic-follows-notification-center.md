# 06 — follow freeze round two, optimistic follows, and a real notification center

## User reports (live test, 2026-09-29)

1. "when I click follow it frezes then it says failed to load follows
   fututre not complete timeout. Try to use optimistic handling and if it
   failes notify user by notification center."
2. "While we at it the notifications are missing I think, cant find the
   bell in UI."
3. "Also some more robust notifications centre would be nice. With
   history, fetchings in progress, subscribed waiting event etc.... for
   network like this."

## Diagnosis

### 1. The freeze was NOT the listener fan-out this time — it was the replan's lock

Ticket 05 moved the follow listeners onto their own goroutine, so the
follow.add ack itself was fast. The freeze moved one step down the
chain: after the ack, the profile screen refreshed the follows list, and
**that** request timed out. Root cause: `replanNetPump` (the follow
listener) still ran its whole body — including `startEventPump`'s
**serial relay dials** (10s WSS timeouts × seeds × subs on this
relay-restricted host) — while holding `lifecycleMu`, and
`EnqueueRequest` takes `lifecycleMu` for **every FFI request**. One
follow's replan parked the entire request channel behind a dial
marathon: every screen's reads timed out ("freeze then failed to load
follows").

The fix is split by what each half of a replan actually is:

- **Teardown is fast** (cancel subscriptions, drain the pump — no wire
  round trips) and runs **synchronously** under `pumpMu`. This is a
  hard contract, not an optimization: `relay.handleRemove` fires its
  pins-changed listeners synchronously expecting the pump teardown to
  have completed before it re-reads `SubCount` for its disconnect
  decision. The first version of this fix deferred the teardown too,
  and the removed relay lingered in the connected list forever
  (TestRelayModuleFfiRoundTrip caught it — that test failure was the
  contract speaking).
- **Start is slow** (the dials) and runs on its own goroutine holding
  **no lock any request path takes** (`startMu` serializes starts only;
  shutdown never takes it, so a hung dial cannot park ShutdownEngine
  either). A generation counter (`pumpGen`, bumped by every teardown)
  plus the cycle's `done` channel decide at assignment time whether the
  start still owns the slot; a superseded start cancels its own pump.

### 2. The bell existed but was mounted nowhere

`NotificationBell` (lvp-finishing ticket 01) was reachable only
through the menu sheet. The feed's app bar had search and hamburger.

### 3. The center was a bare list with no network surface

History existed (store-backed, survives restarts), but nothing showed
what the *network* was doing — in-flight fetches, relay connection
state — and a failed optimistic action had nowhere durable to land.

## Fixes

### Backend

- `replanNetPump` restructured per above (synchronous teardown under
  `pumpMu`, async start under `startMu`, `pumpGen` generation guard);
  `InitEngine`'s initial pump setup now also takes `pumpMu` (same
  lifecycleMu→pumpMu order as shutdownLocked) so a previous cycle's
  async fire cannot interleave with it.
- Two pre-existing cross-cycle races found by `-race -count=3` (they
  predate this ticket but only surface under the async listener
  fan-out + rapid restart the tests now do): the profile-backfill
  goroutine and the clearDiscoveryFor follow-listener read the
  package vars (`netFollows`, `selfPubkey`, `store`) at run time while
  the next `InitEngine` reassigns them — both now capture locals at
  launch.
- `notification.raise` (new op): files a locally-raised notification
  row (the frontend's action-failure surface) — idempotent sha256
  content id like the sink notifier's, `notification.action.failed`
  type on the wire.
- `relay.list` items gain `connected` — rows are listed even when down
  (disabled verdicts, unreachable bootstrap seeds), and "listed but
  down" was indistinguishable from "listed and up" until now.

### Frontend

- `followsProvider` is a `NotifierProvider` with optimistic
  follow/unfollow: apply locally, send the command, reconcile via a
  refresh on success; on failure roll back, file an
  `ActionFailureNotifier` row (through `notification.raise`), and
  rethrow so the caller still shows its inline snackbar.
- The profile screen's follow dialog normalizes its input
  (`normalizePubkey` — hex or npub with bech32 checksum verification,
  the decoder mirrors go-nostr's polymod check) and refuses self.
- The follows-list unfollow button and `_FollowAuthorButton` both go
  through the optimistic controller.
- `NotificationBell` mounted in the feed's app bar between search and
  the menu.
- The notification center gained three sections:
  - **fetching** — in-flight wantlist queries from
    `backfillStatusProvider`. No v3 code emits the
    `rendezvous`/`backfill_status` push yet (the provider's header has
    documented this gap since ticket 24), so `markStarted` registers
    locally-launched queries under the same queryId key a future
    backend push would use — the two call sites (feed scroll's
    tagRange, wiki ghost-node dTag) mark their queries.
  - **network** — every planned relay with its live connection state
    (the new `connected` field), source, and off-verdict: the
    "subscribed / waiting" surface for a network like this.
  - **history** — the existing notification rows, now including
    `action.failed` rendering (action, target, reason from the
    payload).

## Tests

- Backend: `TestFollowDoesNotFreezeRequestChannel` (a dialer armed to
  hang forever after init; follow.add acks within 2s and an immediate
  follow.list answers with the target — the exact freeze report),
  `TestNotification_RaiseFilesLocallyRaisedRow` (raise lists as
  notification.action.failed, unread bumps, duplicate raise is still
  one row, markRead clears), `TestNotification_RaiseRequiresType`.
  TestRelayModuleFfiRoundTrip caught the deferred-teardown regression
  above and now passes again; the whole FFI suite is clean under
  `-race -count=3` across 8 consecutive runs.
- Frontend: `network_provider_test.dart` rewritten for the Notifier
  shape (terminal-state polling helper — Riverpod 3's NotifierProvider
  has no `.future`); the existing profile_follow_button tests pass
  unchanged over the optimistic controller.

Full backend suite green, 148 frontend tests green, analyze clean (10
pre-existing infos), API docs regenerated both forms (notification.raise
and relay.list's connected are new on the wire), libhyfae.so rebuilt.

## Open questions (not blocking)

- The backfill "fetching" section only knows about queries the
  **frontend** launched (feed scroll, wiki ghost node). Anything the
  backend kicks off on its own (profile.fetch's backfill, the pump's
  own reads) does not appear there — closing that needs the v3 push
  emitter that ticket 32 never landed, and the markStarted keys are
  chosen to be forward-compatible with it.
- A resolved query (completed/timeout) stays in the backfill map until
  dismissed; the center's fetching section filters to started/receiving
  only, so a timeout the user never opens the center for lingers in
  memory harmlessly. The clear-on-resolve cadence is a UI polish
  question, deferred.

## Code review findings (fixed post-commit, 2026-09-29)

1. **Stored notification payloads were wrapped one level too deep**
   (pre-existing, surfaced by this ticket's action.failed rows):
   `sinkNotifier` marshalled the module payload as `{for, payload:{...}}`
   and stored THOSE bytes, while the center's renderer reads keys at the
   top level (`n.payload['action']`, `n.payload['excerpt']`,
   `n.payload['content']`). Every stored notification row — dm previews,
   comment excerpts, friendship peers, and the new action.failed
   details — rendered blank on a real device; the module tests and
   frontend tests never caught it because both seed the store with the
   unwrapped shape directly, bypassing the real write path. Fix on
   three sides: `sinkNotifier` and `notification.handleRaise` now store
   the module's own payload verbatim (the live event keeps the {for,
   payload} wrapper — it exists for the Dart `EngineEvent.fromJson`
   Map-parse path and no consumer reads its contents; all live-event
   consumers only re-query), `AppNotification.fromJson` unwraps legacy
   wrapped rows already in the user's DB (a payload whose only keys are
   "for" and "payload" is a wrapper — no module payload uses either
   key), and both Go tests plus a new frontend test pin the stored
   shape. Note the content-derived id digest changed for raise rows
   (it hashes the stored bytes) — raise ids are not persisted anywhere
   long-lived, so nothing keys on the old ones.

2. Minor: `_applyOptimistic`'s empty-list sentinel used `identical(...)`
   (an empty-but-loaded list would skip optimistic applies) — now
   `current.isEmpty`; a dangling trailing doc comment and a doubled
   `@override` removed.
