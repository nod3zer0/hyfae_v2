import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/telemetry/graph_telemetry_bridge.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

const String _self =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _alice =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

Map<String, Object?> _payload() => <String, Object?>{
  'self': _self,
  'people': <Object>[
    <String, Object?>{
      'pubkey': _alice,
      'name': 'PRIVATE NAME',
      'followed': true,
      'follower': true,
      'trust': 0.8,
      'trustFound': true,
      'trustTags': <String, double>{'garden': 0.8},
      'agreement': 0.25,
      'agreementFound': true,
      'following': 2,
      'followers': 3,
      'posts': 4,
      'replies': 5,
      'content': 'PRIVATE BODY',
    },
  ],
  'follows': <Object>[
    <String, Object?>{'from': _self, 'to': _alice},
  ],
  'relays': <Object>[
    <String, Object?>{
      'url': 'wss://relay.example/path',
      'kind': 'outbox',
      'users': <String>[_alice],
    },
  ],
  'selfRelays': <Object>[
    <String, Object?>{
      'url': 'wss://relay.example/path',
      'kind': 'general',
      'disabled': true,
    },
  ],
};

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  final telemetry = TelemetryService.instance;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await telemetry.reset();
    TelemetryService.endpointOverride = null;
    await telemetry.start();
  });

  tearDown(() async {
    await telemetry.reset();
  });

  test(
    'snapshot aliases are stable, content-free, and rotate with install',
    () async {
      await telemetry.setShareEnabled(true);
      final first = studyGraphSnapshotFromPayload(_payload(), telemetry);
      final encoded = jsonEncode(first.toJson());
      expect(encoded, isNot(contains(_self)));
      expect(encoded, isNot(contains(_alice)));
      expect(encoded, isNot(contains('PRIVATE NAME')));
      expect(encoded, isNot(contains('PRIVATE BODY')));
      expect(encoded, isNot(contains('pubkey')));
      expect(encoded, isNot(contains('content')));
      expect(first.people.single.id, matches(RegExp(r'^p_[0-9a-f]{12}$')));
      expect(first.relays.single.id, matches(RegExp(r'^r_[0-9a-f]{12}$')));
      expect(first.relays.single.host, 'relay.example');
      expect(first.relays.single.self, isTrue);
      expect(first.relays.single.disabled, isTrue);
      expect(first.relays.single.kind, 'both');
      expect(first.relays.single.users, <String>[first.people.single.id]);
      expect(first.people.single.trustTags, <String, double>{'garden': 0.8});
      expect(first.people.single.posts, 4);
      expect(first.people.single.replies, 5);

      final second = studyGraphSnapshotFromPayload(_payload(), telemetry);
      expect(second.people.single.id, first.people.single.id);

      telemetry.recordGraph(first);
      final event =
          jsonDecode(telemetry.pendingSnapshot.single) as Map<String, Object?>;
      expect(event['kind'], 'graph');
      expect(event['graph'], isA<Map<String, Object?>>());

      final beforeRotation = first.people.single.id;
      await telemetry.rotateInstallId();
      final rotated = studyGraphSnapshotFromPayload(_payload(), telemetry);
      expect(rotated.people.single.id, isNot(beforeRotation));
      expect(telemetry.pendingCount, 0);
    },
  );

  test(
    'offline pending buffer keeps only the newest eight graph snapshots',
    () async {
      await telemetry.setShareEnabled(true);
      final basePerson =
          (_payload()['people'] as List).single as Map<String, Object?>;
      for (var i = 0; i < 10; i++) {
        final payload = _payload();
        payload['people'] = [
          <String, Object?>{...basePerson, 'posts': i},
        ];
        telemetry.recordGraph(
          studyGraphSnapshotFromPayload(payload, telemetry),
        );
      }

      final graphs = telemetry.pendingSnapshot
          .map((line) => jsonDecode(line) as Map<String, Object?>)
          .where((line) => line['kind'] == 'graph')
          .toList();
      expect(graphs, hasLength(8));
      final first = graphs.first['graph'] as Map<String, Object?>;
      final firstPeople = first['people'] as List;
      expect((firstPeople.single as Map<String, Object?>)['posts'], 2);
      final last = graphs.last['graph'] as Map<String, Object?>;
      final lastPeople = last['people'] as List;
      expect((lastPeople.single as Map<String, Object?>)['posts'], 9);
    },
  );

  test('root reporter pauses while disabled and starts when enabled', () async {
    await telemetry.setShareEnabled(false);
    int snapshotReads = 0;
    final engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'rendezvous.studySnapshot': <String, Object?>{
          ..._payload(),
          'success': true,
        },
      },
      onSend: (EngineRequest request) {
        if (request.operation == 'studySnapshot') snapshotReads++;
      },
    );
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    container.read(graphTelemetryBridgeProvider);
    await Future<void>.delayed(const Duration(milliseconds: 30));
    expect(snapshotReads, 0);

    await telemetry.setShareEnabled(true);
    for (
      int i = 0;
      i < 30 &&
          !telemetry.pendingSnapshot.any(
            (line) => line.contains('"kind":"graph"'),
          );
      i++
    ) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
    }
    expect(snapshotReads, 1);
    final event = telemetry.pendingSnapshot
        .map((line) => jsonDecode(line) as Map<String, Object?>)
        .firstWhere((line) => line['kind'] == 'graph');
    expect(event['graph'], isA<Map<String, Object?>>());
  });
}
