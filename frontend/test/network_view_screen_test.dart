// The Network view screen (network-view ticket 11): the painted coverage
// map plus the four evidence sections, pumped over the mock engine with
// every op the screen reads canned. The assertions are the screen's
// honesty rules, tested: covered subjects render claimant NAMES (never
// raw hex), presence renders as an age through the shared seam, empty is
// a real day-zero state on every section, and a failed read keeps its
// words on the text tier with a way back.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/network/coverage_map.dart';
import 'package:frontend/modules/network/network_view_screen.dart';
import 'package:frontend/modules/profile/network_graph_provider.dart';
import 'package:frontend/shared/providers/net_state_provider.dart';
import 'package:frontend/shared/providers/notice_coverage_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String _self =
    '11c8b3a6f42e5d0a9b7c3e1f5d8a204c6e9b7a3f1d5c8e0b2a4f6d8c0e1a3b57';
const String _alice =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const String _bo =
    'f0e1d2c3b4a5968700fff0e1d2c3b4a5968700fff0e1d2c3b4a5968700fff0e1d2';

Map<String, Object?> _graphFixture() => <String, Object?>{
  'self': _self,
  'people': <Object?>[
    <String, Object?>{
      'pubkey': _alice,
      'name': 'Marta Vosahlova',
      'followed': true,
      'follower': false,
      'trust': 0.72,
      'trustFound': true,
      'trustTags': <String, Object?>{},
      'agreement': 0.0,
      'agreementFound': false,
    },
  ],
  'follows': <Object?>[],
  'relays': <Object?>[
    <String, Object?>{
      'url': 'wss://shared-relay.example',
      'kind': 'outbox',
      'users': <String>[_alice],
    },
    <String, Object?>{
      'url': 'wss://inbox-relay.example',
      'kind': 'inbox',
      'users': <String>[_alice],
    },
  ],
  'selfRelays': <Object?>[
    <String, Object?>{
      'url': 'wss://seed.hyfae.example',
      'kind': 'general',
      'disabled': true,
    },
  ],
};

Map<String, Object?> _netStateFixture() => <String, Object?>{
  'reading': <String, Object?>{
    'relays': <Object?>[
      <String, Object?>{
        'relay': 'wss://shared-relay.example',
        'relayType': 'outbox',
        'connected': true,
        'alive': true,
        'userDisabled': false,
        'subscriptions': 3,
        'latencyMs': 41,
        'congested': false,
        'wipedForMe': false,
        'usefulness': 2.5,
      },
      <String, Object?>{
        'relay': 'wss://sick-relay.example',
        'relayType': 'temp',
        'connected': true,
        'alive': false,
        'userDisabled': false,
        'degraded': true,
        'subscriptions': 1,
        'latencyMs': 900,
        'lastError': 'dial timeout',
      },
    ],
  },
  'providing': <String, Object?>{},
  'indexing': <String, Object?>{},
};

Map<String, Object?> _coverageGetFixture() => <String, Object?>{
  'totalFollows': 1,
  'reachableFollows': 1,
  'coverageRatio': 1.0,
  'perRelay': <Object?>[
    <String, Object?>{
      'relayUrl': 'wss://shared-relay.example',
      'coveredCount': 1,
      'uniqueCount': 1,
    },
  ],
};

Map<String, Object?> _noticeFixture() => <String, Object?>{
  'entries': <Object?>[
    <String, Object?>{
      'subjectType': 'tag',
      'subjectId': 'mycology',
      'claimants': <Object?>[
        <String, Object?>{
          'pubkey': _bo,
          'name': 'Bo the Forwarder',
          'relayIds': <String>['wss://shared-relay.example'],
          'presenceAgeSeconds': 120,
        },
      ],
    },
    <String, Object?>{
      'subjectType': 'author',
      'subjectId': _alice,
      'subjectName': 'Marta Vosahlova',
      'claimants': <Object?>[
        <String, Object?>{
          'pubkey': _bo,
          'name': 'Bo the Forwarder',
          'relayIds': <String>['wss://shared-relay.example'],
          'presenceAgeSeconds': 120,
        },
      ],
    },
  ],
};

Map<String, Object?> _relayMapFixture() => <String, Object?>{
  'self': <String, Object?>{'pubkey': _self},
  'relays': <Object?>[],
  'tags': <Object?>[
    <String, Object?>{
      'tag': 'mycology',
      'sources': <Object?>[
        <String, Object?>{
          'relay': 'wss://shared-relay.example',
          'kind': 'observed',
        },
        <String, Object?>{
          'relay': 'wss://quiet-relay.example',
          'kind': 'adopted',
          'adoptedVia': _bo,
        },
      ],
    },
  ],
};

Map<String, Map<String, Object?>> _responses({
  Map<String, Map<String, Object?>> overrides =
      const <String, Map<String, Object?>>{},
}) => <String, Map<String, Object?>>{
  'rendezvous.graph': _graphFixture(),
  'net.state': _netStateFixture(),
  'rendezvous.coverage.get': _coverageGetFixture(),
  'rendezvous.noticeCoverage': _noticeFixture(),
  'relay.map': _relayMapFixture(),
}..addAll(overrides);

Future<AppLocalizations> _pump(
  WidgetTester tester, {
  Map<String, Map<String, Object?>> overrides =
      const <String, Map<String, Object?>>{},
  Map<String, Map<String, Object?>> failures =
      const <String, Map<String, Object?>>{},
  List<String>? sentOps,
}) async {
  final AppLocalizations l10n = await AppLocalizations.delegate.load(
    const Locale('en'),
  );
  await pumpLocalizedApp(
    tester,
    const NetworkViewScreen(),
    responses: _responses(overrides: overrides),
    failures: failures,
    appTheme: true,
    onSend: sentOps == null
        ? null
        : (EngineRequest request) =>
              sentOps.add('${request.module}.${request.operation}'),
  );
  await tester.pumpAndSettle();
  return l10n;
}

void main() {
  testWidgets('populated: relays with health, authors, subjects, tags', (
    tester,
  ) async {
    // Tall on purpose: the painted map plus four evidence sections exceed
    // the phone-height default, and a lazy ListView never BUILDS below the
    // fold - an off-screen assertion is no assertion.
    await tester.binding.setSurfaceSize(const Size(390, 2400));
    addTearDown(() {
      tester.binding.setSurfaceSize(null);
    });
    final List<String> sentOps = <String>[];
    final AppLocalizations l10n = await _pump(tester, sentOps: sentOps);

    // The forwarding layer's op actually went out over the wire pair the
    // contract declares.
    expect(sentOps, contains('rendezvous.noticeCoverage'));

    // Relays held: the connected relay reads connected with its coverage
    // figure; the degraded one reads unhealthy with its error as content.
    expect(find.text('wss://shared-relay.example'), findsOneWidget);
    expect(
      find.textContaining(l10n.diagnosticsNetworkStatusConnected),
      findsWidgets,
    );
    expect(find.textContaining('covers 1 of your follows'), findsOneWidget);
    expect(find.textContaining('unhealthy'), findsOneWidget);
    expect(find.textContaining('dial timeout'), findsOneWidget);
    // The user's own disabled relay stays visible so the verdict stays
    // undoable - and it is named whose act the off state was.
    expect(find.text('wss://seed.hyfae.example'), findsOneWidget);
    expect(
      find.textContaining(l10n.diagnosticsNetworkStatusDisabled),
      findsOneWidget,
    );

    // Authors: the honest verb. Marta advertises two relays; the row says
    // advertise, never "publishes" (delivery is the relays section's
    // backend-computed number).
    expect(find.text('Marta Vosahlova'), findsWidgets);
    expect(
      find.textContaining('advertises shared-relay.example'),
      findsOneWidget,
    );

    // Covered subjects: the claimant renders under their NAME, the
    // presence under its age through the shared seam, and the subject
    // under its forwarder count.
    expect(find.text('#mycology'), findsWidgets);
    // The claimant row is one line: name, relay targets, then the age
    // widget beside it - so the name is matched within its line.
    expect(find.textContaining('Bo the Forwarder'), findsWidgets);
    expect(
      find.textContaining('notices via shared-relay.example'),
      findsWidgets,
    );
    expect(find.textContaining('2 minutes ago'), findsWidgets);
    expect(find.text('1 forwarder'), findsWidgets);

    // No raw 64-hex blob anywhere: every identity renders short.
    expect(find.textContaining(_alice), findsNothing);
    expect(find.textContaining(_bo), findsNothing);

    // Tag evidence with its provenance distinction, verbatim from the
    // atlas: observed vs adopted-via.
    expect(
      find.textContaining('shared-relay.example · observed'),
      findsOneWidget,
    );
    expect(
      find.textContaining('quiet-relay.example · adopted via f0e1d2c3'),
      findsOneWidget,
    );

    // The painted map is on screen and laid out.
    expect(find.byKey(const Key('network-coverage-map')), findsOneWidget);
    // The painted hubs are clickable: the hit test resolves a hub tap
    // to its relay (the clickability report). The hub rects derive from
    // the painter's own layout, so a tap cannot land on a rect nothing
    // painted; the routing itself is the GestureDetector in the screen.
    final CoverageMapPainter painter = CoverageMapPainter(
      model: buildCoverageMapModel(
        graph: NetworkGraphController.parseForTest(_graphFixture()),
        netState: NetStateSnapshot.parseForTest(_netStateFixture()),
        notice: NoticeCoverage.parse(_noticeFixture()),
        l10n: l10n,
        languageCode: 'en',
      ),
      width: 390,
    );
    expect(
      painter.hitRelay(painter.hubCenter(0)),
      0,
      reason: 'a hub tap must resolve to its relay',
    );
    expect(
      painter.hitRelay(const Offset(2, 2)),
      isNull,
      reason: 'a tap off every hub must not route',
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('day-zero: every section names its own empty state', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 1200));
    addTearDown(() {
      tester.binding.setSurfaceSize(null);
    });
    final AppLocalizations l10n = await _pump(
      tester,
      overrides: <String, Map<String, Object?>>{
        'rendezvous.graph': <String, Object?>{
          'self': _self,
          'people': <Object?>[],
          'follows': <Object?>[],
          'relays': <Object?>[],
          'selfRelays': <Object?>[],
        },
        'net.state': <String, Object?>{
          'reading': <String, Object?>{'relays': <Object?>[]},
          'providing': <String, Object?>{},
          'indexing': <String, Object?>{},
        },
        'rendezvous.coverage.get': <String, Object?>{
          'totalFollows': 0,
          'reachableFollows': 0,
          'coverageRatio': 0.0,
          'perRelay': <Object?>[],
        },
        'rendezvous.noticeCoverage': <String, Object?>{'entries': <Object?>[]},
        'relay.map': <String, Object?>{
          'self': <String, Object?>{'pubkey': _self},
          'relays': <Object?>[],
          'tags': <Object?>[],
        },
      },
    );
    // Day-zero is a real state, named on every section - not a blank
    // canvas and not zeros that read as activity.
    expect(find.text(l10n.networkCoverageMapEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageRelayEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageAuthorsEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageSubjectsEmpty), findsOneWidget);
    expect(find.text(l10n.networkCoverageTagsEmpty), findsOneWidget);
    // And the map canvas is NOT drawn over an empty model - the empty
    // sentence replaced it.
    expect(find.byKey(const Key('network-coverage-map')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a failed forwarding-layer read keeps words on the text tier', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 1200));
    addTearDown(() {
      tester.binding.setSurfaceSize(null);
    });
    // A failure is keyed in the mock's failures map - the same payload
    // passed as a response would BE a valid (if empty) answer, which is
    // exactly the distinction the error branch exists to keep visible.
    final AppLocalizations l10n = await _pump(
      tester,
      failures: <String, Map<String, Object?>>{
        'rendezvous.noticeCoverage': <String, Object?>{
          'message': 'no network view',
        },
      },
    );
    // The error sentence is the one thing this branch must be readable;
    // it is content tier, and the retry is a real ask. It appears twice by
    // design: the map composes the notice read, and the subjects section
    // reads it directly - both speak the failure, neither blames the user.
    expect(
      find.text(l10n.networkCoverageLoadFailed('Exception: no network view')),
      findsNWidgets(2),
    );
    expect(find.text(l10n.nodeStatusRetry), findsWidgets);
    // The rest of the screen still renders - one failed read is not a
    // failed screen.
    expect(find.text('wss://shared-relay.example'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a later poll error keeps the painted map painted', (
    tester,
  ) async {
    // The "chart goes missing after a few seconds" report: the map card
    // composes three providers, two of which poll on their own cadences
    // (net.state 45s, noticeCoverage 30s). Once the map has painted from
    // good answers, a poll tick that fails must render the LAST GOOD
    // set — not tear the canvas down into the error row. The mock's
    // failure map is the caller's own map (passed by reference), so the
    // test flips the answer between poll ticks.
    final Map<String, Map<String, Object?>> failures =
        <String, Map<String, Object?>>{};
    await tester.binding.setSurfaceSize(const Size(390, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final AppLocalizations l10n = await _pump(tester, failures: failures);
    final Key mapKey = const Key('network-coverage-map');
    expect(find.byKey(mapKey), findsOneWidget);

    // From here the notice-coverage read fails (the relay refused, the
    // engine congested — the session shape the report came from). The
    // next poll tick lands the error; the card keeps painting.
    failures['rendezvous.noticeCoverage'] = <String, Object?>{
      'message': 'no network view',
    };
    // Past the poll timer (fake clock), plus settle turns for the
    // refetch and the rebuild.
    await tester.pump(noticeCoverageRefresh);
    await tester.pump();
    expect(
      find.byKey(mapKey),
      findsOneWidget,
      reason: 'a poll tick that failed must not blank a painted map',
    );
    expect(
      find.text(l10n.networkCoverageLoadFailed('Exception: no network view')),
      findsOneWidget,
      reason:
          'the subjects section reads the failed provider directly, so its '
          'error row is the honest state there — but the map card holds',
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('large tag sets build fifty rows at a time and stay reachable', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 1200));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final relayMap = _relayMapFixture();
    relayMap['tags'] = <Object?>[
      for (int index = 0; index < 120; index++)
        <String, Object?>{
          'tag': 'tag-${index.toString().padLeft(3, '0')}',
          'sources': <Object?>[],
        },
    ];
    final l10n = await _pump(
      tester,
      overrides: <String, Map<String, Object?>>{'relay.map': relayMap},
    );
    await tester.scrollUntilVisible(
      find.text(l10n.networkCoverageTagsTitle),
      250,
    );
    await tester.pump();

    expect(find.text('#tag-000'), findsOneWidget);
    expect(find.text('#tag-049'), findsOneWidget);
    expect(find.text('#tag-050'), findsNothing);
    final firstPage = find.text(l10n.networkCoverageShowMore(70));
    expect(firstPage, findsOneWidget);
    await tester.drag(find.byType(ListView), const Offset(0, -400));
    await tester.pumpAndSettle();
    await tester.tap(firstPage);
    await tester.pumpAndSettle();

    expect(find.text('#tag-099'), findsOneWidget);
    expect(find.text('#tag-100'), findsNothing);
    final secondPage = find.text(l10n.networkCoverageShowMore(20));
    await tester.ensureVisible(secondPage);
    await tester.pumpAndSettle();
    await tester.tap(secondPage);
    await tester.pumpAndSettle();

    expect(find.text('#tag-119'), findsOneWidget);
    expect(find.textContaining('Show more ('), findsNothing);
    expect(tester.takeException(), isNull);
  });

  group('the joined map model', () {
    test(
      'joins outbox advertisement edges and claimant forwarding edges',
      () async {
        final AppLocalizations l10n = await AppLocalizations.delegate.load(
          const Locale('en'),
        );
        final CoverageMapModel model = buildCoverageMapModel(
          graph: NetworkGraphController.parseForTest(_graphFixture()),
          netState: NetStateSnapshot.parseForTest(_netStateFixture()),
          notice: NoticeCoverage.parse(_noticeFixture()),
          l10n: l10n,
          languageCode: 'en',
        );
        // Relay hubs: the held connected one, the degraded one, the node's
        // own disabled relay, and the advertised inbox relay - deduped, so
        // shared-relay.example appears once.
        expect(
          model.relays.map((CoverageMapRelay r) => r.label).toList(),
          <String>[
            'shared-relay.example',
            'sick-relay.example',
            'seed.hyfae.example',
            'inbox-relay.example',
          ],
        );
        expect(model.relays[0].state, CoverageRelayState.serving);
        expect(model.relays[1].state, CoverageRelayState.degraded);
        expect(model.relays[2].state, CoverageRelayState.off);
        expect(
          model.relays.map((CoverageMapRelay r) => r.relayType).toList(),
          <String>['outbox', 'temp', 'general', 'inbox'],
        );
        // The inbox-only relay is known, not connected: no invented health.
        expect(model.relays[3].state, CoverageRelayState.idle);
        // One followed author first; Bo (a claimant, not followed) is added
        // by the forwarding join below.
        expect(model.people.first.label, 'Marta Vosahlova');
        expect(
          model.people.first.presenceLabel,
          isNull,
          reason:
              'a followed author with no presence edition gets no liveness '
              'claim - the age display never fabricates one',
        );
        // Two covered subjects, each forwarded by Bo; Bo is not followed,
        // so the model adds him as a person node with his presence age.
        expect(model.subjects, hasLength(2));
        expect(model.forwardEdges, hasLength(2));
        expect(model.people, hasLength(2));
        expect(model.people.last.label, 'Bo the Forwarder');
        expect(model.people.last.presenceLabel, isNotNull);
        // Forwarding edges point at the right subject rows.
        expect(model.forwardEdges.map(((int, int) e) => e.$2).toSet(), <int>{
          0,
          1,
        });
      },
    );

    test('large models bound paint work and discard only hidden edges', () {
      final model = CoverageMapModel(
        relays: List<CoverageMapRelay>.generate(
          200,
          (index) => CoverageMapRelay(
            label: 'relay-$index',
            state: CoverageRelayState.idle,
            url: 'wss://relay-$index.example',
          ),
        ),
        people: List<CoverageMapPerson>.generate(
          200,
          (index) => CoverageMapPerson(label: 'person-$index'),
        ),
        subjects: List<CoverageMapSubject>.generate(
          200,
          (index) =>
              CoverageMapSubject(label: '#tag-$index', caption: '1 forwarder'),
        ),
        outboxEdges: const <(int, int)>[(0, 0), (19, 19), (20, 20), (199, 199)],
        forwardEdges: const <(int, int)>[
          (0, 0),
          (19, 19),
          (20, 20),
          (199, 199),
        ],
      );

      final bounded = model.bounded();
      expect(bounded.relays, hasLength(20));
      expect(bounded.people, hasLength(20));
      expect(bounded.subjects, hasLength(20));
      expect(bounded.totalRelays, 200);
      expect(bounded.totalPeople, 200);
      expect(bounded.totalSubjects, 200);
      expect(bounded.omittedNodeCount, 540);
      expect(bounded.outboxEdges, const <(int, int)>[(0, 0), (19, 19)]);
      expect(bounded.forwardEdges, const <(int, int)>[(0, 0), (19, 19)]);
      final painter = CoverageMapPainter(model: bounded, width: 390);
      expect(painter.canvasSize.height, lessThan(2500));
    });
  });
}
