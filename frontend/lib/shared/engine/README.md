# Engine request & provider patterns

The house style for talking to the backend engine and holding the result
in Riverpod. Codified by the ui-rework effort (ticket 02); wiki module is
the reference implementation.

## Requests: `EngineHelper`, always

Every engine request goes through `EngineHelper` (engine_helper.dart):
`sendQuery` for queries (returns the payload, throws on error/empty),
`sendCommand` for commands (throws on error). Never call
`engine.send(EngineRequest(...))` directly from providers — the two
historic direct-style controllers (`twitter_feed_provider.dart`,
`twitter_tag_feed_provider.dart`) predate the helper and are being
migrated opportunistically, not held up as the pattern.

`EngineHelper.sendQuery` deliberately throws when a query returns no data
(`ack`/empty payload) — that is the "mock engine loaded instead of the
real one" signature, better surfaced as a load error than an empty UI.

## Providers: Notifier + autoDispose family

- Default shape: `NotifierProvider.autoDispose.family<Controller, State,
  Arg>` with a plain `Notifier` — see `wikiArticleProvider` in
  wiki_providers.dart as the canonical example.
- `build()` kicks off `refresh()` unawaited and returns the initial state
  (loading/empty). State classes are immutable with `copyWith`.
- **Ordering rule** (bug it prevents: a synchronous `state` write inside
  `build()` throws before the initial value is assigned): assign the
  `EngineHelper.sendQuery(...)` future to a local, then `await` it in the
  `try`, so `state` is written only after the await — see
  `WikiArticleController.refresh` and its comment.
- Error handling: `on Exception catch` → `state.copyWith(error: ...)`;
  never swallow into loading=false with no error (the DM provider's
  historic failure mode).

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
