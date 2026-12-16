import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Verbose containment: the test relays-as-trackers ticket 08 calls the
/// important one.
///
/// A hyfdebug build with `verboseLogging` on forwards every engine log record
/// with its attrs intact, which means an entry in this app's memory can now
/// contain post text, a search term or a recipient. The claim being pinned is
/// not "we filter those out" but "there is no path from that entry to the
/// collector": the engine sends them as a different event TYPE, the store keeps
/// them in a list of a different TYPE, and neither type has a serializer the
/// telemetry payload builder could reach. So the assertion runs against the
/// actual encoded POST body, through the same `client` seam the shipping flush
/// uses - not against a filtered view of it.
///
/// Both directions are asserted, because a containment test that only checks
/// the absence would also pass if the collector path were broken.

TelemetryService get telemetry => TelemetryService.instance;
DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  final List<String> postBodies = <String>[];
  late MockHyfaeEngine engine;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await store.reset();
    await telemetry.reset();
    TelemetryService.endpointOverride = 'http://collector.test/ingest';
    postBodies.clear();
    telemetry.client = MockClient((http.Request request) async {
      postBodies.add(request.body);
      return http.Response('', 200);
    });
    await telemetry.start();
    // The consent default is now OFF (the field-study spec's); the
    // containment contract under test is what consented collection sends.
    await telemetry.setShareEnabled(true);
    engine = MockHyfaeEngine();
    addTearDown(engine.shutdown);
    store.attachEngine(engine);
  });

  tearDown(() {
    telemetry.client = null;
    TelemetryService.endpointOverride = null;
  });

  Future<void> emit(EngineEvent event) async {
    engine.emit(event);
    // The engine's event stream is a broadcast controller: delivery lands on
    // the microtask queue, the same way the FFI callback's does.
    await Future<void>.delayed(Duration.zero);
  }

  Future<String> flushBody() async {
    await telemetry.flushNow();
    return postBodies.join('\n');
  }

  const EngineEvent verboseLine = EngineEvent(
    type: 'verboseLog',
    module: 'post',
    operation: 'log',
    payload: <String, Object?>{
      'level': 'info',
      'message': 'ingest accepted',
      'verbose': true,
      'attrs': <String, Object?>{
        'body': 'PRIVATE NOTE BODY',
        'term': 'PRIVATE SEARCH TERM',
      },
    },
  );

  test('the vetted engine log line DOES reach the collector', () async {
    // The positive control. Without it, every absence below would also be
    // explained by a flush that never sends, a MockClient wired to nothing, or
    // a telemetry service that never started.
    await emit(
      const EngineEvent(
        type: 'log',
        module: 'relay',
        operation: 'log',
        payload: <String, Object?>{'level': 'warn', 'message': 'dial failed'},
      ),
    );

    final String body = await flushBody();
    expect(body, contains('dial failed'));
    expect(body, contains('"diagKind":"engineLog"'));
  });

  test('a verbose line reaches the buffer and never the POST body', () async {
    final int before = telemetry.pendingCount;

    await emit(verboseLine);

    expect(store.verboseSeen, isTrue, reason: 'it must be on the screen');
    expect(
      store.verboseEntries.single.attrs!['body'],
      'PRIVATE NOTE BODY',
      reason: 'the whole point of the switch is that a developer can read this',
    );
    expect(
      telemetry.pendingCount,
      before,
      reason: 'verbose buffers nothing for the collector, not even opt-in',
    );

    final String body = await flushBody();
    for (final String leak in <String>[
      'PRIVATE NOTE BODY',
      'PRIVATE SEARCH TERM',
      'ingest accepted',
      'verboseLog',
      'verbose',
    ]) {
      expect(body, isNot(contains(leak)), reason: '$leak left the device');
    }
  });

  test(
    'verbose lines do not displace the vetted ones from the batch',
    () async {
      // The Go sink emits only the verbose entry while the switch is on, so a
      // session that turns it on must not lose its failure lines either - the
      // pair of guarantees is what makes the switch safe to leave on during a
      // test day.
      await emit(verboseLine);
      await emit(
        const EngineEvent(
          type: 'log',
          module: 'store',
          operation: 'log',
          payload: <String, Object?>{
            'level': 'error',
            'message': 'write failed',
          },
        ),
      );

      await telemetry.flushNow();
      final List<Map<String, Object?>> lines = postBodies
          .expand((String b) => const LineSplitter().convert(b))
          .where((String l) => l.trim().isNotEmpty)
          .map((String l) => jsonDecode(l) as Map<String, Object?>)
          .toList();

      expect(
        lines.where((Map<String, Object?> l) => l['kind'] == 'diag').length,
        1,
        reason: 'exactly the vetted error line, the verbose one not mirrored',
      );
      expect(
        lines.singleWhere(
          (Map<String, Object?> l) => l['kind'] == 'diag',
        )['message'],
        'error: write failed',
      );
    },
  );
}
