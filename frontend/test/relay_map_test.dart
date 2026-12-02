import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/relay_map_screen.dart';
import 'package:frontend/shared/providers/relay_map_provider.dart';
import 'package:frontend/shared/providers/tag_counts_provider.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

import 'localized_app_harness.dart';

/// Network-pooling ticket 06: the network-map surface — the honest scope
/// copy, the tag filter, the relay detail sheet's scope-honest verdict
/// framing, and the empty state.

Map<String, Object?> _mapFixture() => <String, Object?>{
  'self': <String, Object?>{
    'pubkey': 'selfpubkey',
    'publishTargets': <String>['wss://hub.example/'],
    'pins': <String>['wss://hub.example/'],
  },
  'relays': <Object?>[
    <String, Object?>{
      'id': 'wss://hub.example/',
      'type': 'outbox',
      'connected': true,
      'pinned': true,
      'alive': true,
      'latencyMs': 42,
      'subCount': 2,
      'congested': false,
      'wipedForMe': false,
      'facts': <String, Object?>{
        'maxSubscriptions': 12,
        'maxLimit': 400,
        'authRequired': false,
        'paymentRequired': true,
      },
      'peerVerdicts': <String, String>{'reporter-one': 'dead'},
    },
    <String, Object?>{
      'id': 'wss://quiet.example/',
      'type': 'temp',
      'connected': true,
      'pinned': false,
      'alive': true,
      'latencyMs': 0,
      'subCount': 0,
      'congested': true,
      'wipedForMe': false,
    },
  ],
  'tags': <Object?>[
    <String, Object?>{
      'tag': 'go',
      'sources': <Object?>[
        <String, Object?>{'relay': 'wss://hub.example/', 'kind': 'observed'},
      ],
    },
    <String, Object?>{
      'tag': 'nostr',
      'sources': <Object?>[
        <String, Object?>{
          'relay': 'wss://quiet.example/',
          'kind': 'adopted',
          'adoptedVia': 'monitor-one',
        },
      ],
    },
  ],
};

void main() {
  testWidgets('map renders the honest scope note and both relay tiles', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        appBar: AppBar(),
        body: const RelayMapView(),
      ),
      responses: <String, Map<String, Object?>>{'relay.map': _mapFixture()},
    );
    await tester.pumpAndSettle();

    expect(
      find.text('what this node knows about the Nostr network'),
      findsOneWidget,
      reason: 'the header states the scope: local truth, never a global claim',
    );
    expect(
      find.text('hub.example'),
      findsOneWidget,
      reason: 'the connected relay renders as a flat tile too',
    );
    expect(find.text('quiet.example'), findsOneWidget);
  });

  testWidgets('tag chip filters the relay set', (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        appBar: AppBar(),
        body: const RelayMapView(),
      ),
      responses: <String, Map<String, Object?>>{'relay.map': _mapFixture()},
    );
    await tester.pumpAndSettle();

    expect(find.text('hub.example'), findsOneWidget);
    expect(find.text('quiet.example'), findsOneWidget);

    await tester.tap(find.text('#nostr'));
    await tester.pumpAndSettle();

    expect(
      find.text('quiet.example'),
      findsOneWidget,
      reason: 'the adopted nostr relay stays',
    );
    expect(
      find.text('hub.example'),
      findsNothing,
      reason: 'the go-only relay is filtered out',
    );
  });

  testWidgets('relay sheet carries the scope-honest verdict framing', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        appBar: AppBar(),
        body: const RelayMapView(),
      ),
      responses: <String, Map<String, Object?>>{'relay.map': _mapFixture()},
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('hub.example'));
    await tester.pumpAndSettle();

    // The sheet is a scroll-controlled list: the verdicts section sits
    // below the initial fold, so scroll it into view the way a reader
    // would.
    await tester.drag(find.text('state'), const Offset(0, -400));
    await tester.pumpAndSettle();

    expect(find.text('peer verdicts'), findsOneWidget);
    expect(
      find.text(
        "each verdict is that reporter's own observation — never a global claim",
      ),
      findsOneWidget,
      reason:
          'a peer verdict is the reporter'
          's observation, never a global claim',
    );
    expect(find.text('dead'), findsOneWidget);
    expect(
      find.text('payment required'),
      findsOneWidget,
      reason: 'NIP-11 facts are surfaced',
    );
  });

  testWidgets('unconnected relays stay off the live map', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        appBar: AppBar(),
        body: const RelayMapView(),
      ),
      responses: <String, Map<String, Object?>>{
        'relay.map': <String, Object?>{
          'self': <String, Object?>{},
          'relays': <Object?>[
            <String, Object?>{
              'id': 'wss://offline.example/',
              'type': 'temp',
              'connected': false,
              'pinned': false,
              'alive': false,
              'latencyMs': 0,
              'subCount': 0,
              'congested': false,
              'wipedForMe': false,
            },
          ],
          'tags': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('offline.example'), findsNothing);
    expect(
      find.text(
        'Nothing known yet — relays appear as this node observes or adopts them.',
      ),
      findsOneWidget,
      reason: 'with no live relays the map is empty, not a frozen inventory',
    );
  });

  testWidgets('empty state is honest, not an error', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        appBar: AppBar(),
        body: const RelayMapView(),
      ),
      responses: <String, Map<String, Object?>>{
        'relay.map': <String, Object?>{
          'self': <String, Object?>{},
          'relays': <Object?>[],
          'tags': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(
      find.text(
        'Nothing known yet — relays appear as this node observes or adopts them.',
      ),
      findsOneWidget,
    );
  });

  test('provider decodes relay.map payload', () async {
    // Covered end-to-end by the widget tests above through the mock
    // engine; this assertion pins model decode directly for
    // fields UI does not render (publishTargets, pins).
    final model = RelayMapModel.fromJson(_mapFixture());
    expect(model.publishTargets, <String>['wss://hub.example/']);
    expect(model.pins, <String>['wss://hub.example/']);
    expect(model.relays.first.maxSubscriptions, 12);
    expect(model.relays.first.paymentRequired, true);
    expect(model.relays.first.authRequired, false);
    expect(model.relays.last.congested, true);
    expect(model.tags.last.sources.first.kind, 'adopted');
    expect(model.tags.last.sources.first.adoptedVia, 'monitor-one');
  });

  test('held census tags join the atlas chips; blocked rows stay out', () {
    final RelayMapModel model = RelayMapModel.fromJson(_mapFixture());
    final List<TagCountView> census = <TagCountView>[
      for (int i = 0; i < 12; i++) TagCountView(tag: 'held-$i', count: 12 - i),
      TagCountView(tag: 'go', count: 3),
      TagCountView(tag: 'blocked-tag', count: 4, blocked: true),
    ];
    final List<String> chips = relayMapTagChips(model, census);
    expect(chips.take(2), <String>['go', 'nostr']);
    expect(
      chips.contains('held-11'),
      isTrue,
      reason: 'the last held tag is represented, not sliced off',
    );
    expect(chips.where((String t) => t.startsWith('held-')).length, 12);
    expect(chips.contains('blocked-tag'), isFalse);
  });

  testWidgets('the rail renders held census tags beyond the atlas', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        appBar: AppBar(),
        body: const RelayMapView(),
      ),
      responses: <String, Map<String, Object?>>{
        'relay.map': _mapFixture(),
        'post.tagCounts': <String, Object?>{
          'tags': <Object>[
            for (int i = 0; i < 12; i++)
              <String, Object?>{'tag': 'held-$i', 'count': 12 - i},
            <String, Object?>{
              'tag': 'blocked-tag',
              'count': 4,
              'blocked': true,
            },
          ],
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('#held-0', skipOffstage: false), findsOneWidget);
    // The rail is a real scrollable, so the last held tag is reachable
    // — represented and reachable, never sliced off by the viewport.
    await tester.drag(
      find.text('#held-0', skipOffstage: false),
      const Offset(-1200, 0),
    );
    await tester.pumpAndSettle();
    expect(find.text('#held-11', skipOffstage: false), findsOneWidget);
    expect(find.text('#blocked-tag', skipOffstage: false), findsNothing);
  });
}

// Silence the unused-import lint when only some helpers of the harness
// are consumed by a given build of this file.
// ignore: unused_element
final List<HyfaeEngine> _keepAlive = <HyfaeEngine>[];
