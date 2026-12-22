import 'dart:io';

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
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

/// The Settings → Diagnostics screen (user-testing ticket 07): buffer
/// contents rendered newest-first, the copy affordance, the report
/// affordance, and the Settings row that reaches it.
DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  final String? Function() realPlatformLanguageCode = platformLanguageCode;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
    DiagnosticsStore.instance.reset();
    // The screen renders the share switch off this singleton. Reset plus an
    // endpointless test build restores that state; start() mints the install
    // id the survey section embeds.
    await TelemetryService.instance.reset();
    await TelemetryService.instance.start();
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
        'rendezvous.participation': <String, Object?>{'peers': <Object?>[]},
      },
    );
    await tester.pump();

    expect(find.text('Diagnostics'), findsOneWidget);
    // The intro was rewritten for ticket 08: it now says the buffer carries
    // no content AND that sharing is the user's call. Assert the first half.
    expect(find.textContaining('carries no post text'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('Nothing has failed in this session yet.'),
      250,
      scrollable: find.byType(Scrollable).first,
    );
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

  testWidgets('sharing is off without a collector and names what it includes', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();

    // A build with no collector has nothing to send to, so it starts OFF.
    // The same screen spells out what enabling sharing would include.
    expect(find.text('Share diagnostics with the developers'), findsOneWidget);
    expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
    expect(TelemetryService.instance.shareEnabled, isFalse);
    expect(
      find.text(
        'Off - no telemetry is sent or queued. The local diagnostics below '
        'stay on this device.',
      ),
      findsOneWidget,
    );
    expect(find.text('What sharing includes'), findsOneWidget);
    // The random pseudonym, the named-cohort boundary, and the fields that
    // remain excluded (searches, DM text, and private keys).
    expect(
      find.textContaining('random per-install identifier'),
      findsOneWidget,
    );
    expect(find.textContaining('named first-cohort view'), findsOneWidget);
    expect(
      find.textContaining(
        'post, comment, repost, and calendar-event text and IDs',
      ),
      findsOneWidget,
    );
    expect(
      find.textContaining('Never: searches, DM text, or private keys'),
      findsOneWidget,
    );
  });

  testWidgets(
    'opting in says the batching cadence in the same words the test checks',
    (WidgetTester tester) async {
      await pumpLocalizedApp(tester, const DiagnosticsScreen());
      await tester.pump();

      await tester.tap(find.byType(Switch));
      await tester.pump();
      await tester.pump();

      // The ON state is legible too: the cadence line, and the consent
      // persisted - the participant does not re-decide every launch.
      expect(
        find.text('On - entries go out in batches about once a minute.'),
        findsOneWidget,
      );
      expect(TelemetryService.instance.shareEnabled, isTrue);
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getBool('telemetry_share_enabled'), isTrue);
    },
  );

  testWidgets('collector outage shows durable pending events and retry time', (
    WidgetTester tester,
  ) async {
    final telemetry = TelemetryService.instance;
    TelemetryService.endpointOverride = 'http://collector.test/ingest';
    TelemetryService.retryJitter = false;
    TelemetryService.clock = () => DateTime.utc(2026, 12, 21, 12);
    telemetry.client = MockClient(
      (_) async => http.Response('unavailable', 503),
    );
    final Directory dir = (await tester.runAsync(
      () => Directory.systemTemp.createTemp('diagnostics-outage'),
    ))!;
    TelemetryService.testPendingPath = '${dir.path}/pending.ndjson';
    addTearDown(() {
      telemetry.client = null;
      TelemetryService.endpointOverride = null;
      TelemetryService.testPendingPath = null;
      TelemetryService.retryJitter = true;
      TelemetryService.clock = DateTime.now;
      dir.delete(recursive: true);
    });
    await tester.runAsync(() async {
      await telemetry.setShareEnabled(true);
      telemetry.recordNav('feed');
      await telemetry.flushNow();
    });

    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': <String, Object?>{'reading': <String, Object?>{}},
      },
    );
    await tester.pump();

    expect(find.textContaining('Collector unavailable'), findsOneWidget);
    expect(find.textContaining('next retry'), findsOneWidget);
    expect(find.textContaining('stored on this device'), findsWidgets);
  });

  testWidgets(
    'the survey link renders only with a collector and carries the install id',
    (WidgetTester tester) async {
      // No TELEMETRY_URL in this build: no survey link, no dead affordance.
      TelemetryService.endpointOverride = null;
      await pumpLocalizedApp(
        tester,
        const DiagnosticsScreen(),
        responses: <String, Map<String, Object?>>{
          'net.state': <String, Object?>{'reading': <String, Object?>{}},
        },
      );
      await tester.pump();
      expect(find.text('Help the study'), findsNothing);
      expect(find.text('Open the survey'), findsNothing);

      // With a collector configured, the section appears (below the fold
      // on this surface, like the Network card it sits above, so the drag
      // is the assertion's premise, not an optional settle) and the button
      // opens the install-scoped survey URL.
      TelemetryService.endpointOverride = 'https://collector.test:8765/ingest';
      // A fresh tree: pumpLocalizedApp on top of the phase-one tree would
      // rebuild the SAME ListView with its old scroll state, and the lazy
      // viewport then keeps the new children unrendered.
      await tester.pumpWidget(const SizedBox.shrink());
      await pumpLocalizedApp(
        tester,
        const DiagnosticsScreen(),
        responses: <String, Map<String, Object?>>{
          'net.state': <String, Object?>{'reading': <String, Object?>{}},
        },
      );
      await tester.pump();
      final Finder surveyButton = find.text('Open the survey');
      await tester.dragUntilVisible(
        surveyButton,
        find.byType(ListView).first,
        const Offset(0, -250),
      );
      await tester.pump();
      expect(find.text('Help the study'), findsOneWidget);
      expect(surveyButton, findsOneWidget);

      // url_launcher's platform invocation rides its own channel, not
      // SystemChannels.platform; a successful mock answer (true) is what
      // the real plugin returns on a launched URL.
      final List<MethodCall> launcherCalls = <MethodCall>[];
      const MethodChannel launcherChannel = MethodChannel(
        'plugins.flutter.io/url_launcher',
      );
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        launcherChannel,
        (MethodCall call) async {
          launcherCalls.add(call);
          return true;
        },
      );
      addTearDown(
        () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
          launcherChannel,
          null,
        ),
      );
      await tester.tap(surveyButton);
      await tester.pump();
      expect(launcherCalls, hasLength(1));
      final String url = launcherCalls.single.arguments['url']! as String;
      final Uri parsed = Uri.parse(url);
      expect(parsed.scheme, 'https');
      expect(parsed.host, 'collector.test');
      expect(parsed.path, '/survey');
      expect(
        parsed.queryParameters['installId'],
        TelemetryService.instance.installId,
      );
      // Leave the suite where the other tests expect it: no collector URL,
      // and the consent this test never touched stays wherever the setUp put
      // it.
      TelemetryService.endpointOverride = null;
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
      await tester.scrollUntilVisible(find.text('Copy diagnostics'), 200);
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
