import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// The client half of user-testing ticket 08: install-id rules, the opt-out
/// switch's promise ("stops the next batch, and the pending one is gone"),
/// batching and retry against the collector, the bounded buffer - and the
/// no-content rule proven against the collector's own allowlist, which is
/// what the "the same file is what we hand to a tester" claim rests on.
TelemetryService get telemetry => TelemetryService.instance;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  final List<http.Request> sent = <http.Request>[];
  int respondWith = 200;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await DiagnosticsStore.instance.reset();
    await telemetry.reset();
    TelemetryService.endpointOverride = 'http://collector.test/ingest';
    sent.clear();
    respondWith = 200;
    telemetry.client = MockClient((http.Request request) async {
      sent.add(request);
      return http.Response('', respondWith);
    });
    await telemetry.start();
  });

  tearDown(() {
    telemetry.client = null;
    TelemetryService.endpointOverride = null;
  });

  List<Map<String, Object?>> flushed() => sent
      .expand((http.Request r) => const LineSplitter().convert(r.body))
      .where((String l) => l.trim().isNotEmpty)
      .map((String l) => jsonDecode(l) as Map<String, Object?>)
      .toList();

  test(
    'the install id is minted once, persisted, and rotation drops the batch',
    () async {
      final String id = telemetry.installId;
      expect(id, matches(RegExp(r'^[0-9a-f]{32}$')));

      // A second start() (re-boot) must not re-mint: the id is per-install.
      await telemetry.start();
      expect(telemetry.installId, id);
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getString('telemetry_install_id'), id);

      // An id already on the device is read, not replaced.
      await telemetry.reset();
      SharedPreferences.setMockInitialValues(<String, Object>{
        'telemetry_install_id': 'a' * 32,
      });
      await telemetry.start();
      expect(telemetry.installId, 'a' * 32);

      // Rotation is account-delete's step: new id, and the unsent batch -
      // which carries the OLD id - is discarded, not re-stamped.
      telemetry.recordNav('feed');
      expect(telemetry.pendingCount, 1);
      await telemetry.rotateInstallId();
      expect(telemetry.installId, isNot(id));
      expect(telemetry.pendingCount, 0);
    },
  );

  test('flush posts the batch as ndjson and clears it on success', () async {
    telemetry.recordNav('feed');
    telemetry.recordOp(
      module: 'post',
      op: 'getFeed',
      result: 'ok',
      latencyMs: 412,
    );
    telemetry.recordQuery(module: 'post', op: 'getFeed', rows: 25);
    await telemetry.flushNow();

    expect(sent, hasLength(1));
    expect(sent.single.headers['content-type'], 'application/x-ndjson');
    final List<Map<String, Object?>> lines = flushed();
    expect(lines, hasLength(3));
    expect(lines[0]['kind'], 'nav');
    expect(lines[0]['screen'], 'feed');
    expect(lines[1]['result'], 'ok');
    expect(lines[1]['latencyMs'], 412);
    expect(lines[2]['rows'], 25);
    for (final Map<String, Object?> line in lines) {
      expect(line['installId'], telemetry.installId);
      expect(line['v'], 1);
      expect(line['ts'], isNotNull);
    }
    expect(telemetry.pendingCount, 0);
  });

  test('a failing collector keeps the batch for the next tick', () async {
    respondWith = 503;
    telemetry.recordNav('wiki');
    await telemetry.flushNow();
    expect(telemetry.pendingCount, 1);

    respondWith = 200;
    await telemetry.flushNow();
    expect(telemetry.pendingCount, 0);
    // The retry re-sends the SAME line (that is the keep-the-batch promise),
    // so assert on the successful attempt's body, not on both attempts'.
    expect(const LineSplitter().convert(sent.last.body), hasLength(1));
  });

  test(
    'opt-out stops sends, discards the pending batch, and persists',
    () async {
      telemetry.recordNav('feed');
      telemetry.recordNav('post');
      expect(telemetry.pendingCount, 2);

      await telemetry.setShareEnabled(false);
      expect(telemetry.shareEnabled, isFalse);
      expect(telemetry.pendingCount, 0); // dropped, not held

      await telemetry.flushNow();
      expect(sent, isEmpty); // the next batch never happens

      // Off means off: nothing new is even buffered.
      telemetry.recordOp(module: 'dm', op: 'send', result: 'opTimeout');
      expect(telemetry.pendingCount, 0);

      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(prefs.getBool('telemetry_share_enabled'), isFalse);

      // And the flip back on works: only post-off events ever reach the wire.
      await telemetry.setShareEnabled(true);
      telemetry.recordNav('settings');
      await telemetry.flushNow();
      expect(flushed().map((Map<String, Object?> l) => l['screen']), <String>[
        'settings',
      ]);
    },
  );

  test('the buffer is bounded and drops the oldest', () async {
    for (int i = 0; i < TelemetryService.pendingCapacity + 100; i++) {
      telemetry.recordQuery(module: 'post', op: 'getFeed', rows: i);
    }
    expect(telemetry.pendingCount, TelemetryService.pendingCapacity);
    // The survivor window is the newest N: rows 0..99 are gone.
    final Map<String, Object?> oldest =
        jsonDecode(telemetry.pendingSnapshot.first) as Map<String, Object?>;
    expect(oldest['rows'], 100);
  });

  test('the diagnostics mirror copies an entry, not its buffer job', () async {
    DiagnosticsStore.instance.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
      latencyMs: 412,
    );
    expect(telemetry.pendingCount, 1);
    final Map<String, Object?> line =
        jsonDecode(telemetry.pendingSnapshot.single) as Map<String, Object?>;
    expect(line['kind'], 'diag');
    expect(line['diagKind'], 'opError');
    expect(line['module'], 'post');
    expect(line['op'], 'sync');
    expect(line['message'], 'relay unreachable');
    // Latency travels on op events (recordOp), not on the diag mirror: the
    // op line for the same request already carries it.
    expect(line.containsKey('latencyMs'), isFalse);
  });

  test('every wire key is one the collector allowlists', () async {
    // The two halves of the protocol: every TelemetryEvent shape serialized
    // here must use only keys the Go collector (knownFields) keeps. If this
    // fails, a field was renamed on one side only - and on the wire it is
    // silently dropped server-side, which is the bug this test exists for.
    final File go = File('../backend/cmd/hyfcollect/main.go');
    if (!go.existsSync()) {
      return; // package layout without the backend checkout (CI variant)
    }
    final String source = go.readAsStringSync();
    final int start = source.indexOf('var knownFields');
    expect(start, greaterThan(0), reason: 'collector allowlist moved');
    final Set<String> allowed = RegExp(r'"([A-Za-z]+)":\s*true')
        .allMatches(source.substring(start, source.indexOf('}', start)))
        .map((RegExpMatch m) => m.group(1)!)
        .toSet();
    expect(allowed, contains('installId'));

    telemetry.recordNav('settings');
    telemetry.recordOp(module: 'post', op: 'sync', result: 'ok', latencyMs: 9);
    telemetry.recordQuery(module: 'post', op: 'getFeed', rows: 3);
    telemetry.recordBoot(op: 'firstData', latencyMs: 800);
    DiagnosticsStore.instance.recordBootError(
      stage: 'identity',
      message: 'no key on this device',
    );
    await telemetry.flushNow();

    final List<String> violations = <String>[];
    for (final Map<String, Object?> line in flushed()) {
      for (final String key in line.keys) {
        if (!allowed.contains(key)) violations.add('${line['kind']}: $key');
      }
    }
    expect(violations, isEmpty);
    // And all five kinds actually made the round trip.
    expect(
      flushed().map((Map<String, Object?> l) => l['kind']).toSet(),
      <String>{'nav', 'op', 'query', 'boot', 'diag'},
    );
  });
}
