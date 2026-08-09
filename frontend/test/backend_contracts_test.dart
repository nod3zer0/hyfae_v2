import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

void main() {
  group('EngineEvent.fromJson payload shape', () {
    test('object payload passes through unwrapped', () {
      final event = EngineEvent.fromJson(<String, Object?>{
        'type': 'result',
        'module': 'media',
        'operation': 'upload',
        'payload': <String, Object?>{'sha256': 'abc', 'cid': 'bafy...'},
      });

      expect(event.payload['sha256'], equals('abc'));
      expect(event.payload['cid'], equals('bafy...'));
    });

    // Regression test: handlers like swarm's mediaCached/statsCommunity
    // return a bare JSON array (json.Marshal([]map[string]any{...})) rather
    // than an object. Without unwrapping this into 'result', every consumer
    // reading event.payload['result'] (e.g. swarmCachedMediaProvider) always
    // got null and silently rendered as an empty list — identical in
    // appearance to a genuinely empty cache.
    test('bare array payload is wrapped under result', () {
      final event = EngineEvent.fromJson(<String, Object?>{
        'type': 'result',
        'module': 'swarm',
        'operation': 'media.cached',
        'payload': <Object?>[
          <String, Object?>{'cid': 'bafy1', 'sha256': 'aaa'},
          <String, Object?>{'cid': 'bafy2', 'sha256': 'bbb'},
        ],
      });

      final result = event.payload['result'];
      expect(result, isA<List<Object?>>());
      expect((result! as List<Object?>).length, equals(2));
    });

    test('empty array payload is wrapped under an empty result list', () {
      final event = EngineEvent.fromJson(<String, Object?>{
        'type': 'result',
        'module': 'swarm',
        'operation': 'media.cached',
        'payload': <Object?>[],
      });

      final result = event.payload['result'];
      expect(result, isA<List<Object?>>());
      expect((result! as List<Object?>).isEmpty, isTrue);
    });

    test('non-map, non-list payload falls back to raw', () {
      final event = EngineEvent.fromJson(<String, Object?>{
        'type': 'result',
        'module': 'core',
        'operation': 'ping',
        'payload': 'pong',
      });

      expect(event.payload['raw'], equals('pong'));
    });
  });
}
