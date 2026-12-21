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

Map<String, Object?> _healthPayload() => <String, Object?>{
  'indexing': <String, Object?>{
    'ownList': <String, Object?>{
      'published': true,
      'relays': <String>['wss://relay.example/path'],
    },
  },
  'reading': <String, Object?>{
    'pending': <String, Object?>{'wantedIds': 3, 'inFlightFetches': 2},
    'relays': <Object>[
      <String, Object?>{
        'relay': 'wss://peer.example',
        'connected': false,
        'alive': false,
        'lastError': 'context deadline exceeded',
      },
      <String, Object?>{
        'relay': 'wss://relay.example/path',
        'connected': true,
        'alive': true,
        'subscriptions': 2,
        'latencyMs': 42,
        'usefulness': 0.75,
        'lastError': 'msg: read-only: queries only',
        'lastAttempt': '2026-12-21T12:00:00Z',
        'lastSuccess': '2026-12-21T11:59:00Z',
        'lastPublish': '2026-12-21T11:58:00Z',
      },
    ],
  },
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

  test('own relays survive peer caps and omissions are explicit', () async {
    final payload = _payload();
    payload['selfRelays'] = <Object>[
      <String, Object?>{'url': 'wss://own-one.example'},
      <String, Object?>{'url': 'wss://own-two.example'},
    ];
    payload['relays'] = <Object>[
      for (var i = 0; i < 110; i++)
        <String, Object?>{'url': 'wss://peer-$i.example'},
    ];
    payload['relaysTruncated'] = 10;

    final snapshot = studyGraphSnapshotFromPayload(payload, telemetry);
    expect(snapshot.relays, hasLength(100));
    expect(snapshot.relays.take(2).every((relay) => relay.self), isTrue);
    expect(snapshot.relaysTruncated, 22);
  });

  test(
    'published own-list and pinned flags identify participant relays',
    () async {
      final payload = _payload();
      payload['selfRelays'] = <Object>[];
      final graph = studyGraphSnapshotFromPayload(
        payload,
        telemetry,
        ownRelayUrls: <String>{'wss://relay.example/path'},
      );
      expect(graph.relays.single.self, isTrue);

      final health = studyNetworkHealthFromPayload(
        _healthPayload(),
        telemetry,
        const <String>{},
      );
      expect(health.relays.first.self, isTrue);
    },
  );

  test(
    'health carries sanitized connectivity and read/write evidence',
    () async {
      await telemetry.setShareEnabled(true);
      final health = studyNetworkHealthFromPayload(
        _healthPayload(),
        telemetry,
        <String>{'wss://relay.example/path'},
      );
      expect(health.relays, hasLength(2));
      expect(health.relays.first.self, isTrue);
      expect(health.relays.first.connected, isTrue);
      expect(health.relays.first.errorKind, 'read_only');
      expect(health.relays.first.lastSuccessTs, greaterThan(0));
      expect(health.relays.first.lastPublishTs, greaterThan(0));
      expect(health.relays.last.errorKind, 'timeout');
      expect(health.wantedIds, 3);
      expect(health.inFlightFetches, 2);

      final encoded = jsonEncode(health.toJson());
      expect(encoded, isNot(contains('msg: read-only')));
      telemetry.recordNetworkHealth(health);
      final event =
          jsonDecode(telemetry.pendingSnapshot.single) as Map<String, Object?>;
      expect(event['kind'], 'health');
      expect(event['health'], isA<Map<String, Object?>>());
    },
  );

  test('offline pending buffer keeps only four health snapshots', () async {
    await telemetry.setShareEnabled(true);
    for (var i = 0; i < 6; i++) {
      final payload = _healthPayload();
      ((payload['reading'] as Map<String, Object?>)['pending']
              as Map<String, Object?>)['wantedIds'] =
          i;
      telemetry.recordNetworkHealth(
        studyNetworkHealthFromPayload(payload, telemetry, const <String>{}),
      );
    }
    final events = telemetry.pendingSnapshot
        .map((line) => jsonDecode(line) as Map<String, Object?>)
        .where((line) => line['kind'] == 'health')
        .toList();
    expect(events, hasLength(4));
    expect((events.first['health'] as Map<String, Object?>)['wantedIds'], 2);
    expect((events.last['health'] as Map<String, Object?>)['wantedIds'], 5);
  });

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
        'net.state': _healthPayload(),
        'rendezvous.studyCohort': <String, Object?>{
          'success': true,
          'self': <String, Object?>{
            'pubkey':
                'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
            'name': 'Test participant',
          },
          'follows': <Object?>[],
          'relays': <Object?>[],
          'ownRelays': <Object?>[],
          'postCounts': <String, Object?>{},
          'posts': <Object?>[],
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

    final reporter = container.read(graphTelemetryBridgeProvider);
    addTearDown(reporter.dispose);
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
    expect(
      telemetry.pendingSnapshot.any((line) => line.contains('"kind":"health"')),
      isTrue,
    );
    expect(
      telemetry.pendingSnapshot.any((line) => line.contains('"kind":"cohort"')),
      isTrue,
    );

    // The fifth capture reads the cohort again; unchanged data is not
    // duplicated into the bounded pending queue or uploaded every minute.
    for (var i = 0; i < 4; i++) {
      await reporter.capture();
    }
    expect(
      telemetry.pendingSnapshot.where(
        (line) => line.contains('"kind":"cohort"'),
      ),
      hasLength(1),
    );
  });
}
