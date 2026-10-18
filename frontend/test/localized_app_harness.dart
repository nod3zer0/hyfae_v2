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
/// Takes no extra `ProviderScope` overrides on purpose: `Override` is only
/// exported from `package:riverpod/misc.dart`, and riverpod is a transitive
/// dependency here — naming its type would need a direct dep and a
/// `depend_on_referenced_packages` waiver for nobody's current use. A future
/// caller with a real need can widen this then.
Future<MockHyfaeEngine> pumpLocalizedApp(
  WidgetTester tester,
  Widget home, {
  Map<String, Map<String, Object?>>? responses,
  Map<String, Map<String, Object?>>? failures,
  void Function(EngineRequest request)? onSend,
  Widget Function(Widget app)? outerWrap,
  bool appTheme = false,
}) async {
  final MockHyfaeEngine engine = MockHyfaeEngine(
    responses: responses,
    failures: failures,
    onSend: onSend,
  );
  await engine.initialize();
  addTearDown(engine.shutdown);
  Widget app = ProviderScope(
    overrides: [engineProvider.overrideWithValue(engine)],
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
  return engine;
}
