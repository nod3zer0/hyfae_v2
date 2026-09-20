# 32: Push delivery — give modules a way to tell the app something happened

**What to build:** v3 has no push delivery at all, and it is load-bearing on
three surfaces. `cmd/hyfae_ffi/engine.go:126-132` says so in its own comment —
"Module-initiated push events have no delivery mechanism yet… wiring push
delivery is future work" — and `module.MemoryNotifier` (the engine's default) only
appends to an in-memory slice no transport ever drains. The FFI shim emits exactly
three event types: `result`, `ack`, `error`. Everything the old app treated as a
push is therefore dead code: five `wiki_article.new` handlers,
`wiki_endorsement.new`, `wiki_merge_request.new`/`.response`, `comment.new`,
`chat_update`, `relay/negotiation.update`, and a commented-out `event.new`. The
cutover batch (tickets 22/26/28/31) deletes these handlers and standardizes the
affected lists on explicit refresh/polling — friendship's 5 s poll with its
generation counter (ticket 17) is the working precedent — which is honest but
fundamentally a latency compromise. This ticket is the thing that replaces the
compromise, scoped as a *design* first: it decides who emits, which events, over
what channel, with what backpressure.

It also finally serves the glossary's **Notifier** term (an author-aware "this
happened to *you*" alert, distinct from a feed refresh) which currently has no
implementation behind it at all.

**Blocked by:** None — it's backend-internal, independent of the vocabulary
cutover. But it should land *before* ticket 31 Phase 2 (chat), which is the
surface most hurt by poll-only.

**Status:** done (2026-09-20) — both legs landed; see implementation notes

## Design answers (2026-09-20, pre-implementation)

**(0) Discovered prerequisite — inbound ingestion.** `engine.DeliverEvent` has
no production caller: the FFI composition root never feeds relay-received
events into the module system, so module subscriptions (and therefore every
module notification, friendship's included) only fire in tests. A notifier
drain without inbound ingestion is another dead path — exactly what this
batch exists to eliminate. So this ticket wires **both** legs:

- *Inbound*: a standing `ConnectionManager.Subscribe` in `cmd/hyfae_ffi` whose
  wire filter is the union of every module subscription's kinds (new
  `Engine.SubscriptionFilters()`), fed note-by-note into `eng.DeliverEvent`
  (raw signed bytes → `nostr.Event`). Local per-module filtering stays
  authoritative — the wire filter over-matches on purpose. Dedup by note id in
  the pump (module stores are idempotent, but `Notify` would re-fire).
- *Outbound*: the existing `WithNotifier` engine option — the FFI root
  constructs a notifier that marshals each `module.Notification` onto the
  existing `eventSink` as a fourth event type, `notification` (module =
  n.Module, operation = n.Type, payload = {for, payload}). No new cgo export.

**(1) Which events.** Notifier-grade personal events only, and only those a
UI surface already waits on: friendship's existing three
(request.received/accepted/rejected) plus two new wiki ones
(merge.request.received for the target author, merge.response.received for the
proposer). Comment/reaction notifications are named as follow-up — the
comment module emits nothing today and inventing its vocabulary is not this
ticket's call. Ambient feed churn stays pull.

**(2) Who emits.** Modules call `ctx.Notify` (the engine-owned port) —
unchanged. The engine derives nothing itself; notifications are already
author-aware and module-typed at the source. Emissions live in ingest paths
(subscription Handles), never in the local actor's own write op, so an
action's originator never notifies themselves.

**(3) Transport.** Drain onto the existing FFI event callback — one channel,
already thread-safe end-to-end (CGo callback → `NativeCallable.listener`
posts onto the Dart isolate). A second `hy_set_push_callback` export was
rejected: two callbacks share nothing (separate registries, separate lifetime
bugs) and buy nothing — request/response events already carry a requestId the
push events simply don't set. `EngineHelper.sendRequest` filters by type
(result/error/ack), so `notification` events are invisible to it by
construction. Relay selection for the inbound subscribe uses a bootstrap
fallback in `GetOptimalRelays` (mirroring Convergence's own
`targetRelaysFor` fallback) — strictly additive: only a filter that planned
zero relays today changes behavior, from "silently subscribe to nothing" to
the day-zero seed.

**(4) Backpressure/reconnect.** The pump goroutine delivers serially into
`DeliverEvent`; a slow module handler backpressures that relay's channel
(latency, no loss — `wssConn.Subscribe`'s forwarding goroutine blocks on
send, guarded against cancel). No coalescing at this volume. A push the app
missed while killed is answered by re-query: friendship refreshes at provider
build (app start) and on app resume (lifecycle observer), the merge inbox at
screen open — stated here rather than left to chance. Known accepted
limitations, recorded in the ADR: the raw `ConnectionManager.Subscribe`
handle is not re-established onto relays Convergence adds later (a relay it
holds is protected from disconnect by `incSub`, but newly-converged relays are
not subscribed until restart), and the day-zero firehose volume on the custom
kinds' broad filters is the modules' own declared shape (their doc comments
already accept ungated broad ingestion pending the WoT/anti-amplification
work).

- [x] **Design questions answered before code, written down:**
      (1) Which events are worth a push at all — Notifier-grade personal events
      (comment on your post, reaction, accepted friend request, incoming merge
      request) versus ambient feed churn that polling handles fine? A push channel
      for everything is a poll with extra steps.
      (2) Who emits — modules call a `Notifier` port the engine owns, or the
      engine derives pushes from events it already routes?
      (3) Transport — drain `MemoryNotifier` onto the existing FFI event callback
      (one channel, ordered, but shares backpressure with request/response), or a
      second callback registered via a `hy_set_push_callback`-style export?
      (4) Backpressure/coalescing when the UI is backgrounded.
- [x] `module.MemoryNotifier` becomes more than a placeholder, or is replaced; its
      own doc comment ("a reasonable default before persistence/push delivery
      lands") is this ticket's mandate.
- [x] `cmd/hyfae_ffi/engine.go` shim gains the chosen push path; the
      "no delivery mechanism yet" comment is updated or removed.
- [x] A push event carries enough to route on the Dart side without a follow-up
      query (module, operation/name, the subject id), matching how the glossary
      describes **Notifier** — surfaces an already-received event locally, never
      itself delivers over the network.
- [x] Dart: the surfaces with a real-time product need re-subscribe to pushes —
      friend requests can drop the 5 s poll (17's generation-counter comment points
      here), merge-request inbox, and whichever Notifier surface the design names.
- [x] Reconnect/replay semantics documented: what a push the app missed while
      backgrounded does (re-query on resume is acceptable and should be said, not
      left to chance).
- [x] This decision is ADR-worthy (hard to reverse once modules call it; a future
      reader will ask why this shape over polling; real alternatives) — write
      `docs/adr/` entry alongside the code.

## Implementation notes (2026-09-20)

Backend (all tests green, `go test ./... -count=1`):

- `Engine.SubscriptionFilters()` (engine.go) — union of every module
  subscription's kinds, sorted/deduped; nil when no kind-scoped subs exist.
  Two engine tests cover union/dedup/sort and the nil case.
- Wiki module emits from ingest: `merge.request.received` (For = target
  author, skip when signer == target) and `merge.response.received`
  (For = proposer, skip when signer == proposer). One cross-user test
  covers both directions plus the self-echo suppression.
- FFI root: `sinkNotifier` (For-filter + `"notification"` EngineEvent with
  `{for, payload}` object payload) and `startEventPump` (standing
  `ConnectionManager.Subscribe` on the union kinds → unmarshal Raw →
  `DeliverEvent`, id-dedup capped at 4096). `shutdownLocked` cancels the
  pump subscription **before** waiting on its done channel — the pump's
  range only ends on cancel, so waiting without cancelling deadlocks (bug
  caught by the existing lifecycle test, fixed before commit).
- `ConnectionManager.Subscribe` falls back to `DefaultBootstrapRelays`
  when Rendezvous plans zero endpoints (scoped to Subscribe, not the
  planner: a one-shot Query's empty plan is an honest empty result, a
  standing subscription to nothing is a silently dead stream — the
  fallback initially lived in the planner and broke
  TestQuery_HistoricalModeRoutesThroughHints; reverted and rescoped).
- FFI push tests (`cmd/hyfae_ffi/push_test.go`): sinkNotifier unit test
  (For-filter, event shape, requestId==0, object payload) and an
  end-to-end pump test (signed note → ConnectionManager with bootstrap
  fallback → pump → DeliverEvent → module → sink, plus dedup of a
  repeated note).
- `module.MemoryNotifier` doc comment updated to state its role: engine
  default/test double; production drains via the composition root's own
  Notifier (ADR 0024).
- ADR 0024 written (`docs/adr/0024-push-delivery.md`).

Dart (85/85 tests, analyzer at the 11 pre-existing issues):

- `MockHyfaeEngine.emit()` — test-side injection of engine-initiated
  events (the FFI push path's stand-in).
- `FriendshipController`: the 5 s poll is gone; refreshes on
  `notification`/`friendship` events and on app resume
  (`WidgetsBindingObserver` via a private `_ResumeObserver`; a push missed
  while backgrounded is answered by re-query on resume, per ADR 0024).
  Generation counter kept (overlapping refreshes still race).
- `WikiMergeRequestsController` (both directions): refreshes on
  `merge.request.received` / `merge.response.received` notifications.
- Tests: friendship notification refresh + non-friendship notification
  no-op; wiki merge inbox notification refresh.

## Comments
