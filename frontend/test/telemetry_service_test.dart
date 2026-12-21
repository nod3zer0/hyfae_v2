import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart' show TargetPlatform;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/telemetry/network_health_telemetry.dart';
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
  Map<String, String> responseHeaders = <String, String>{};

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await DiagnosticsStore.instance.reset();
    await telemetry.reset();
    TelemetryService.endpointOverride = 'http://collector.test/ingest';
    TelemetryService.ingestTokenOverride = null;
    TelemetryService.buildOverride = 'study-build-stamp';
    TelemetryService.tierOverride = () => TargetPlatform.linux;
    TelemetryService.uploadTimeout = const Duration(seconds: 15);
    TelemetryService.retryBaseDelay = const Duration(seconds: 60);
    TelemetryService.retryMaxDelay = const Duration(minutes: 15);
    TelemetryService.retryJitter = false;
    TelemetryService.clock = DateTime.now;
    sent.clear();
    respondWith = 200;
    responseHeaders = <String, String>{};
    telemetry.client = MockClient((http.Request request) async {
      sent.add(request);
      return http.Response('', respondWith, headers: responseHeaders);
    });
    await telemetry.start();
    // Opt in once here so every test below studies post-consent behavior;
    // the default/on-off test re-establishes each pristine state itself.
    await telemetry.setShareEnabled(true);
  });

  tearDown(() {
    telemetry.client = null;
    TelemetryService.endpointOverride = null;
    TelemetryService.ingestTokenOverride = null;
    TelemetryService.buildOverride = '';
    TelemetryService.tierOverride = () => null;
    TelemetryService.uploadTimeout = const Duration(seconds: 15);
    TelemetryService.retryBaseDelay = const Duration(seconds: 60);
    TelemetryService.retryMaxDelay = const Duration(minutes: 15);
    TelemetryService.retryJitter = true;
    TelemetryService.clock = DateTime.now;
  });

  List<Map<String, Object?>> flushed() => sent
      .expand((http.Request r) => const LineSplitter().convert(r.body))
      .where((String l) => l.trim().isNotEmpty)
      .map((String l) => jsonDecode(l) as Map<String, Object?>)
      .toList();

  test(
    'study builds default on, endpointless builds stay off, opt-out persists',
    () async {
      await telemetry.reset();
      SharedPreferences.setMockInitialValues(<String, Object>{});
      await telemetry.start();

      expect(telemetry.shareEnabled, isTrue);
      expect(
        (await SharedPreferences.getInstance()).containsKey(
          'telemetry_share_enabled',
        ),
        isFalse,
        reason: 'the build default does not write a preference',
      );
      telemetry.recordNav('feed');
      expect(telemetry.pendingCount, 1);
      await telemetry.flushNow();
      expect(flushed().single['screen'], 'feed');

      await telemetry.setShareEnabled(false);
      final int sentSoFar = sent.length;
      await telemetry.reset();
      SharedPreferences.setMockInitialValues(<String, Object>{
        'telemetry_install_id': 'b' * 32,
        'telemetry_share_enabled': false,
      });
      await telemetry.start();
      expect(telemetry.shareEnabled, isFalse);
      telemetry.recordNav('feed');
      await telemetry.flushNow();
      expect(
        sent,
        hasLength(sentSoFar),
        reason: 'a persisted off sends nothing further',
      );

      await telemetry.reset();
      TelemetryService.endpointOverride = null;
      SharedPreferences.setMockInitialValues(<String, Object>{});
      await telemetry.start();
      expect(
        telemetry.shareEnabled,
        isFalse,
        reason: 'ordinary builds without a collector never start sharing',
      );
    },
  );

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
      await telemetry.setShareEnabled(true);
      telemetry.recordNav('feed');
      expect(telemetry.pendingCount, 1);
      await telemetry.rotateInstallId();
      expect(telemetry.installId, isNot(id));
      expect(telemetry.pendingCount, 0);
    },
  );

  test('flush posts the batch as ndjson and clears it on success', () async {
    TelemetryService.ingestTokenOverride = 'sekrit';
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
    expect(sent.single.headers['authorization'], 'Bearer sekrit');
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

  test(
    'a failing collector keeps the batch and retries after backoff',
    () async {
      var now = DateTime.utc(2026, 12, 21, 12);
      TelemetryService.clock = () => now;
      respondWith = 503;
      telemetry.recordNav('wiki');
      await telemetry.flushNow();
      expect(telemetry.pendingCount, 1);
      expect(telemetry.consecutiveFailures, 1);
      expect(telemetry.retryNotBefore, now.add(const Duration(seconds: 60)));

      respondWith = 200;
      await telemetry.flushNow();
      expect(sent, hasLength(1), reason: 'backoff gates every automatic flush');
      expect(telemetry.pendingCount, 1);

      now = now.add(const Duration(seconds: 60));
      await telemetry.flushNow();
      expect(telemetry.pendingCount, 0);
      expect(telemetry.consecutiveFailures, 0);
      expect(telemetry.lastUploadSuccessAt, now);
      // The retry re-sends the SAME line (that is the keep-the-batch promise),
      // so assert on the successful attempt's body, not on both attempts'.
      expect(const LineSplitter().convert(sent.last.body), hasLength(1));
    },
  );

  test('retry backoff grows, caps, and honors Retry-After', () async {
    var now = DateTime.utc(2026, 12, 21, 12);
    TelemetryService.clock = () => now;
    TelemetryService.retryBaseDelay = const Duration(seconds: 10);
    TelemetryService.retryMaxDelay = const Duration(seconds: 25);
    telemetry.recordNav('feed');

    respondWith = 503;
    for (final int seconds in <int>[10, 20, 25]) {
      await telemetry.flushNow();
      expect(telemetry.retryNotBefore, now.add(Duration(seconds: seconds)));
      final int attempts = sent.length;
      await telemetry.flushNow();
      expect(sent, hasLength(attempts));
      now = now.add(Duration(seconds: seconds));
    }

    respondWith = 429;
    responseHeaders = <String, String>{'retry-after': '120'};
    await telemetry.flushNow();
    expect(telemetry.retryNotBefore, now.add(const Duration(seconds: 120)));

    now = now.add(const Duration(seconds: 120));
    respondWith = 200;
    await telemetry.flushNow();
    expect(telemetry.pendingCount, 0);
    expect(telemetry.consecutiveFailures, 0);
  });

  test('an upload timeout keeps the batch and releases the sender', () async {
    TelemetryService.uploadTimeout = const Duration(milliseconds: 5);
    telemetry.client = MockClient((http.Request request) async {
      sent.add(request);
      await Future<void>.delayed(const Duration(milliseconds: 50));
      return http.Response('', 200);
    });
    telemetry.recordNav('feed');

    await telemetry.flushNow();
    expect(telemetry.pendingCount, 1);
    expect(telemetry.lastUploadError, 'timeout');
    expect(telemetry.consecutiveFailures, 1);
  });

  test('recovery uploads bounded event and byte batches', () async {
    for (var i = 0; i < 300; i++) {
      telemetry.recordNav('screen-$i');
    }
    await telemetry.flushNow();
    expect(sent, hasLength(1));
    expect(const LineSplitter().convert(sent.single.body), hasLength(250));
    expect(telemetry.pendingCount, 50);
    await telemetry.flushNow();
    expect(sent, hasLength(2));
    expect(telemetry.pendingCount, 0);

    sent.clear();
    for (var i = 0; i < 200; i++) {
      telemetry.recordNav('${i.toString()}-${'x' * 5000}');
    }
    await telemetry.flushNow();
    expect(sent, hasLength(1));
    expect(
      sent.single.bodyBytes.length,
      lessThanOrEqualTo(TelemetryService.maxBatchBytes),
    );
    expect(telemetry.pendingCount, greaterThan(0));
  });

  test('an in-flight success cannot drop post-opt-in events', () async {
    final Completer<http.Response> response = Completer<http.Response>();
    telemetry.client = MockClient((http.Request request) {
      sent.add(request);
      return response.future;
    });
    telemetry.recordNav('feed');
    final Future<void> flushing = telemetry.flushNow();
    await Future<void>.delayed(Duration.zero);
    expect(sent, hasLength(1));

    await telemetry.setShareEnabled(false);
    await telemetry.setShareEnabled(true);
    telemetry.recordNav('settings');
    response.complete(http.Response('', 200));
    await flushing;

    expect(telemetry.pendingCount, 1);
    expect(
      (jsonDecode(telemetry.pendingSnapshot.single)
          as Map<String, Object?>)['screen'],
      'settings',
    );
    await telemetry.flushNow();
    expect(telemetry.pendingCount, 0);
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

  test(
    'every line carries build and tier, the empty build is omitted',
    () async {
      // The field-study spec's cohort fields: the stamp and the platform ride
      // every outgoing line (raw events and the daily summary alike) so the
      // dashboard can break its numbers down by build and tier. With no
      // dart-define the build key is ABSENT, not an empty string - a dev line
      // must not wear an empty stamp as if one had been read.
      telemetry.recordNav('feed');
      await telemetry.flushNow();

      final List<Map<String, Object?>> lines = flushed();
      expect(lines, hasLength(1));
      expect(lines.single['build'], 'study-build-stamp');
      expect(lines.single['tier'], 'linux');

      await telemetry.reset();
      TelemetryService.buildOverride = '';
      SharedPreferences.setMockInitialValues(<String, Object>{});
      await telemetry.start();
      // The new default is OFF, so the second phase opts back in first - the
      // same explicit act the participant performs.
      await telemetry.setShareEnabled(true);
      sent.clear();
      telemetry.recordOp(module: 'post', op: 'sync', result: 'ok');
      await telemetry.flushNow();
      final Map<String, Object?> unstamped = flushed().single;
      expect(unstamped.containsKey('build'), isFalse);
      expect(unstamped['tier'], 'linux');
    },
  );

  test(
    'the survey URL derives from the collector and carries the install id',
    () async {
      final Uri url = telemetry.surveyUrl!;
      expect(url.scheme, 'http');
      expect(url.host, 'collector.test');
      expect(url.path, '/survey');
      expect(url.queryParameters['installId'], telemetry.installId);
      // The id in the URL is THE install id - the same pseudonym the events
      // carry, so the survey answer and the event log join under one key.
      expect(url.queryParameters.keys, <String>['installId']);
      expect(telemetry.reportBaseUrl, 'http://collector.test');
    },
  );

  test('the buffer is bounded and drops the oldest', () async {
    await telemetry.setShareEnabled(true);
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

  test('new events reach durable storage before a network flush', () async {
    final Directory dir = await Directory.systemTemp.createTemp('telemetries');
    addTearDown(() => dir.delete(recursive: true));
    await telemetry.reset();
    TelemetryService.testPendingPath = '${dir.path}/pending.ndjson';
    addTearDown(() => TelemetryService.testPendingPath = null);
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await telemetry.start();

    telemetry.recordNav('feed');
    await telemetry.checkpointPending();

    final String stored = await File(
      TelemetryService.testPendingPath!,
    ).readAsString();
    expect(stored, contains('"screen":"feed"'));
    expect(sent, isEmpty);
  });

  test('opt-out leaves the previous run pending-file unread', () async {
    // The carry-on-start path is the one way old data could survive the
    // new default: a participant who opted in last session, opted out, and
    // rebooted must not have that session's file rejoin the buffer just
    // because the service started again. Off at start() means the file is
    // left exactly as it is, and the read only happens after an opt-in.
    final Directory dir = await Directory.systemTemp.createTemp('telemetries');
    addTearDown(() => dir.delete(recursive: true));
    final File file = File('${dir.path}/telemetry_pending.ndjson');
    await file.writeAsString('{"v":1,"kind":"nav","screen":"feed"}\n');
    await telemetry.reset();
    // Persisted off is the state this test exercises: the previous run's
    // file stays unread even though study builds otherwise default on.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'telemetry_share_enabled': false,
    });
    TelemetryService.testPendingPath = '${dir.path}/telemetry_pending.ndjson';
    addTearDown(() => TelemetryService.testPendingPath = null);

    await telemetry.start();
    expect(telemetry.pendingCount, 0);
    await telemetry.flushNow();
    expect(sent, isEmpty);
    expect(
      file.readAsStringSync(),
      '{"v":1,"kind":"nav","screen":"feed"}\n',
      reason: 'off leaves the file unread and unemptied',
    );

    // The explicit opt-in is what reads it back into the buffer.
    await telemetry.setShareEnabled(true);
    expect(telemetry.pendingCount, 1);
    await telemetry.flushNow();
    expect(flushed().single['screen'], 'feed');
  });

  test('every wire key is one the collector allowlists', () async {
    // The two halves of the protocol: every TelemetryEvent shape serialized
    // here must use only keys the Go collector (knownFields) keeps. If this
    // fails, a field was renamed on one side only - and on the wire it is
    // silently dropped server-side, which is the bug this test exists for.
    // The spec's build/tier ride the same allowlist (the spec is the shared
    // contract), so they are named in the reason, not special-cased out.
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
    expect(
      allowed,
      contains('build'),
      reason:
          'the spec adds build to the wire; the collector allowlist must '
          'know it or the field dies server-side',
    );
    expect(allowed, contains('tier'), reason: 'same as build');

    telemetry.recordNav('settings');
    telemetry.recordOp(module: 'post', op: 'sync', result: 'ok', latencyMs: 9);
    telemetry.recordQuery(module: 'post', op: 'getFeed', rows: 3);
    telemetry.recordBoot(op: 'firstData', latencyMs: 800);
    telemetry.recordNetworkHealth(
      const TelemetryNetworkHealthSnapshot(
        relays: <TelemetryNetworkRelayHealth>[],
        wantedIds: 0,
        inFlightFetches: 0,
      ),
    );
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
    // And all six kinds actually made the round trip.
    expect(
      flushed().map((Map<String, Object?> l) => l['kind']).toSet(),
      <String>{'nav', 'op', 'query', 'boot', 'health', 'diag'},
    );
  });
}
