# Engine request & provider patterns

The house style for talking to the backend engine and holding the result
in Riverpod. Codified by the ui-rework effort (ticket 02); the feed and
thread providers are the current reference implementations.

## Requests: `EngineHelper`, always

Every engine request goes through `EngineHelper` (engine_helper.dart):
`sendQuery` for queries (returns the payload, throws on error/empty),
`sendCommand` for commands (throws on error). Never call
`engine.send(EngineRequest(...))` directly from providers; use the
helper's request correlation and error handling instead.

`EngineHelper.sendQuery` deliberately throws when a query returns no data
(`ack`/empty payload) — that is the "mock engine loaded instead of the
real one" signature, better surfaced as a load error than an empty UI.

## Providers: Notifier + autoDispose family

- Default shape: `NotifierProvider.autoDispose.family<Controller, State,
  Arg>` with a plain `Notifier` — see the feed and thread providers as
  current examples.
- `build()` kicks off `refresh()` unawaited and returns the initial state.
  A cold query starts loading/empty; a revisitable query seeds synchronously
  from `sessionDataCacheProvider` and renders its held value while the refresh
  runs. State classes are immutable with `copyWith`.
- **Ordering rule** (bug it prevents: a synchronous `state` write inside
  `build()` throws before the initial value is assigned): assign the
  `EngineHelper.sendQuery(...)` future to a local, then `await` it in the
  `try`, so `state` is written only after the await. Follow the same
  generation guard used by the thread provider for late responses.
- Error handling: `on Exception catch` → `state.copyWith(error: ...)`;
  never swallow into loading=false with no error (the DM provider's
  historic failure mode).

## Session snapshots

`shared/providers/session_data_cache.dart` owns last successful values and
in-flight reads for one engine-keyed `ProviderScope`. Extend
`SessionQueryController<T>` for request/response surfaces that should render
instantly on navigation. Keep the controller `autoDispose`: the snapshot stays,
but off-screen subscriptions, timers, and network legs stop. Use `refresh()`
for pull-to-refresh and `DataRefreshButton`; use `load()` where a dependent
provider previously awaited another provider's `.future`. Full-screen loading
and error states are only for a query with no held value.

## Engine events: listen where they change state

For surfaces that must react to engine-pushed events (notifications, dm
threads), subscribe in `build()` via
`ref.read(engineProvider).events.listen(...)` and cancel in
`ref.onDispose`, and register the app-resume refresh through the shared
`observeAppResume` helper (shared/providers/app_resume_observer.dart) —
the `NotificationController` and dm provider shapes. The historical
central-owner claim ("a single notification filter owned by main.dart's
plumbing, not per-surface") no longer holds: each stateful surface owns
its own subscription and resume-refresh, filtered to its own event
types. For pure request/response surfaces, don't subscribe at all:
`EngineHelper`'s response matching already handles it.

## What not to do

- No direct `engine.send` in new code.
- No `FutureProvider` with manual side-effect refreshes; use Notifier.
- No codegen (riverpod_generator): ~44 hand-written providers are the
  codebase convention; introducing codegen is a separate decision.
- No dummies: providers with hardcoded state (the deleted
  `trust_evaluation_provider.dart`) get deleted, not parked.
