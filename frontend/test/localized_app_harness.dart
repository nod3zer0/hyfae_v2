import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/theme/app_theme.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

/// Pumps [home] under the app's real localization wiring.
///
/// Any screen converted to `AppLocalizations` needs the delegate in its test
/// tree, and with `nullable-getter: false` in l10n.yaml a missing delegate
/// throws at the lookup — loudly, which is the point in production and just
/// noise in a test that is not about localization at all. Rather than every
/// harness hand-copying the delegate list (a hand-copied list is how the
/// Cupertino delegate went missing once already), the copy lives here, next to
/// the engine harness every widget test already needs.
///
/// The MaterialApp mirrors `app.dart`: locale from [effectiveLocaleProvider]
/// (so tests steer language through the persisted preference or a stubbed
/// `platformLanguageCode`, not a test-only `locale:` argument),
/// `AppLocalizations.supportedLocales`, and
/// `...GlobalMaterialLocalizations.delegates`.
///
/// [overrides] go into the SAME scope as the engine, because there is nowhere
/// else they would work: a nested `ProviderScope` does not apply its own
/// `overrides` — measured, not assumed, since wrapping this harness's tree in a
/// second `ProviderScope` is enough to make `engineProvider` throw "must be
/// overridden" from inside a screen that has always resolved it fine. A caller
/// that needs an override therefore passes one here instead of building a scope
/// of its own around the result.
///
/// Naming `Override` means importing `riverpod/misc.dart`, which has no entry of
/// its own in `pubspec.yaml` — it arrives through `flutter_riverpod`, which pins
/// its version — hence the waiver on that import.
Future<MockHyfaeEngine> pumpLocalizedApp(
  WidgetTester tester,
  Widget home, {
  Map<String, Map<String, Object?>>? responses,
  Map<String, Map<String, Object?>>? failures,
  void Function(EngineRequest request)? onSend,
  MockHyfaeEngine? engine,
  Widget Function(Widget app)? outerWrap,
  bool appTheme = false,
  List<Override> overrides = const <Override>[],
  List<Map<String, Object?>> noticeSubscriptions =
      const <Map<String, Object?>>[],
}) async {
  final MockHyfaeEngine injectedEngine =
      engine ??
      MockHyfaeEngine(
        responses: responses,
        failures: failures,
        onSend: onSend,
        noticeSubscriptions: noticeSubscriptions,
      );
  await injectedEngine.initialize();
  addTearDown(injectedEngine.shutdown);
  Widget app = ProviderScope(
    overrides: [
      engineProvider.overrideWithValue(injectedEngine),
      // The caller's, after the engine's: this is the root scope, so it is the
      // only one whose overrides riverpod reads.
      ...overrides,
    ],
    child: Consumer(
      builder: (BuildContext context, WidgetRef ref, _) => MaterialApp(
        locale: ref.watch(effectiveLocaleProvider),
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
          AppLocalizations.delegate,
          ...GlobalMaterialLocalizations.delegates,
        ],
        // The app root pins the dark theme (app.dart: theme + darkTheme
        // + ThemeMode.dark). A render harness that skips it screenshots
        // Material's light default, not this app — so the shot lies.
        // Off by default: the widget tests written against the bare
        // MaterialApp keep rendering exactly as they always did.
        theme: appTheme ? AppTheme.darkTheme : null,
        darkTheme: appTheme ? AppTheme.darkTheme : null,
        themeMode: appTheme ? ThemeMode.dark : ThemeMode.system,
        // The review shots judge the top chrome; the diagonal DEBUG
        // ribbon (which the real debug build does draw) covers a
        // corner of it. A screenshot-only concern, so it goes with
        // the screenshot-only flag.
        debugShowCheckedModeBanner: !appTheme,
        home: home,
      ),
    ),
  );
  // outerWrap sits ABOVE the MaterialApp, so it sees routes a screen
  // pushes on top of home (modal sheets, dialogs) — the screenshot
  // harness relies on that to capture overlays in one boundary.
  if (outerWrap != null) {
    app = outerWrap(app);
  }
  await tester.pumpWidget(app);
  return injectedEngine;
}

/// Drives the composer's tag flow: opens the tag field ("Add tags"),
/// types [tag], and commits it with the keyboard action - the field's
/// onSubmitted is what records the tag. Required by ADR 0029's composer
/// gate: without a tag the submit answers with the warning snack-bar
/// and never reaches the engine, so any composer test that wants a
/// create sent must tag first. The field is found by its autofocus
/// (the composer's only autofocus TextField), not by its hint, so the
/// helper survives a copy edit - but it does expect the en labels, as
/// every caller here runs under the harness's default locale.
Future<void> composerAddTag(WidgetTester tester, String tag) async {
  await tester.ensureVisible(find.text('Add tags'));
  await tester.pump();
  await tester.tap(find.text('Add tags'));
  await tester.pump();
  await tester.enterText(
    find.byWidgetPredicate((Widget w) => w is TextField && w.autofocus == true),
    tag,
  );
  await tester.pump();
  // The "Add #tag" row the composer offers for a free-text tag (the
  // human's own path; the keyboard action would need the field's
  // textInputAction, which the composer leaves to the platform).
  await tester.ensureVisible(find.text('Add #$tag'));
  await tester.pump();
  await tester.tap(find.text('Add #$tag'));
  await tester.pump();
}
