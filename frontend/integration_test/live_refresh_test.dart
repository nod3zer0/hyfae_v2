import 'dart:async';
import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/events/events_screen.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/theme/app_theme.dart';
import 'package:frontend/shared/widgets/data_refresh_button.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/engine_factory_io.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:integration_test/integration_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

final String? _configuredRelay = Platform.environment['HYFAE_LIVE_RELAY'];
final GlobalKey _shotRootKey = GlobalKey();

Future<void> _until(
  WidgetTester tester,
  bool Function() condition, {
  Duration timeout = const Duration(seconds: 45),
}) async {
  final Stopwatch watch = Stopwatch()..start();
  while (watch.elapsed < timeout) {
    if (condition()) return;
    await tester.pump(const Duration(milliseconds: 200));
  }
  throw TimeoutException('rendered condition did not arrive', timeout);
}

Future<void> _capture(WidgetTester tester) async {
  expect(tester.takeException(), isNull);
  await tester.pump();
  final RenderRepaintBoundary boundary = tester
      .renderObject<RenderRepaintBoundary>(find.byKey(_shotRootKey));
  final ui.Image image = await boundary.toImage(pixelRatio: 2);
  final ByteData? bytes = await image.toByteData(
    format: ui.ImageByteFormat.png,
  );
  final Directory dir = Directory('.screenshots');
  if (!dir.existsSync()) dir.createSync(recursive: true);
  File(
    '${dir.path}/live_refresh.png',
  ).writeAsBytesSync(bytes!.buffer.asUint8List(), flush: true);
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets(
    'cached navigation and both refresh controls work over a real relay',
    (tester) async {
      final configured = _configuredRelay;
      if (configured == null || configured.isEmpty) {
        throw StateError('HYFAE_LIVE_RELAY is required for this test');
      }
      final relay = configured == '1' || configured == 'default'
          ? 'wss://nrl.ceskar.xyz'
          : configured;
      tester.view.physicalSize = const Size(1200, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      SharedPreferences.setMockInitialValues(<String, Object>{});

      final HyfaeEngine engine = await createEngine(
        account: const BootRequest(
          createAccount: true,
          passphrase: 'hyfae-live-refresh-only',
          disableBootstrapRelays: true,
        ),
      );
      addTearDown(engine.shutdown);
      final feedResults = <EngineEvent>[];
      final sub = engine.events.listen((event) {
        if (event.type == 'result' &&
            event.module == BackendEndpoints.postModule &&
            event.operation == BackendEndpoints.postFeedGet) {
          feedResults.add(event);
        }
      });
      addTearDown(sub.cancel);

      await engine.command(
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relayAdd,
        payload: {'url': relay, 'isCustom': true},
        timeout: const Duration(seconds: 20),
      );
      await Future<void>.delayed(const Duration(seconds: 5));

      final runId = DateTime.now().microsecondsSinceEpoch.toString();
      final tag = 'hyfae-e2e-refresh-$runId';
      final content = 'Hyfae cache and refresh live QA $runId';
      final created = await engine.request(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postCreate,
        payload: {
          'content': content,
          'tags': [tag],
        },
        timeout: const Duration(seconds: 30),
      );
      expect(
        created.payload['published'],
        isTrue,
        reason:
            'the test post must be accepted by the real relay: '
            '${created.payload}',
      );
      final local = await engine.query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postFeedGet,
        payload: {'tag': tag, 'limit': 10},
      );
      final localPosts = (local['posts'] as List? ?? const []).whereType<Map>();
      expect(
        localPosts.any(
          (post) => ((post['note'] as Map?)?['Content'] ?? '') == content,
        ),
        isTrue,
        reason: 'the published post is in the engine store before first paint',
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [engineProvider.overrideWithValue(engine)],
          child: MaterialApp(
            theme: AppTheme.darkTheme,
            darkTheme: AppTheme.darkTheme,
            themeMode: ThemeMode.dark,
            supportedLocales: AppLocalizations.supportedLocales,
            localizationsDelegates: const [
              AppLocalizations.delegate,
              ...GlobalMaterialLocalizations.delegates,
            ],
            home: RepaintBoundary(
              key: _shotRootKey,
              child: FeedScreen(initialTag: tag),
            ),
          ),
        ),
      );
      await _until(tester, () => find.text(content).evaluate().isNotEmpty);

      final feedContext = tester.element(find.byType(FeedScreen));
      Navigator.of(feedContext).pushAndRemoveUntil(
        MaterialPageRoute<void>(builder: (_) => const EventsScreen()),
        (_) => false,
      );
      await _until(
        tester,
        () => find.byType(EventsScreen).evaluate().isNotEmpty,
      );
      final eventsContext = tester.element(find.byType(EventsScreen));
      Navigator.of(eventsContext).pushReplacement(
        PageRouteBuilder<void>(
          transitionDuration: Duration.zero,
          pageBuilder: (_, _, _) => RepaintBoundary(
            key: _shotRootKey,
            child: FeedScreen(initialTag: tag),
          ),
        ),
      );
      await tester.pump();
      expect(
        find.text(content),
        findsOneWidget,
        reason:
            'a newly created route renders the session snapshot immediately',
      );

      final beforeButton = feedResults.length;
      await tester.tap(find.byType(DataRefreshButton));
      await tester.pump();
      expect(find.text(content), findsOneWidget);
      await _until(tester, () => feedResults.length > beforeButton);
      expect(find.text(content), findsOneWidget);

      final beforePull = feedResults.length;
      await tester.drag(find.byType(CustomScrollView), const Offset(0, 320));
      await tester.pump();
      expect(find.text(content), findsOneWidget);
      await _until(tester, () => feedResults.length > beforePull);
      expect(find.text(content), findsOneWidget);
      await _capture(tester);
    },
    timeout: const Timeout(Duration(minutes: 3)),
    skip: _configuredRelay?.isEmpty ?? true,
  );
}
