import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/aliases_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test(
    'overview retains provenance, original pairs, groups, and +N labels',
    () async {
      final Map<String, Object?> declaration = _declaration(
        id: 'event-b',
        state: 'pending',
        publication: 'received',
        tagA: 'Go-Lang',
        tagB: 'golang',
      );
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'rating.aliasOverview': <String, Object?>{
            'declarations': <Map<String, Object?>>[declaration],
            'suggestions': <Map<String, Object?>>[
              <String, Object?>{
                'tagA': 'Go-Lang',
                'tagB': 'golang',
                'declarationIds': <String>['event-b'],
                'strongestScore': 0.4,
                'declarerCount': 2,
                'latestAt': 1700000200,
                'declarations': <Map<String, Object?>>[declaration],
                'conflicts': <Object?>[],
                'resultingGroups': <Map<String, Object?>>[
                  _group(<String>[
                    'go',
                    'golang',
                    'go-news',
                  ], key: 'preview-key'),
                ],
                'wantTags': <String>['go', 'golang', 'go-news'],
              },
            ],
            'dismissed': <Object?>[],
            'groups': <Map<String, Object?>>[
              _group(<String>['go', 'golang', 'go-news'], key: 'group-key'),
            ],
            'withdrawals': <Map<String, Object?>>[
              <String, Object?>{
                'eventId': 'withdrawal-1',
                'originalEventId': 'event-b',
                'tagA': 'Go-Lang',
                'tagB': 'golang',
                'withdrawerPubkey':
                    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
                'createdAt': 1700000300,
                'publicationStatus': 'unpublished',
              },
            ],
          },
        },
      );
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final sub = container.listen(aliasOverviewProvider('go'), (_, _) {});
      addTearDown(sub.close);

      final AliasOverview overview = await container.read(
        aliasOverviewProvider('go').future,
      );
      final AliasDeclaration decoded = overview.declarations.single;
      expect(decoded.tagA, 'Go-Lang');
      expect(decoded.tagB, 'golang');
      expect(decoded.localState, 'pending');
      expect(decoded.received, isTrue);
      expect(decoded.aliasingScore, 0.4);
      expect(decoded.endpointScores, <String, double>{
        'Go-Lang': 0.8,
        'golang': 0.4,
      });
      expect(overview.pending.single.declarationIds, <String>['event-b']);
      expect(overview.withdrawals.single.publicationStatus, 'unpublished');
      expect(
        compactAliasLabel(overview.groups.single.members),
        '#go + #golang +1',
      );
      expect(
        compactAliasLabel(overview.groups.single.members, displayTag: 'golang'),
        '#golang',
      );
      expect(overview.groupFor('go-news')!.key, 'group-key');
    },
  );

  test(
    'preview and acceptance carry the same frozen IDs and group key',
    () async {
      final List<EngineRequest> requests = <EngineRequest>[];
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'rating.aliasPreview': <String, Object?>{
            'groups': <Map<String, Object?>>[
              _group(<String>['go', 'golang', 'go-news']),
            ],
            'conflicts': <Object?>[],
            'wantTags': <String>['go', 'golang', 'go-news'],
            'key': 'exact-group-key',
          },
          'rating.acceptAliases': <String, Object?>{
            'accepted': true,
            'conflicts': <Object?>[],
          },
        },
        onSend: requests.add,
      );
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      const AliasPreviewQuery query = AliasPreviewQuery(
        declarationIds: <String>['declaration-a', 'declaration-b'],
        pinnedTags: <String>['go'],
      );

      final sub = container.listen(aliasPreviewProvider(query), (_, _) {});
      addTearDown(sub.close);
      final AliasPreview preview = await container.read(
        aliasPreviewProvider(query).future,
      );
      expect(preview.key, 'exact-group-key');
      final AliasAcceptanceResult accepted = await acceptAliasDeclarations(
        engine,
        eventIds: query.declarationIds,
        pinnedTags: query.pinnedTags,
        confirmGroupKey: preview.key,
      );

      expect(accepted.accepted, isTrue);
      expect(_payload(requests[0], 'eventIds'), query.declarationIds);
      expect(_payload(requests[0], 'pinnedTags'), query.pinnedTags);
      expect(_payload(requests[1], 'confirmGroupKey'), 'exact-group-key');
      expect(_payload(requests[1], 'eventIds'), query.declarationIds);
      expect(requests.map((EngineRequest r) => r.operation), <String>[
        'aliasPreview',
        'acceptAliases',
      ]);
    },
  );

  test(
    'local decisions and removals never invoke a publication or trust write',
    () async {
      final List<EngineRequest> requests = <EngineRequest>[];
      final MockHyfaeEngine engine = MockHyfaeEngine(onSend: requests.add);

      await dismissAliasDeclarations(engine, <String>['event-a', 'event-b']);
      await undismissAliasPair(engine, 'go', 'golang');
      await removeAliasDeclarations(engine, <String>['event-a']);
      await restoreAliasDeclarations(engine, <String>['event-a']);
      await setAliasDisplay(engine, <String>['go', 'golang'], '');
      await setAliasDisplay(engine, <String>['go', 'golang'], 'golang');

      expect(
        requests.map((EngineRequest request) => request.operation),
        <String>[
          'dismissAliases',
          'undoDismissAlias',
          'removeAliases',
          'undoRemoveAliases',
          'setAliasDisplay',
          'setAliasDisplay',
        ],
      );
      expect(_payload(requests[0], 'eventIds'), <String>['event-a', 'event-b']);
      expect(_payload(requests[1], 'tagA'), 'go');
      expect(_payload(requests[1], 'tagB'), 'golang');
      expect(_payload(requests[4], 'displayTag'), '');
      expect(_payload(requests[5], 'displayTag'), 'golang');
      expect(
        requests.any(
          (EngineRequest request) =>
              request.operation == 'declareAlias' ||
              request.operation == 'withdrawAlias' ||
              request.operation == 'setTrust',
        ),
        isFalse,
      );
    },
  );

  test(
    'own declaration and withdrawal report unpublished state honestly',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'rating.declareAlias': <String, Object?>{'published': false},
          'rating.withdrawAlias': <String, Object?>{'published': true},
        },
      );
      expect((await declareAlias(engine, 'go', 'golang')).published, isFalse);
      expect(
        (await withdrawAliasDeclaration(engine, 'event-own')).published,
        isTrue,
      );
    },
  );

  test(
    'trust drilldown is merged once but literal per member and writes exactly',
    () async {
      final List<EngineRequest> requests = <EngineRequest>[];
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'rating.trust': <String, Object?>{'score': 0.75, 'found': true},
          'rating.trustForPerson': <String, Object?>{
            'trust': <String, Object?>{'go': 0.2},
          },
          'rating.setTrust': <String, Object?>{'score': 0.6},
        },
        onSend: requests.add,
      );
      final ProviderContainer container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      const String person =
          'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
      const AliasGroupTrustQuery query = AliasGroupTrustQuery(
        person: person,
        members: <String>['go', 'golang'],
      );

      final sub = container.listen(aliasGroupTrustProvider(query), (_, _) {});
      addTearDown(sub.close);
      final AliasGroupTrust trust = await container.read(
        aliasGroupTrustProvider(query).future,
      );
      expect(trust.aggregateScore, 0.75);
      expect(trust.aggregateFound, isTrue);
      expect(trust.members[0].score, 0.2);
      expect(trust.members[1].score, isNull);
      expect(requests[1].operation, 'trustForPerson');
      expect(_payload(requests[1], 'literal'), isTrue);

      await setLiteralAliasTrust(
        engine,
        person: person,
        tag: 'golang',
        score: 0.6,
      );
      expect(requests.last.operation, 'setTrust');
      expect(_payload(requests.last, 'tag'), 'golang');
      expect(_payload(requests.last, 'person'), person);
      expect(_payload(requests.last, 'score'), 0.6);
      expect(requests.last.payload.containsKey('members'), isFalse);
    },
  );
}

Map<String, Object?> _declaration({
  required String id,
  required String state,
  required String publication,
  String tagA = 'go',
  String tagB = 'golang',
}) => <String, Object?>{
  'eventId': id,
  'tagA': tagA,
  'tagB': tagB,
  'declarerPubkey':
      'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
  'createdAt': 1700000100,
  'localState': state,
  'publicationStatus': publication,
  'aliasingScore': 0.4,
  'endpointScores': <String, Object?>{tagA: 0.8, tagB: 0.4},
};

Map<String, Object?> _group(
  List<String> members, {
  String key = 'members-key',
}) => <String, Object?>{
  'members': members,
  'displayTag': null,
  'declarationIds': <String>['event-b'],
  'blockedTags': <String>[],
  'key': key,
};

Object? _payload(EngineRequest request, String key) {
  final Map<String, Object?> payload = request.payload;
  return payload[key];
}
