import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/l10n/generated/app_localizations.dart' as l10n;
import 'package:frontend/modules/settings/data_saver_screen.dart';
import 'package:frontend/modules/settings/relay_capacity_section.dart';
import 'package:frontend/modules/settings/usage_chart.dart';
import 'package:frontend/shared/providers/data_saver_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/shared/engine_provider.dart';

class _FakeEngine implements HyfaeEngine {
  _FakeEngine();

  ResourcePolicy? saved;
  DeviceCondition? pushedCondition;
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  Map<String, Object?> _answer(EngineRequest request) {
    if (request.module == BackendEndpoints.netModule &&
        request.operation == BackendEndpoints.netDataSaverGet) {
      return _readingJson(saved);
    }
    if (request.module == BackendEndpoints.netModule &&
        request.operation == BackendEndpoints.netDataSaverSet) {
      final policyJson =
          (request.payload['Policy'] as Map?)?.cast<String, Object?>() ??
          const {};
      saved = ResourcePolicy.fromJson(policyJson);
      return _readingJson(saved);
    }
    if (request.module == BackendEndpoints.netModule &&
        request.operation == BackendEndpoints.netHostState) {
      pushedCondition = DeviceCondition(
        metered: request.payload['Metered'] as bool? ?? false,
        charging: request.payload['Charging'] as bool? ?? false,
        batteryPct: (request.payload['BatteryPct'] as num?)?.toInt() ?? -1,
      );
      return <String, Object?>{'Posture': 1};
    }
    return const <String, Object?>{};
  }

  Map<String, Object?> _readingJson(ResourcePolicy? policy) {
    final configured = policy?.relayCapacity ?? 0;
    final limit = configured > 0 ? configured : 8;
    final lastHour = DateTime.utc(2026, 12, 4, 12);
    return <String, Object?>{
      'policy': (policy ?? const ResourcePolicy()).toJson(),
      'condition': <String, Object?>{
        'Metered': false,
        'Charging': true,
        'BatteryPct': 90,
      },
      'posture': 0,
      'usedBytes': 1048576,
      'dayStart': '2026-12-04T00:00:00Z',
      'hourly': <Object?>[
        for (var i = 0; i < 24; i++)
          <String, Object?>{
            'start': lastHour
                .subtract(Duration(hours: 23 - i))
                .toIso8601String(),
            'bytes': i == 23 ? 1048576 : 0,
          },
      ],
      'relayCapacity': <String, Object?>{
        'active': 2,
        'limit': limit,
        'configuredLimit': limit,
        'reduced': false,
      },
    };
  }

  @override
  Future<int> send(EngineRequest request) async {
    _controller.add(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: _answer(request),
      ),
    );
    return 0;
  }
}

Future<void> _pump(WidgetTester tester, _FakeEngine engine) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [engineProvider.overrideWithValue(engine)],
      child: MaterialApp(
        localizationsDelegates: l10n.AppLocalizations.localizationsDelegates,
        supportedLocales: l10n.AppLocalizations.supportedLocales,
        locale: const Locale('en'),
        home: const DataSaverScreen(),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('renders the engine-backed policy and usage', (tester) async {
    final engine = _FakeEngine()
      ..saved = const ResourcePolicy(
        meteredPosture: postureMaintenanceOff,
        dailyCapBytes: 100 * 1024 * 1024,
        serveParticipation: true,
      );
    await _pump(tester, engine);

    expect(find.text('Data & battery'), findsOneWidget);
    expect(find.text('Serve only'), findsWidgets);
    expect(find.textContaining('Today:'), findsOneWidget);
    expect(find.textContaining('1.0 MB'), findsWidgets);
    expect(find.text('Last 24 hours'), findsOneWidget);
    expect(find.byType(UsageChart), findsOneWidget);
    expect(
      find.textContaining('Media and relay protocol overhead'),
      findsOneWidget,
    );
    // The metered segmented control carries the persisted choice.
    final serveOnly = find.descendant(
      of: find.byType(SegmentedButton<int>),
      matching: find.text('Serve only'),
    );
    expect(serveOnly, findsWidgets);
  });

  testWidgets('changing the metered posture round-trips through set', (
    tester,
  ) async {
    final engine = _FakeEngine()..saved = const ResourcePolicy();
    await _pump(tester, engine);

    // The metered section's Quiet segment: three segments exist (metered
    // full/serve-only/quiet); pick the Quiet one.
    await tester.tap(find.text('Quiet'));
    await tester.pumpAndSettle();

    expect(
      engine.saved?.meteredPosture,
      postureQuiet,
      reason: 'the write must carry the picked posture to the engine',
    );
  });

  testWidgets('the serve switch writes participation explicitly', (
    tester,
  ) async {
    final engine = _FakeEngine()
      ..saved = const ResourcePolicy(serveParticipation: true);
    await _pump(tester, engine);

    await tester.ensureVisible(find.byType(SwitchListTile).last);
    await tester.pumpAndSettle();
    await tester.tap(find.byType(SwitchListTile).last);
    await tester.pumpAndSettle();

    expect(
      engine.saved?.serveParticipation,
      isFalse,
      reason:
          'the off choice must travel as an explicit false, never a dropped field',
    );
  });

  testWidgets('relay capacity writes the limit and preserves other policy', (
    tester,
  ) async {
    final engine = _FakeEngine()
      ..saved = const ResourcePolicy(dailyCapBytes: 100 * 1024 * 1024);
    await _pump(tester, engine);

    final section = find.byType(RelayCapacitySection);
    await tester.scrollUntilVisible(section, 200);
    await tester.pumpAndSettle();
    final dropdown = find.descendant(
      of: section,
      matching: find.byType(DropdownButtonFormField<int>),
    );
    expect(dropdown, findsOneWidget);
    await tester.tap(dropdown);
    await tester.pumpAndSettle();
    await tester.tap(find.text('16').last);
    await tester.pumpAndSettle();

    expect(engine.saved?.relayCapacity, 16);
    expect(engine.saved?.dailyCapBytes, 100 * 1024 * 1024);
    expect(find.text('2 active of 16 allowed'), findsOneWidget);
  });

  testWidgets('formatting: bytes and megabytes and no-cap', (tester) async {
    expect(formatDailyUsage(-1), '');
    expect(formatDailyUsage(700), '700 B');
    expect(formatDailyUsage(512 * 1024), '512 KB');
    expect(formatDailyUsage(3 * 1024 * 1024 + 200000), '3.2 MB');
    expect(
      formatDailyUsage(1048576, capBytes: 10 * 1024 * 1024),
      '1.0 MB / 10 MB',
    );
    expect(capToMb(100 * 1024 * 1024), 100);
    expect(mbToCap(0), 0);
    expect(mbToCap(5), 5 * 1024 * 1024);
  });
}
