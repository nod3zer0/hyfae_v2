// User-testing ticket 01: a nonzero `hy_init` must land on a screen, not on a
// closed window. The engine half of that (InitEngine returns an error instead
// of calling log.Fatalf) is pinned in cmd/hyfae_ffi/engine_test.go; this is
// the Dart half - the failure carries a stage, the stage picks the sentence,
// and the one action the screen offers is the one that really re-boots.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/app.dart';
import 'package:frontend/src/app/engine_init_failed_screen.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

Future<void> _pump(WidgetTester tester, Widget screen) =>
    pumpLocalizedApp(tester, screen, appTheme: true);

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  testWidgets('the store stage says what to change, in the app theme', (
    WidgetTester tester,
  ) async {
    await _pump(
      tester,
      EngineInitFailedScreen(
        failure: const EngineInitException(
          stage: 'store',
          message: 'hyfae: store: unable to open database file',
        ),
        onRetry: () async {},
      ),
    );

    expect(find.text(l10n.engineFailedTitle), findsOneWidget);
    expect(find.text(l10n.engineFailedStore), findsOneWidget);
    // The other stages' sentences must not leak in: the screen's whole value
    // is naming the ONE thing that failed.
    expect(find.text(l10n.engineFailedIdentity), findsNothing);
    expect(find.text(l10n.engineFailedEngine), findsNothing);
    expect(find.text(l10n.engineFailedUnknown), findsNothing);
    // The engine's own line, verbatim, is what a report needs.
    expect(
      find.text('hyfae: store: unable to open database file'),
      findsOneWidget,
    );
  });

  testWidgets('an engine that named no stage says so instead of guessing', (
    WidgetTester tester,
  ) async {
    await _pump(
      tester,
      EngineInitFailedScreen(
        failure: const EngineInitException(stage: '', message: ''),
        onRetry: () async {},
      ),
    );

    expect(find.text(l10n.engineFailedUnknown), findsOneWidget);
    expect(find.text(l10n.engineFailedStore), findsNothing);
    // Nothing to show in the details box, so no empty box pretending there is.
    expect(find.text(l10n.engineFailedDetails), findsNothing);
  });

  testWidgets(
    'Try again fires once, and renames plus disables while retrying',
    (WidgetTester tester) async {
      int calls = 0;
      await _pump(
        tester,
        EngineInitFailedScreen(
          failure: const EngineInitException(
            stage: 'engine',
            message: 'wiring',
          ),
          onRetry: () async {
            calls++;
          },
        ),
      );

      await tester.tap(find.text(l10n.engineFailedRetry));
      await tester.pump();
      expect(calls, 1);

      // The in-flight state: the button is disabled rather than no-op, and the
      // label carries the state (design doctrine, non-negotiable 3).
      await _pump(
        tester,
        EngineInitFailedScreen(
          failure: const EngineInitException(
            stage: 'engine',
            message: 'wiring',
          ),
          onRetry: () async {},
          retrying: true,
        ),
      );
      expect(find.text(l10n.engineFailedRetrying), findsOneWidget);
      expect(find.text(l10n.engineFailedRetry), findsNothing);
      final FilledButton button = tester.widget<FilledButton>(
        find.byType(FilledButton),
      );
      expect(button.onPressed, isNull);
    },
  );

  testWidgets('Copy details puts the engine line on the clipboard verbatim', (
    WidgetTester tester,
  ) async {
    const String raw = 'hyfae: store: disk I/O: /opfs/hyfae_v3.db';
    await _pump(
      tester,
      EngineInitFailedScreen(
        failure: const EngineInitException(stage: 'store', message: raw),
        onRetry: () async {},
      ),
    );

    // The clipboard is a platform channel, and the test binding installs no
    // handler for it: `Clipboard.getData` on the far side of that is the same
    // 10-minute silent hang this suite has already been bitten by twice, so
    // the assertion reads the CALL the widget made instead of asking the
    // (absent) platform what it stored.
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await tester.tap(find.text(l10n.engineFailedCopy));
    await tester.pump();

    final MethodCall write = platformCalls.singleWhere(
      (MethodCall call) => call.method == 'Clipboard.setData',
    );
    // Verbatim, not translated and not paraphrased: the sentence a user reads
    // and the string a Go error contains are two different jobs, and a
    // translated diagnostic matches nothing in the backend.
    expect((write.arguments! as Map<String, Object?>)['text'], raw);
  });

  testWidgets(
    'a boot failure blocks the app instead of a banner over a shell',
    (WidgetTester tester) async {
      // The distinction bootstrap.dart draws: an engine that could not LOAD
      // gets the mock plus its banner; an engine that loaded and refused to
      // BOOT gets a screen and NO banner, because the banner's sentence
      // ("native library failed to load") is a different, wrong story.
      int whoamiRequests = 0;
      final MockHyfaeEngine engine = MockHyfaeEngine(
        onSend: (request) {
          if (request.module == 'identity' && request.operation == 'whoami') {
            whoamiRequests++;
          }
        },
      );
      await engine.initialize();
      addTearDown(engine.shutdown);

      await tester.pumpWidget(
        HyfaeApp(
          engine: engine,
          usingMockEngine: true,
          initFailure: const EngineInitException(
            stage: 'store',
            message: 'boom',
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text(l10n.engineFailedTitle), findsOneWidget);
      expect(
        whoamiRequests,
        0,
        reason: 'a failed real engine must never serve mock identity traffic',
      );
      expect(find.text(l10n.mockEngineBanner), findsNothing);
      expect(find.byIcon(Icons.dynamic_feed_outlined), findsNothing);
    },
  );

  test('the failure payload is parsed tolerously', () {
    // The real payload.
    expect(
      EngineInitException.fromJson('{"stage":"store","message":"boom"}'),
      isA<EngineInitException>()
          .having((EngineInitException e) => e.stage, 'stage', 'store')
          .having((EngineInitException e) => e.message, 'message', 'boom'),
    );
    // A successful boot's payload, and no payload at all (a library too old
    // to export the symbol): both mean "no message", and neither may throw
    // from the code path that reports a failure.
    for (final String? empty in <String?>[null, '', '{}']) {
      final EngineInitException e = EngineInitException.fromJson(empty);
      expect(e.stage, isEmpty);
      expect(e.message, isEmpty);
    }
    // A bare string rather than JSON (a future or older transport): shown as
    // the message rather than dropped.
    expect(
      EngineInitException.fromJson('could not open database').message,
      'could not open database',
    );
  });
}
