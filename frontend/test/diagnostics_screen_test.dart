import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/diagnostics_screen.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

/// The Settings → Diagnostics screen (user-testing ticket 07): buffer
/// contents rendered newest-first, the copy affordance, the report
/// affordance, and the Settings row that reaches it.
DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  final String? Function() realPlatformLanguageCode = platformLanguageCode;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
    DiagnosticsStore.instance.reset();
    // The screen renders the share switch off this singleton (ticket 08);
    // reset keeps "on by default" true for each test in file order.
    await TelemetryService.instance.reset();
  });

  tearDown(() => platformLanguageCode = realPlatformLanguageCode);

  testWidgets('an empty buffer reads as good news', (
    WidgetTester tester,
  ) async {
    // Since ticket 08's Network panel, the screen asks net.state on open; an
    // unstubbed op acks with no data and the buffer would record that as an
    // entry, so every test about the buffer now answers the op first.
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': <String, Object?>{'reading': <String, Object?>{}},
      },
    );
    await tester.pump();

    expect(find.text('Diagnostics'), findsOneWidget);
    // The intro was rewritten for ticket 08: it now says the buffer carries
    // no content AND that sharing is the user's call. Assert the first half.
    expect(find.textContaining('carries no post text'), findsOneWidget);
    expect(
      find.text('Nothing has failed in this session yet.'),
      findsOneWidget,
    );
    expect(find.text('Copy diagnostics'), findsOneWidget);
    expect(find.text('Report a problem'), findsOneWidget);
  });

  testWidgets('entries render newest-first with kind, op and message', (
    WidgetTester tester,
  ) async {
    store.recordBootError(stage: 'identity', message: 'no key on this device');
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
      latencyMs: 412,
    );
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': <String, Object?>{'reading': <String, Object?>{}},
      },
    );
    await tester.pump();

    // Since ticket 08's network copy button the actions row wraps twice on
    // this 800x600 surface, so the older tile sits under the fold: the
    // ListView is lazy, and the scroll IS the assertion's premise (once
    // built, keep-alive children stay findable for the y compare below).
    await tester.dragUntilVisible(
      find.text('Startup failed'),
      find.byType(ListView).first,
      const Offset(0, -250),
    );
    await tester.pump();

    // Kind labels from l10n, the op pair, the message, the round trip.
    expect(find.text('The engine answered with an error'), findsOneWidget);
    expect(find.text('Startup failed'), findsOneWidget);
    expect(find.text('post.sync'), findsOneWidget);
    expect(find.text('relay unreachable'), findsOneWidget);
    expect(find.text('412 ms'), findsOneWidget);

    // Newest first: the opError (recorded after bootError) sits higher.
    final double opErrorTop = tester
        .getTopLeft(find.text('The engine answered with an error'))
        .dy;
    final double bootTop = tester.getTopLeft(find.text('Startup failed')).dy;
    expect(opErrorTop, lessThan(bootTop));
  });

  testWidgets('copy puts the JSON bundle on the clipboard', (
    WidgetTester tester,
  ) async {
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
    );
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();
    await tester.tap(find.text('Copy diagnostics'));
    await tester.pump();
    await tester.pump();

    final Iterable<MethodCall> copies = platformCalls.where(
      (MethodCall c) => c.method == 'Clipboard.setData',
    );
    expect(copies.length, 1);
    final String copied =
        (copies.single.arguments as Map<Object?, Object?>)['text']! as String;
    expect(copied, contains('"app": "hyfae"'));
    expect(copied, contains('relay unreachable'));
    expect(find.textContaining('paste them into your report'), findsOneWidget);
  });

  testWidgets('report copies the bundle even with no mail client around', (
    WidgetTester tester,
  ) async {
    store.recordOpTimeout(
      module: 'wiki',
      operation: 'getPage',
      message: 'silent engine',
    );
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();
    await tester.tap(find.text('Report a problem'));
    await tester.pump();
    await tester.pump();

    // The url_launcher call throws MissingPluginException in tests (no
    // mail client) - the widget swallows it, because the clipboard, which
    // is the payload, already happened.
    expect(
      platformCalls.any((MethodCall c) => c.method == 'Clipboard.setData'),
      isTrue,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('the Settings About row pushes the diagnostics screen', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(tester, const SettingsScreen());
    await tester.pump();

    final Finder row = find.text('Diagnostics');
    await tester.dragUntilVisible(
      row,
      find.byType(ListView).first,
      const Offset(0, -200),
    );
    await tester.pumpAndSettle(const Duration(milliseconds: 50));
    await tester.tap(row);
    await tester.pump();
    await tester.pump();

    expect(find.byType(DiagnosticsScreen), findsOneWidget);
    // Not asserting the empty state here: the settings screen's own boot
    // queries run against the unstubbed mock and land in the buffer as
    // opNoData entries first - which is the ticket's point, but which of
    // the two states shows depends on nothing this test is about.
  });

  testWidgets(
    'the share switch ships on and the screen names what sharing includes',
    (WidgetTester tester) async {
      await pumpLocalizedApp(tester, const DiagnosticsScreen());
      await tester.pump();

      // Opt-out by design (owner's call for the closed test): a fresh install
      // reads as ON, and the same screen that offers it spells out the list.
      expect(
        find.text('Share diagnostics with the developers'),
        findsOneWidget,
      );
      expect(tester.widget<Switch>(find.byType(Switch)).value, isTrue);
      expect(TelemetryService.instance.shareEnabled, isTrue);
      expect(
        find.text('On - entries go out in batches about once a minute.'),
        findsOneWidget,
      );
      expect(find.text('What sharing includes'), findsOneWidget);
      // The two claims a privacy reader came for, in the tester's own language.
      expect(find.textContaining('not your account key'), findsOneWidget);
      expect(find.textContaining('Never: post text'), findsOneWidget);
    },
  );

  testWidgets(
    'flipping the switch off says so in the same words the test checks',
    (WidgetTester tester) async {
      await pumpLocalizedApp(tester, const DiagnosticsScreen());
      await tester.pump();

      await tester.tap(find.byType(Switch));
      await tester.pump();
      await tester.pump();

      // The ticket's promise is that the OFF state is legible, not silent:
      // the caption states both halves - nothing goes out, nothing is held.
      expect(
        find.text(
          'Off - nothing more is sent, and anything held back to send is '
          'discarded.',
        ),
        findsOneWidget,
      );
      expect(TelemetryService.instance.shareEnabled, isFalse);
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getBool('telemetry_share_enabled'), isFalse);
    },
  );

  testWidgets('verbose lines render under their own header, under a warning', (
    WidgetTester tester,
  ) async {
    // relays-as-trackers ticket 08: the verbose buffer is on screen (that is
    // where a developer reads it) and the standing line says what it may hold.
    final MockHyfaeEngine engine = MockHyfaeEngine();
    addTearDown(engine.shutdown);
    store.attachEngine(engine);
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
    );
    engine.emit(
      const EngineEvent(
        type: 'verboseLog',
        module: 'post',
        operation: 'log',
        payload: <String, Object?>{
          'level': 'info',
          'message': 'ingest accepted',
          'attrs': <String, Object?>{'body': 'PRIVATE CONTENT'},
        },
      ),
    );

    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();
    expect(find.textContaining('Verbose logging is on'), findsOneWidget);

    // The list builds lazily, so the section has to be scrolled to before it
    // exists - and "you have to scroll to reach the verbose lines, the warning
    // is not down there with them" is itself the layout the screen argues for.
    await tester.dragUntilVisible(
      find.text('Verbose engine lines (newest 1)'),
      find.byType(ListView).first,
      const Offset(0, -200),
    );
    await tester.pump();
    expect(find.text('Verbose engine lines (newest 1)'), findsOneWidget);
    expect(find.text('ingest accepted'), findsOneWidget);
    expect(find.text('body: PRIVATE CONTENT'), findsOneWidget);
    // The failure list stays the failure list: the verbose line did not push
    // into it or replace it.
    expect(find.text('relay unreachable'), findsOneWidget);
    expect(find.text('The engine answered with an error'), findsOneWidget);
  });

  testWidgets(
    'the copy button carries the vetted entry and not the verbose one',
    (WidgetTester tester) async {
      final MockHyfaeEngine engine = MockHyfaeEngine();
      addTearDown(engine.shutdown);
      store.attachEngine(engine);
      store.recordOpError(
        module: 'post',
        operation: 'sync',
        message: 'relay unreachable',
      );
      engine.emit(
        const EngineEvent(
          type: 'verboseLog',
          module: 'post',
          operation: 'log',
          payload: <String, Object?>{
            'level': 'info',
            'message': 'ingest accepted',
            'attrs': <String, Object?>{'body': 'PRIVATE CONTENT'},
          },
        ),
      );

      final List<MethodCall> platformCalls = <MethodCall>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        (MethodCall call) async {
          platformCalls.add(call);
          return null;
        },
      );

      await pumpLocalizedApp(tester, const DiagnosticsScreen());
      await tester.pump();
      await tester.tap(find.text('Copy diagnostics'));
      await tester.pump();
      await tester.pump();

      final String copied =
          (platformCalls
                      .firstWhere(
                        (MethodCall c) => c.method == 'Clipboard.setData',
                      )
                      .arguments
                  as Map<Object?, Object?>)['text']!
              as String;
      expect(copied, contains('relay unreachable'));
      // The line the reader can see on this screen is absent from what the
      // screen hands to the clipboard - the warning's promise, measured.
      expect(copied, isNot(contains('PRIVATE CONTENT')));
      expect(copied, isNot(contains('ingest accepted')));
    },
  );

  testWidgets('no verbose warning in a normal session', (
    WidgetTester tester,
  ) async {
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
    );
    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();

    expect(find.textContaining('Verbose logging is on'), findsNothing);
    expect(find.textContaining('Verbose engine lines'), findsNothing);
  });

  testWidgets('the Czech build speaks Czech on this screen', (
    WidgetTester tester,
  ) async {
    platformLanguageCode = () => 'cs';
    store.recordBootError(stage: 'identity', message: 'no key');
    // The relays-as-trackers ticket 08 verbose line goes through the same
    // engine stream the English tests use, so the Czech strings for it get
    // measured here rather than assumed: new copy that only exists in English
    // is the failure this test already exists to catch.
    final MockHyfaeEngine engine = MockHyfaeEngine();
    addTearDown(engine.shutdown);
    store.attachEngine(engine);
    engine.emit(
      const EngineEvent(
        type: 'verboseLog',
        module: 'post',
        operation: 'log',
        payload: <String, Object?>{'level': 'info', 'message': 'přijato'},
      ),
    );
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': <String, Object?>{'reading': <String, Object?>{}},
      },
    );
    await tester.pump();

    expect(find.text('Diagnostika'), findsOneWidget);
    // Assert the chrome before scrolling: the ListView is lazy without
    // keep-alive, so once the entry tile is dragged into existence the top
    // buttons are gone from the tree again.
    expect(find.text('Zkopírovat diagnostiku'), findsOneWidget);
    // Ticket 08's additions are localized too - the switch must not be the
    // English island on a Czech screen.
    expect(find.text('Sdílet diagnostiku s vývojáři'), findsOneWidget);
    expect(find.text('Co sdílení obsahuje'), findsOneWidget);
    expect(find.textContaining('Podrobné logování je zapnuté'), findsOneWidget);
    // The boot entry sits under the fold since the network copy button got
    // added to the actions row, so scroll it into existence before reading.
    await tester.dragUntilVisible(
      find.text('Spuštění selhalo'),
      find.byType(ListView).first,
      const Offset(0, -250),
    );
    await tester.pump();
    expect(find.text('Spuštění selhalo'), findsOneWidget);
    await tester.dragUntilVisible(
      find.text('Podrobné řádky enginu (posledních 1)'),
      find.byType(ListView).first,
      const Offset(0, -200),
    );
    await tester.pump();
    expect(find.text('Podrobné řádky enginu (posledních 1)'), findsOneWidget);
    expect(find.text('přijato'), findsOneWidget);
  });
}
