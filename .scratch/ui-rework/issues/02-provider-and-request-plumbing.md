# 02: Provider and request plumbing cleanup

Type: task
Status: resolved

Foundation ticket two of two (see 01 for the other). The audit found two
coexisting request styles — `EngineHelper` and direct `engine.send` with
event-filtering inside the three feed controllers — and ~44 hand-written
Riverpod providers, `NotifierProvider.autoDispose[.family]` dominant, no
code generation. The sketched surfaces will each need providers; deciding
the pattern once, here, keeps ten surface tickets from each inventing
their own.

## Scope

- Pick the one request style for new code (`EngineHelper` vs direct
  `engine.send`) and record it; migrate opportunistically, not as a
  big-bang.
- Define the provider pattern for new surfaces: when autoDispose + family
  are appropriate, how the feed controllers' event-filtering style is
  replaced for new surfaces.
- Delete or quarantine the dead code the audit flagged: `feed_card.dart`,
  `module_composer.dart`, `feed_models.dart` (zero importers — the live
  card is `TwitterPostCard`), and `trust_evaluation_provider.dart` (three
  engine-free dummy providers with hardcoded state).
- Also delete the orphaned rating widgets if nothing imports them after
  the above: `wot_rating_hold_wrapper.dart`, `accuracy_slider.dart`.

## Done when

A surface ticket can copy one documented pattern for "call a backend op,
hold the result in a provider, react to engine events" without consulting
more than one example.

## Answer

Resolved 2026-09-25.

**Pattern picked (the one request style):** `EngineHelper.sendQuery` /
`sendCommand` for everything — no direct `engine.send` in new code. The
wiki module is the reference implementation; the pattern is codified in
`frontend/lib/shared/engine/README.md` (request style, provider shape,
event-listen rule, ordering rule, anti-patterns).

**Provider pattern for new surfaces:** `NotifierProvider.autoDispose
.family<Controller, State, Arg>` with plain `Notifier`, `build()` kicks
off `refresh()` unawaited and returns loading-state, immutable state
classes with `copyWith`, errors caught into `state.error` (never
swallowed), `EngineHelper.sendQuery` future assigned to a local before
the `await` so `state` is never written synchronously from `build()`.
Event-reactive surfaces (feeds) subscribe via
`engineProvider.events.listen` in `build()` + `ref.onDispose` cancel.
No riverpod_generator — hand-written providers remain the convention.

**Dead code deleted** (all verified zero-importer first):
`lib/src/shared/feed/feed_card.dart`, `module_composer.dart`,
`lib/src/core/domain/feed_models.dart`,
`lib/modules/trust/trust_evaluation_provider.dart` (engine-free
dummies), `lib/shared/widgets/wot_rating_hold_wrapper.dart`,
`lib/shared/widgets/accuracy_slider.dart` (orphaned rating widgets).

Verification: `flutter analyze` — 9 issues, all pre-existing
(`withOpacity` deprecations in compass_grid, one null-check info, one
private-type info); zero new issues, and the deleted files took the
trust_evaluation warning with them.
