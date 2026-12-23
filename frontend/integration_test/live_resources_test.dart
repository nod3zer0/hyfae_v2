import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/data_saver_screen.dart';
import 'package:frontend/modules/settings/relay_capacity_section.dart';
import 'package:frontend/modules/settings/resource_management_screen.dart';
import 'package:frontend/modules/settings/usage_chart.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/theme/app_theme.dart';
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
  final watch = Stopwatch()..start();
  while (watch.elapsed < timeout) {
    if (condition()) return;
    await tester.pump(const Duration(milliseconds: 200));
  }
  throw TimeoutException('rendered condition did not arrive', timeout);
}

Future<void> _capture(WidgetTester tester) async {
  expect(tester.takeException(), isNull);
  await tester.pump();
  final boundary = tester.renderObject<RenderRepaintBoundary>(
    find.byKey(_shotRootKey),
  );
  final image = await boundary.toImage(pixelRatio: 2);
  final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
  final dir = Directory('.screenshots');
  if (!dir.existsSync()) dir.createSync(recursive: true);
  File(
    '${dir.path}/live_resources.png',
  ).writeAsBytesSync(bytes!.buffer.asUint8List(), flush: true);
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets(
    'usage history and relay capacity work over a real relay',
    (tester) async {
      final configured = _configuredRelay;
      if (configured == null || configured.isEmpty) {
        throw StateError('HYFAE_LIVE_RELAY is required for this test');
      }
      final relay = configured == '1' || configured == 'default'
          ? 'wss://nrl.ceskar.xyz'
          : configured;
      tester.view.physicalSize = const Size(1200, 1000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': 'en',
      });

      final engine = await createEngine(
        account: const BootRequest(
          createAccount: true,
          passphrase: 'hyfae-live-resources-only',
          disableBootstrapRelays: true,
        ),
      );
      addTearDown(engine.shutdown);
      Future<Map<String, Object?>> reading() => engine.query(
        module: BackendEndpoints.netModule,
        operation: BackendEndpoints.netDataSaverGet,
      );
      Future<void> setCapacity(int value) async {
        final current = await reading();
        final policy = Map<String, Object?>.from(current['policy']! as Map);
        policy['RelayCapacity'] = value;
        await engine.command(
          module: BackendEndpoints.netModule,
          operation: BackendEndpoints.netDataSaverSet,
          payload: {'Policy': policy},
          timeout: const Duration(seconds: 20),
        );
      }

      await engine.command(
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relayAdd,
        payload: {'url': relay, 'isCustom': true},
        timeout: const Duration(seconds: 20),
      );
      await Future<void>.delayed(const Duration(seconds: 5));
      final before = await reading();
      expect((before['hourly']! as List).length, 24);
      final beforeBytes = (before['usedBytes']! as num).toInt();

      await setCapacity(4);
      final limited = await reading();
      expect((limited['policy']! as Map)['RelayCapacity'], 4);
      expect((limited['relayCapacity']! as Map)['configuredLimit'], 4);
      expect((limited['relayCapacity']! as Map)['limit'], 4);

      final runId = DateTime.now().microsecondsSinceEpoch.toString();
      final created = await engine.request(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postCreate,
        payload: {
          'content': 'Hyfae resource usage live QA $runId',
          'tags': ['hyfae-e2e-resources-$runId'],
        },
        timeout: const Duration(seconds: 30),
      );
      expect(
        created.payload['published'],
        isTrue,
        reason: '${created.payload}',
      );
      final after = await reading();
      expect(
        (after['usedBytes']! as num).toInt(),
        greaterThan(beforeBytes),
        reason: 'a successful relay publish must increase the usage meter',
      );
      expect((after['hourly']! as List).length, 24);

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
              child: const ResourceManagementScreen(),
            ),
          ),
        ),
      );
      await _until(tester, () => find.byType(UsageChart).evaluate().isNotEmpty);
      await _capture(tester);

      await tester.drag(
        find.descendant(
          of: find.byType(DataSaverScreen),
          matching: find.byType(ListView),
        ),
        const Offset(0, -700),
      );
      await tester.pump();
      expect(find.byType(RelayCapacitySection), findsOneWidget);
      await tester.tap(find.byType(DropdownButtonFormField<int>));
      await tester.pump();
      await tester.tap(find.text('16').last);
      await tester.pump(const Duration(milliseconds: 500));
      expect(
        (await reading())['policy']! as Map,
        containsPair('RelayCapacity', 16),
      );

      await setCapacity(0);
      final automatic = await reading();
      expect((automatic['policy']! as Map)['RelayCapacity'], 0);
      expect(
        (automatic['relayCapacity']! as Map)['configuredLimit'],
        greaterThan(0),
      );
      expect((automatic['relayCapacity']! as Map)['limit'], greaterThan(0));
    },
    timeout: const Timeout(Duration(minutes: 3)),
    skip: _configuredRelay?.isEmpty ?? true,
  );
}
