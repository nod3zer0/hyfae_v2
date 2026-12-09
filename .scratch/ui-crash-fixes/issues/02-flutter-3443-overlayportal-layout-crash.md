# 02 — "screen failed to draw" on the wasm tier: a Flutter 3.44.3 framework crash, not an app bug

Status: done (2026-12-09)

## The report (owner, 2026-12-09)

"screen failed to draw" right after a create-account boot on the
browser tier. Console:

```
A _RenderLayoutBuilder was mutated in _RenderLayoutBuilder.performLayout.
The RenderObject was mutated when none of its ancestors is actively performing layout.
  at RenderObject.attach → RenderBox.markNeedsLayout
EXCEPTION CAUGHT BY WIDGETS LIBRARY ... building KeyedSubtree-[GlobalKey#faa3a]
Assertion failed: framework.dart:2168:5  _elements.contains(element) is not true
  at Element._retakeInactiveElement
```

## Root cause: upstream flutter/flutter#188500

The assert pair is the exact signature of
[flutter/flutter#188500](https://github.com/flutter/flutter/issues/188500)
— "OverlayPortal reactivation during LayoutBuilder layout mutates render
tree", triaged `P2 framework` with reproducible steps. A shown
`OverlayPortal` (this app's only users: every `Tooltip`, via
`RawTooltip.overlayChildLayoutBuilder`) whose render child is re-activated
under a `GlobalKey` **while a `LayoutBuilder` is performing layout**
mutates the render tree in a way 3.44's `_debugCanPerformMutations`
rejects, and the mutation failure leaves an inactive element mid-retake —
which is the second assert. The `KeyedSubtree-[GlobalKey#faa3a]` in the
log's build frame is a framework-owned key (`_HeroState._key` /
`Scaffold._bodyKey` / `SelectableText.editableTextKey` are all
KeyedSubtree+GlobalKey constructions inside Material), not an app widget:
grep confirms the app creates no `GlobalKey`/`OverlayPortal` of its own
in the feed/gate paths.

Fixed upstream by [PR #186564](https://github.com/flutter/flutter/pull/186564)
(`becfd1a4e7f`, "Add/remove overlay child RenderObject from the tree in
`attach`/`detach`"): moves the deferred overlay child's theater add/remove
into `RenderObject.attach/detach` and makes `_addDeferredChild` reentrant.
Upstream's own analysis says the app pattern is legal framework behavior —
the assert, not the app, was wrong.

## Why the fix is the toolchain, not the app

- The fix commit ships in **3.46.0-0.1.pre and later**; **no 3.44.x
  tag contains it** (verified locally: `git tag --contains becfd1a4e7f`
  starts at 3.46.0-0.1.pre; 3.44.4 through 3.44.9 do not).
- This repo is pinned to 3.44.3 in all four `wasm-pages.yml` flutter
  steps, and the local SDK is 3.44.3 stable.
- Every app-side mitigation candidate was checked and none applies:
  no app-owned `OverlayPortal`/`GlobalKey`/`MenuAnchor`/`Autocomplete`
  exists (the framework's Tooltip and Slider value-indicator are the
  portal users), the app's `LayoutBuilder` sites carry no keys, and
  `FlutterError.onError` cannot prevent the render-tree mutation the
  assert guards (debug-only assert; release builds strip it, but the
  same reactivation on release simply corrupts silently — upstream
  #193566 documents release-mode fallout of the neighboring tooltip
  bug).

## The fix (2026-12-09)

- Local SDK upgraded 3.44.3 → 3.47.9 (newest well-soaked stable
  containing the fix; 3.47 has shipped nine patch releases since
  3.47.0, 3.50.2 is five days old and not chosen for a release
  pipeline that works today).
- `.github/workflows/wasm-pages.yml`'s four `flutter-version: "3.44.3"`
  pins bumped to `"3.47.9"` so release builds match the dev SDK.
- The Dart SDK steps 3.12.2 → 3.13.x with it (`sdk: ^3.9.2` in
  pubspec.yaml already admits 3.13; `flutter pub get` is unpinned in
  CI, so the lock file is what must be re-verified — done: full
  `flutter test` suite green on 3.47.9).

## Verification (2026-12-10)

- `flutter analyze lib test integration_test --no-fatal-infos`:
  0 errors (18 pre-existing warnings/info, unchanged classes).
- `flutter test`: **+889, all passed** (5 skips, the env-dependent
  integration tests).
- `make wasmtest` (backend): PASS across all suites.
- Full e2e in real Chromium on the rebuilt bundle: all six flows
  green (`unlock_twice`, `compose_image`, `avatar_reload`,
  `transport_defaults`, `cors_image`, `p2p_two_tabs`).
- `frontend/web/hyfae.wasm` byte-identical with the
  `frontend/build/web-e2e/hyfae.wasm` the harness served.

## Incidental findings fixed along the way (all pre-existing on the
committed base, found by the re-verification, none caused by the SDK)

1. **compose_screen.dart carried a literal `✕` in a comment** (left by
   76dc79cb) — the design-doctrine guard's zero-emoji ratchet flagged
   it. Reworded to "the close mark".
2. **`catchError` return-type warnings** under Dart 3.13's analyzer
   on six fire-and-forget surface-leg sends (post_screen ×2,
   tag_feed_provider ×2, profile_screen ×2): two `.then()` chains
   narrowed the future so the old `=> 0`/`=> false` defaults were
   mis-typed. Handlers now return the chain's own type.
3. **`intl 0.20.2` exact pin** → `^0.20.3`: flutter_localizations on
   3.47 requires it.
4. **`feed_language_filter_test` (3 tests)**: written against the
   All slice, but 76dc79cb made Home the default slice and an empty
   Home fires no feed request at all — the seeded posts never
   rendered and `pumpAndSettle` spun out on the gathering card.
   Fixed the harness: follow the seeded author (the home authors
   branch then fires post.feed) and use bounded pumps, the pattern
   empty_feed_gathering_test already documents.
5. **`tag_slice_rail_identity_test`**: same Home-default cause; the
   tap targets (post cards) never built. Same fix.
6. **`hidden_content_log_test`**: "the settings row opens the
   hidden-content log" still tapped the row on SettingsScreen, but
   f1806a44 (2026-12-05) moved it to ModerationScreen — the test
   was finding nothing. Now follows the door (tap Moderation first,
   then scrollUntilVisible on the lazy ListView row).
7. **`post_card_moderation_test`** (2 tests): the kill-switch test
   still tapped SettingsScreen for the tile f1806a44 moved to
   ModerationScreen — follows the door now. The cw-blur test
   predates `blursFor`'s category set: the mock now carries
   `cwBlur: [food]`, which is the engine's real contract.
8. **15 l10n keys were English-only** (hiddenContentDetails*,
   notificationsSearchAnswered*, searchStandingQueriesOtherTitle,
   uploadOutbox* — left by 2026-12-09's commits), tripping the
   secret_store_guard's Czech ratchet (`_knownCsGaps` is empty on
   purpose). Czech translations added for all 15; gen-l10n clean.
