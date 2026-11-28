// The relay detail page: the parse composes one relay's readout out of the
// map and coverage payloads, and the screen renders the sections the map
// row carries - status, pressure, coverage, NIP-11 facts, tags, verdicts -
// each honestly, including the "not fetched" and "no reports" states.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/network/relay_detail_provider.dart';
import 'package:frontend/modules/network/relay_detail_screen.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';

import 'localized_app_harness.dart';

const String _relayUrl = 'wss://relay.example';

Map<String, Object?> _mapPayload({bool facts = true, bool pressure = true}) {
  return <String, Object?>{
    'self': <String, Object?>{
      'pubkey': 'self-pk',
      'publishTargets': <Object>[_relayUrl],
      'pins': <Object>[_relayUrl],
    },
    'relays': <Object>[
      <String, Object?>{
        'id': _relayUrl,
        'addresses': <Object>[_relayUrl],
        'type': 'outbox',
        'connected': true,
        'pinned': true,
        'alive': true,
        'latencyMs': 42,
        'subCount': 3,
        'congested': false,
        'wipedForMe': false,
        'userDisabled': false,
        if (facts)
          'facts': <String, Object?>{
            'supported_nips': <Object>[1, 11, 16],
            'max_subscriptions': 20,
            'max_limit': 500,
            'auth_required': false,
            'payment_required': false,
          },
        'monitorTopics': <Object>['gardening'],
        'peerVerdicts': <String, Object?>{'peer-a': 'healthy'},
        if (pressure)
          'pressure': <String, Object?>{
            'reqPerSec': 0.5,
            'failures': 3,
            'punished': true,
          },
        'lastErr': '',
        'lastSeen': 1764000000,
        'lastAlive': 1764000100,
      },
    ],
    'tags': <Object>[
      <String, Object?>{
        'tag': 'gardening',
        'sources': <Object>[
          <String, Object?>{
            'relay': _relayUrl,
            'kind': 'observed',
            'score': 4.5,
          },
        ],
      },
    ],
    'peers': const <Object>[],
  };
}

Map<String, Object?> _coveragePayload() {
  return <String, Object?>{
    'totalFollows': 12,
    'reachableFollows': 10,
    'coverageRatio': 0.83,
    'perRelay': <Object>[
      <String, Object?>{
        'relayUrl': _relayUrl,
        'coveredCount': 7,
        'uniqueCount': 2,
      },
    ],
  };
}

void main() {
  group('RelayDetailModel.parse', () {
    test('composes the row, its tags, its coverage slice and its pressure',
        () {
      final RelayDetailModel? model = RelayDetailModel.parse(
        mapPayload: _mapPayload(),
        coveragePayload: _coveragePayload(),
        relayId: _relayUrl,
      );
      expect(model, isNotNull);
      expect(model!.url, _relayUrl);
      expect(model.connected, isTrue);
      expect(model.pinned, isTrue);
      expect(model.type, 'outbox');
      expect(model.maxLimit, 500);
      expect(model.maxSubscriptions, 20);
      expect(model.supportedNIPs, <int>[1, 11, 16]);
      expect(model.monitorTopics, <String>['gardening']);
      expect(model.peerVerdicts, <String, String>{'peer-a': 'healthy'});
      // The pressure state rides through, punished shape and all.
      expect(model.pressureReqPerSec, 0.5);
      expect(model.pressureFailures, 3);
      expect(model.pressurePunished, isTrue);
      // The coverage slice matches by URL.
      expect(model.coveredFollows, 7);
      expect(model.uniqueFollows, 2);
      // The tag source landed with its observed kind.
      expect(model.tags.length, 1);
      expect(model.tags.first.tag, 'gardening');
      expect(model.tags.first.kind, 'observed');
    });

    test('a relay absent from the map parses to null, not an empty row', () {
      final RelayDetailModel? model = RelayDetailModel.parse(
        mapPayload: _mapPayload(),
        coveragePayload: _coveragePayload(),
        relayId: 'wss://other.example',
      );
      expect(model, isNull);
    });

    test('missing facts mean not-fetched, not zero limits', () {
      final RelayDetailModel model = RelayDetailModel.parse(
        mapPayload: _mapPayload(facts: false),
        coveragePayload: _coveragePayload(),
        relayId: _relayUrl,
      )!;
      expect(model.maxLimit, isNull);
      expect(model.maxSubscriptions, isNull);
    });

    test('an absent pressure row reads as no pressure data', () {
      final RelayDetailModel model = RelayDetailModel.parse(
        mapPayload: _mapPayload(pressure: false),
        coveragePayload: _coveragePayload(),
        relayId: _relayUrl,
      )!;
      expect(model.pressureReqPerSec, isNull);
    });
  });

  testWidgets('the screen renders the composed sections',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      RelayDetailScreen(relayId: _relayUrl),
      responses: <String, Map<String, Object?>>{
        '${BackendEndpoints.relayModule}.${BackendEndpoints.relayMap}':
            _mapPayload(),
        '${BackendEndpoints.rendezvousModule}.${BackendEndpoints.rendezvousCoverageGet}':
            _coveragePayload(),
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();

    // The identity: the relay URL as the focal title, its badges beside it.
    expect(find.text(_relayUrl), findsOneWidget);
    expect(find.textContaining('pinned'), findsWidgets);
    // The pressure section: punished shape, named honestly.
    expect(find.text('Request pressure'), findsOneWidget);
    expect(find.textContaining('backing off'), findsOneWidget);
    // The coverage section with the unique-count line.
    expect(find.text('Coverage'), findsOneWidget);
    expect(find.textContaining('reachable only here'), findsOneWidget);
    // The NIP-11 facts: fetched shape.
    expect(find.text('Relay facts (NIP-11)'), findsOneWidget);
    expect(find.textContaining('largest page'), findsOneWidget);
    // The tags section with the observed kind.
    expect(find.text('Tags active on this relay'), findsOneWidget);
    expect(find.textContaining('gardening'), findsOneWidget);
    // The verdicts section.
    expect(find.text('Peer verdicts', skipOffstage: false), findsOneWidget);
    expect(find.textContaining('peer-a', skipOffstage: false), findsOneWidget);
  });

  testWidgets('a relay absent from the map reads as not found, not empty',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      RelayDetailScreen(relayId: 'wss://other.example'),
      responses: <String, Map<String, Object?>>{
        '${BackendEndpoints.relayModule}.${BackendEndpoints.relayMap}':
            _mapPayload(),
        '${BackendEndpoints.rendezvousModule}.${BackendEndpoints.rendezvousCoverageGet}':
            _coveragePayload(),
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();
    expect(find.text('This relay is not in the map right now.'),
        findsOneWidget);
  });
}
