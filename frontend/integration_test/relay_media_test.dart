import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/engine_factory_io.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// The relay-run harness's android leg, through the APP'S OWN engine
/// factory (the same boot the lock screen drives). Runs the engine in
/// the app process with the app's UID — the tier where blobfile temps
/// landed in /data/local/tmp and died with permission denied
/// (media-webrtc ticket 13). Reports rather than asserts: its value is
/// the captured engine log lines in the output.
///
/// Environment:
///   RELAYRUN_SHA    — the blob sha256 to fetch (the linux holder runs it)
///   RELAYRUN_AUTHOR — the holder's pubkey (the author hint)
///   RELAYRUN_WAIT   — relay warm-up seconds (default 45)
void main() {
  final binding = IntegrationTestWidgetsFlutterBinding.ensureInitialized();
  binding.deferFirstFrame();

  final sha =
      Platform.environment['RELAYRUN_SHA'] ??
      'ca96adb50da6a5f6cbfe03c9c5eb8ad8f1a6c88f526b8a4b9d9d7d3b9ef90157';
  final author =
      Platform.environment['RELAYRUN_AUTHOR'] ??
      '85f17ce44aaeaa821795720f434d4fc5eaeed92c0a5c949ad0b0cd9000435d26';
  final warmup =
      int.tryParse(Platform.environment['RELAYRUN_WAIT'] ?? '') ?? 45;

  testWidgets('relay media fetch in the app uid', (tester) async {
    final logs = <String>[];
    final pending = <int, Completer<Map<String, Object?>>>{};
    var nextId = 1;

    final engine = await createEngine(
      account: const BootRequest(
        passphrase: 'relayrun-pass',
        createAccount: true,
      ),
    );

    final sub = engine.events.listen((event) {
      if (event.type == 'error' || event.module == 'media') {
        final line = '[${event.type}/${event.module}.${event.operation}] '
            '${event.payload.toString()}';
        logs.add(line.length > 300 ? line.substring(0, 300) : line);
        debugPrint('EVT $line');
      }
      if (event.requestId != null && pending.containsKey(event.requestId)) {
        final p = pending.remove(event.requestId)!;
        if (event.type == 'error') {
          p.completeError(Exception(
          (event.payload['error'] ?? event.payload['message'] ?? event.payload)
              .toString(),
        ));
        } else {
          p.complete(event.payload);
        }
      }
    });

    // send returns the STATUS (int); the payload arrives as a result
    // event correlated by requestId — the same shape every caller rides.
    Future<Map<String, Object?>> call(
      String module,
      String op,
      Map<String, Object?> payload, [
      int timeoutSeconds = 30,
    ]) {
      final id = nextId++;
      final c = Completer<Map<String, Object?>>();
      pending[id] = c;
      engine.send(
        EngineRequest(
          requestId: id,
          module: module,
          operation: op,
          type: EngineOperationType.query,
          payload: payload,
        ),
      );
      return c.future.timeout(Duration(seconds: timeoutSeconds));
    }

    final who = await call('identity', 'whoami', {});
    debugPrint('SELF ${who['pubkey']}');

    await call('profile', 'set', {'name': 'relayrun-emulator'}, 20);
    debugPrint('name set');

    // relay warm-up: the signaling leg stands after the relays dial
    debugPrint('warming up ${warmup}s');
    await Future<void>.delayed(Duration(seconds: warmup));

    debugPrint('MEDIA GET $sha author ${author.substring(0, 12)}');
    final sw = Stopwatch()..start();
    String outcome;
    try {
      final r = await call(
        'media',
        'get',
        {'sha256': sha, 'author': author},
        120,
      );
      final path = '${r['path'] ?? ''}';
      outcome = 'OK via ${r['source']} pathLen ${path.length}';
    } catch (e) {
      outcome = 'FAIL $e';
    }
    sw.stop();
    debugPrint('MEDIA OUTCOME ${sw.elapsedMilliseconds}ms: $outcome');

    debugPrint('=== ENGINE LOG (${logs.length} lines) ===');
    for (final l in logs) {
      debugPrint('LOG $l');
    }

    await sub.cancel();
    await engine.shutdown();
    debugPrint('=== DONE ===');
  },
    // This harness exists to exercise the Android app UID. On every other
    // tier its default, deliberately unprovisioned holder produces a
    // meaningless MEDIA OUTCOME failure and can keep the next integration
    // process from attaching. The documented Linux directory run skips it;
    // Android runs still require the holder and RELAYRUN_* inputs above.
    skip: !Platform.isAndroid,
    timeout: const Timeout(Duration(minutes: 8)),
  );
}
