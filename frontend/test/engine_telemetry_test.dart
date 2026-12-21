import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// EngineHelper's telemetry mirror (user-testing ticket 08): successful ops
/// ride along with the failures ticket 07 instrumented, page sizes are
/// counts only, and the cold-start line fires exactly once per process.
/// Same mock engine as diagnostics_engine_test.dart, so the ok path and the
/// four failure paths share one vocabulary by construction.
TelemetryService get telemetry => TelemetryService.instance;

Map<String, Object?> jsonDecodeLine(String line) =>
    jsonDecode(line) as Map<String, Object?>;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await DiagnosticsStore.instance.reset();
    await telemetry.reset();
    EngineHelper.resetColdStartForTest();
    TelemetryService.endpointOverride = null; // buffer-only: no wire here
    // start() with no endpoint: mints the install id (recording needs it -
    // without this the events would park in the pre-start list) and never
    // arms the flush timer. These tests study consented collection, so they
    // opt in explicitly.
    await telemetry.start();
    await telemetry.setShareEnabled(true);
  });

  tearDown(() => TelemetryService.endpointOverride = null);

  test(
    'a successful query records the op line and the page size as a count',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'post.getFeed': <String, Object?>{
            'posts': <Map<String, Object?>>[
              <String, Object?>{'id': '1'},
              <String, Object?>{'id': '2'},
              <String, Object?>{'id': '3'},
            ],
          },
        },
      );
      addTearDown(engine.shutdown);

      await engine.query(module: 'post', operation: 'getFeed');

      // Three lines: the op round trip, the page size, and the cold-start
      // marker (firstData) - no diag line, nothing failed.
      final List<String> kinds = telemetry.pendingSnapshot
          .map((String l) => (jsonDecodeLine(l))['kind']! as String)
          .toList();
      expect(kinds, containsAll(<String>['op', 'query', 'boot']));
      expect(
        telemetry.pendingSnapshot.any((String l) => l.contains('"diag"')),
        isFalse,
      );

      final Map<String, Object?> opLine = telemetry.pendingSnapshot
          .map(jsonDecodeLine)
          .firstWhere((Map<String, Object?> l) => l['kind'] == 'op');
      expect(opLine['result'], 'ok');
      expect(opLine['module'], 'post');
      expect(opLine['op'], 'getFeed');
      expect(opLine['latencyMs'], isNotNull);

      final Map<String, Object?> queryLine = telemetry.pendingSnapshot
          .map(jsonDecodeLine)
          .firstWhere((Map<String, Object?> l) => l['kind'] == 'query');
      expect(queryLine['rows'], 3);
      // The count travels; the post ids do not.
      expect(telemetry.pendingSnapshot.join('\n'), isNot(contains('"id"')));
    },
  );

  test(
    'the cold-start line fires once per process, not once per query',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'profile.getOwn': <String, Object?>{'profile': <String, Object?>{}},
          'post.getFeed': <String, Object?>{'posts': <Object?>[]},
        },
      );
      addTearDown(engine.shutdown);

      await engine.query(module: 'profile', operation: 'getOwn');
      await engine.query(module: 'post', operation: 'getFeed');

      final int bootLines = telemetry.pendingSnapshot
          .map(jsonDecodeLine)
          .where((Map<String, Object?> l) => l['kind'] == 'boot')
          .length;
      expect(bootLines, 1);
    },
  );

  test(
    'study snapshots do not pollute action metrics or first-data timing',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'rendezvous.studySnapshot': <String, Object?>{'people': <Object?>[]},
          'post.getFeed': <String, Object?>{'posts': <Object?>[]},
        },
      );
      addTearDown(engine.shutdown);
      var now = DateTime.utc(2026, 12, 21, 12);
      TelemetryService.clock = () => now;
      addTearDown(() => TelemetryService.clock = DateTime.now);
      telemetry.markAccountReady();

      now = now.add(const Duration(milliseconds: 1500));
      await engine.query(module: 'rendezvous', operation: 'studySnapshot');
      expect(telemetry.pendingSnapshot, isEmpty);

      now = now.add(const Duration(milliseconds: 500));
      await engine.query(module: 'post', operation: 'getFeed');
      final boot = telemetry.pendingSnapshot
          .map(jsonDecodeLine)
          .firstWhere((line) => line['kind'] == 'boot');
      expect(boot['latencyMs'], 2000);
      expect(
        telemetry.pendingSnapshot
            .map(jsonDecodeLine)
            .where((line) => line['kind'] == 'op')
            .single['module'],
        'post',
      );
    },
  );

  test(
    'a failing op emits the failure result word ticket 07 already uses',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'post.sync': <String, Object?>{'message': 'relay unreachable'},
        },
      );
      addTearDown(engine.shutdown);

      await expectLater(
        engine.query(module: 'post', operation: 'sync'),
        throwsA(isA<Exception>()),
      );

      final Map<String, Object?> opLine = telemetry.pendingSnapshot
          .map(jsonDecodeLine)
          .firstWhere((Map<String, Object?> l) => l['kind'] == 'op');
      expect(opLine['result'], 'opError');
      // ...and the mirrored diag entry exists too: op line for the collector's
      // stats, diag line for the human-readable message (ticket 07's text).
      expect(
        telemetry.pendingSnapshot.any(
          (String l) => l.contains('"diagKind":"opError"'),
        ),
        isTrue,
      );
    },
  );
}
