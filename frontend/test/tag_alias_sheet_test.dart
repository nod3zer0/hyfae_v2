import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/modules/twitter/widgets/tag_alias_sheet.dart';
import 'package:frontend/shared/providers/aliases_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const String person =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  testWidgets('acceptance uses the shown frozen IDs and confirmed preview', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 560));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: 'go')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': _overview(
          suggestions: <Map<String, Object?>>[_suggestion(declarers: 2)],
          declarations: <Map<String, Object?>>[_declaration(id: 'event-b')],
        ),
        'rating.aliasPreview': _preview().toMap(),
        'rating.acceptAliases': <String, Object?>{
          'accepted': true,
          'conflicts': <Object?>[],
        },
        'retention.interest.get': _activeInterests(),
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[],
          'blocked': <Object?>[],
        },
      },
      onSend: requests.add,
      appTheme: true,
    );
    await _settle(tester);

    expect(find.text('Do #go, #golang name the same topic?'), findsOneWidget);
    expect(find.textContaining('Every tag-scoped request'), findsOneWidget);
    expect(find.textContaining('#go, #golang, #go-news'), findsWidgets);
    expect(find.textContaining('2 declarers'), findsOneWidget);
    expect(tester.takeException(), isNull);

    final Finder accept = find.widgetWithText(
      FilledButton,
      'Accept presented declarations',
    );
    await _reveal(tester, accept);
    await tester.tap(accept);
    await _settle(tester);

    expect(_where(requests, 'acceptAliases'), hasLength(1));
    final int acceptIndex = requests.indexWhere(
      (EngineRequest request) => request.operation == 'acceptAliases',
    );
    final EngineRequest preview = requests
        .take(acceptIndex)
        .singleWhere(
          (EngineRequest request) => request.operation == 'aliasPreview',
        );
    final EngineRequest acceptRequest = requests[acceptIndex];
    expect(_payload(preview, 'eventIds'), <String>['event-b']);
    expect(_payload(acceptRequest, 'eventIds'), <String>['event-b']);
    expect(_payload(acceptRequest, 'confirmGroupKey'), 'exact-resulting-group');
    expect(_payload(acceptRequest, 'pinnedTags'), <String>[]);
    expect(_where(requests, 'declareAlias'), isEmpty);
    expect(_where(requests, 'setTrust'), isEmpty);
    expect(
      find.textContaining('accepted locally. Nothing was published'),
      findsOneWidget,
    );
  });

  testWidgets(
    'conflict pauses acceptance until its explicit unblock resolves',
    (WidgetTester tester) async {
      final List<EngineRequest> requests = <EngineRequest>[];
      final Map<String, Object?> conflictPreview = _preview(
        conflicts: <Map<String, Object?>>[
          <String, Object?>{'kind': 'block', 'tag': 'golang'},
        ],
      ).toMap();
      final Map<String, Map<String, Object?>> responses =
          <String, Map<String, Object?>>{
            'rating.aliasOverview': _overview(
              suggestions: <Map<String, Object?>>[_suggestion()],
              declarations: <Map<String, Object?>>[_declaration(id: 'event-b')],
            ),
            'rating.aliasPreview': conflictPreview,
            'retention.interest.get': _activeInterests(),
            'post.tagCounts': <String, Object?>{
              'tags': <Object?>[],
              'blocked': <String>['golang'],
            },
          };
      await pumpLocalizedApp(
        tester,
        const Scaffold(body: TagAliasSheet(seedTag: 'go')),
        responses: responses,
        onSend: (EngineRequest request) {
          requests.add(request);
          if (request.operation == 'unblockTag') {
            responses['rating.aliasPreview'] = _preview().toMap();
          }
        },
        appTheme: true,
      );
      await _settle(tester);

      FilledButton acceptButton() => tester.widget<FilledButton>(
        find.widgetWithText(FilledButton, 'Accept presented declarations'),
      );
      expect(acceptButton().onPressed, isNull);
      expect(_where(requests, 'acceptAliases'), isEmpty);
      expect(find.text('Unblock #golang'), findsOneWidget);
      await _reveal(tester, find.text('Unblock #golang'));
      await tester.tap(find.text('Unblock #golang'));
      await _settle(tester);
      expect(_only(requests, 'unblockTag').module, 'post');
      expect(_payload(_only(requests, 'unblockTag'), 'tag'), 'golang');
      expect(acceptButton().onPressed, isNotNull);
      expect(_where(requests, 'acceptAliases'), isEmpty);
    },
  );

  testWidgets('large group expands and trust writes only the literal member', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    const List<String> members = <String>[
      'go',
      'golang',
      'go-news',
      'golang-news',
    ];
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: 'go')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': _overview(
          declarations: <Map<String, Object?>>[
            _declaration(id: 'event-own', own: true, state: 'accepted'),
          ],
          groups: <Map<String, Object?>>[_group(members)],
        ),
        'rating.trust': <String, Object?>{'score': 0.75, 'found': true},
        'rating.trustForPerson': <String, Object?>{
          'trust': <String, Object?>{'go': 0.2},
        },
        'rating.setTrust': <String, Object?>{'score': 0.5},
        'retention.interest.get': _activeInterests(),
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[],
          'blocked': <Object?>[],
        },
      },
      onSend: requests.add,
      appTheme: true,
    );
    await _settle(tester);

    await _reveal(tester, find.text('Show all 4 members'));
    await tester.tap(find.text('Show all 4 members'));
    await _settle(tester);
    expect(find.textContaining('#go-news, #golang-news'), findsWidgets);

    final Finder personField = find.byKey(
      const PageStorageKey<String>('tag-alias-trust-person-input'),
      skipOffstage: false,
    );
    await tester.ensureVisible(personField);
    await tester.enterText(personField, person);
    await tester.pump();
    final Finder inspect = find.text(
      'Inspect member trust',
      skipOffstage: false,
    );
    final Finder overviewScroll = find.byKey(
      const PageStorageKey<String>('tag-alias-overview-scroll'),
    );
    final ScrollableState scrollable = tester.state<ScrollableState>(
      find
          .descendant(of: overviewScroll, matching: find.byType(Scrollable))
          .first,
    );
    final double beforeScroll = scrollable.position.pixels;
    await tester.drag(overviewScroll, const Offset(0, -400));
    await _settle(tester);
    expect(scrollable.position.pixels, greaterThan(beforeScroll));
    await tester.tap(inspect);
    await _settle(tester);

    expect(find.text('Merged aggregate read: 0.75'), findsOneWidget);
    expect(find.bySemanticsLabel('Set exact trust for #go'), findsOneWidget);
    expect(
      find.bySemanticsLabel('Set exact trust for #golang'),
      findsOneWidget,
    );
    expect(find.text('#go: 0.20'), findsOneWidget);
    expect(find.text('#golang: no literal trust evidence'), findsOneWidget);
    final EngineRequest literalRead = _only(requests, 'trustForPerson');
    expect(_payload(literalRead, 'literal'), isTrue);

    final Finder save = find.widgetWithText(
      OutlinedButton,
      'Save trust for #golang',
    );
    await tester.ensureVisible(save);
    await tester.tap(save);
    await _settle(tester);
    final EngineRequest write = _only(requests, 'setTrust');
    expect(_payload(write, 'tag'), 'golang');
    expect(_payload(write, 'person'), person);
    expect(_payload(write, 'score'), 0.5);
    expect(write.payload.containsKey('members'), isFalse);
  });

  testWidgets('confirmed group pin lists and writes every member', (
    WidgetTester tester,
  ) async {
    const List<String> members = <String>['go', 'golang', 'go-news'];
    final List<EngineRequest> requests = <EngineRequest>[];
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'rating.aliasOverview': _overview(
            groups: <Map<String, Object?>>[_group(members)],
          ),
          'retention.interest.get': _activeInterests(<String>['go']),
          'post.tagCounts': <String, Object?>{
            'tags': <Object?>[],
            'blocked': <Object?>[],
          },
        };
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: 'go')),
      responses: responses,
      onSend: (EngineRequest request) {
        requests.add(request);
        _handleActiveInterestWrite(request, responses);
      },
      appTheme: true,
    );
    await _settle(tester);

    final Finder pin = find.text('Pin and subscribe to all members');
    await _reveal(tester, pin);
    await tester.tap(pin);
    await _settle(tester);
    expect(
      find.text('Pin and subscribe to #go, #golang, #go-news?'),
      findsOneWidget,
    );
    expect(find.textContaining('Each listed literal member'), findsOneWidget);
    await tester.tap(
      find.widgetWithText(FilledButton, 'Pin and subscribe to all members'),
    );
    await _settle(tester);

    final List<EngineRequest> writes = _where(requests, 'interest.set');
    expect(writes, hasLength(2));
    expect(_payload(writes.first, 'tags'), <String>['go', 'golang']);
    expect(_payload(writes.last, 'tags'), members);
    expect(responses['retention.interest.get']!['rows'], hasLength(3));
  });

  testWidgets('dismissal is explicitly undoable without a new declaration', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: 'go')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': _overview(
          dismissed: <Map<String, Object?>>[_suggestion()],
          declarations: <Map<String, Object?>>[_declaration(id: 'event-b')],
        ),
        'retention.interest.get': _activeInterests(),
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[],
          'blocked': <Object?>[],
        },
      },
      onSend: requests.add,
      appTheme: true,
    );
    await _settle(tester);

    await _reveal(
      tester,
      find.widgetWithText(OutlinedButton, 'Undo dismissal'),
    );
    await tester.tap(find.widgetWithText(OutlinedButton, 'Undo dismissal'));
    await _settle(tester);
    expect(_only(requests, 'undoDismissAlias').module, 'rating');
    expect(_payload(_only(requests, 'undoDismissAlias'), 'tagA'), 'go');
    expect(_payload(_only(requests, 'undoDismissAlias'), 'tagB'), 'golang');
    expect(_where(requests, 'declareAlias'), isEmpty);
  });

  testWidgets('own withdrawal exposes honest unpublished publication state', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: 'go')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': _overview(
          declarations: <Map<String, Object?>>[
            _declaration(id: 'event-own', own: true, state: 'accepted'),
          ],
        ),
        'rating.withdrawAlias': <String, Object?>{'published': false},
        'retention.interest.get': _activeInterests(),
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[],
          'blocked': <Object?>[],
        },
      },
      onSend: requests.add,
      appTheme: true,
    );
    await _settle(tester);

    await _reveal(
      tester,
      find.widgetWithText(TextButton, 'Withdraw my declaration'),
    );
    await tester.tap(
      find.widgetWithText(TextButton, 'Withdraw my declaration'),
    );
    await _settle(tester);
    expect(
      find.textContaining('signs a new withdrawal referring'),
      findsOneWidget,
    );
    await tester.tap(
      find.widgetWithText(FilledButton, 'Withdraw my declaration'),
    );
    await _settle(tester);
    expect(_payload(_only(requests, 'withdrawAlias'), 'eventId'), 'event-own');
    expect(
      find.textContaining('publication failed. Raw history'),
      findsOneWidget,
    );
  });

  testWidgets(
    'relevant feed shows only one calm suggestion with Czech plurals',
    (WidgetTester tester) async {
      tester.platformDispatcher.localeTestValue = const Locale('cs');
      addTearDown(tester.platformDispatcher.clearLocaleTestValue);
      await pumpLocalizedApp(
        tester,
        const Scaffold(body: TagAliasSuggestionCard(tag: 'go')),
        responses: <String, Map<String, Object?>>{
          'rating.aliasOverview': _overview(
            suggestions: <Map<String, Object?>>[
              _suggestion(declarers: 2),
              _suggestion(tagA: 'rust', tagB: 'rust-lang', declarers: 3),
            ],
          ),
          'retention.interest.get': _activeInterests(),
        },
        appTheme: true,
      );
      await _settle(tester);

      expect(find.textContaining('2 deklaranti navrhují'), findsOneWidget);
      expect(find.textContaining('#rust'), findsNothing);
      expect(find.text('Spravovat aliasy'), findsOneWidget);
      await tester.tap(find.text('Spravovat aliasy'));
      await _settle(tester);
      expect(find.text('Aliasy pro #go'), findsOneWidget);
    },
  );

  testWidgets('overview error has readable retry at narrow width', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 600));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    final List<EngineRequest> requests = <EngineRequest>[];
    final Map<String, Map<String, Object?>> failures =
        <String, Map<String, Object?>>{
          'rating.aliasOverview': <String, Object?>{'message': 'offline'},
        };
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: 'go')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': _overview(),
        'retention.interest.get': _activeInterests(),
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[],
          'blocked': <Object?>[],
        },
      },
      failures: failures,
      onSend: requests.add,
      appTheme: true,
    );

    final ProviderContainer container = ProviderScope.containerOf(
      tester.element(find.byType(TagAliasSheet)),
    );
    await _settle(tester);
    final AsyncValue<AliasOverview> failedRead = container.read(
      aliasOverviewProvider('go'),
    );
    expect(failedRead.hasError, isTrue);
    expect(failedRead.error.toString(), contains('offline'));
    await tester.pump();

    final Finder errorText = find.textContaining('Could not load aliases:');
    expect(errorText, findsOneWidget);
    expect(find.bySemanticsLabel('Retry'), findsOneWidget);
    expect(tester.takeException(), isNull);

    final int initialOverviewRequests = _where(
      requests,
      'aliasOverview',
    ).length;
    expect(initialOverviewRequests, greaterThan(0));
    failures.remove('rating.aliasOverview');
    await tester.tap(find.text('Retry'));
    await _settle(tester);
    expect(
      container.read(aliasOverviewProvider('go')),
      isA<AsyncValue<AliasOverview>>().having(
        (AsyncValue<AliasOverview> value) => value.hasValue,
        'hasValue',
        isTrue,
      ),
    );
    await tester.pump();
    expect(
      find.textContaining('No declarations or accepted groups'),
      findsOneWidget,
    );
    expect(errorText, findsNothing);
    expect(
      _where(requests, 'aliasOverview').skip(initialOverviewRequests),
      hasLength(1),
      reason:
          'the visible Retry must trigger exactly one new aliasOverview request',
    );
    expect(tester.takeException(), isNull);
  });
}

Map<String, Object?> _activeInterests([List<String> tags = const <String>[]]) =>
    <String, Object?>{
      'rows': tags
          .map(
            (String tag) => <String, Object?>{
              'scope': 'exact-tag:$tag',
              'kind': 'exact-tag',
              'value': tag,
              'subscribed': true,
              'updatedAt': 1700000000,
              'lastActivity': 0,
            },
          )
          .toList(growable: false),
      'sources': 'backend exact-tag registry plus live followed-author edges',
    };

void _handleActiveInterestWrite(
  EngineRequest request,
  Map<String, Map<String, Object?>> responses,
) {
  if (request.module != 'retention' || request.operation != 'interest.set') {
    return;
  }
  final List<String> tags = List<Object?>.from(
    request.payload['tags'] as List<Object?>? ?? const <Object?>[],
  ).map((Object? tag) => tag.toString()).toList(growable: false);
  responses['retention.interest.set'] = <String, Object?>{
    'tags': tags,
    'planId': 'alias-widget-test-plan',
  };
  responses['retention.interest.get'] = _activeInterests(tags);
}

Future<void> _reveal(WidgetTester tester, Finder finder) async {
  const String region = 'tag-alias-overview-scroll';
  await tester.scrollUntilVisible(
    finder,
    _scrollTestStep,
    scrollable: find.descendant(
      of: find.byKey(PageStorageKey<String>(region)),
      matching: find.byWidgetPredicate(
        (Widget widget) =>
            widget is Scrollable && widget.restorationId == region,
      ),
    ),
  );
  await tester.pump();
}

const double _scrollTestStep = 100;

Future<void> _settle(WidgetTester tester) async {
  for (int index = 0; index < 12; index++) {
    await tester.pump(const Duration(milliseconds: 30));
  }
}

Map<String, Object?> _overview({
  List<Map<String, Object?>> suggestions = const <Map<String, Object?>>[],
  List<Map<String, Object?>> dismissed = const <Map<String, Object?>>[],
  List<Map<String, Object?>> groups = const <Map<String, Object?>>[],
  List<Map<String, Object?>> declarations = const <Map<String, Object?>>[],
}) => <String, Object?>{
  'declarations': declarations,
  'suggestions': suggestions,
  'dismissed': dismissed,
  'groups': groups,
  'withdrawals': <Object?>[],
};

Map<String, Object?> _suggestion({
  String tagA = 'go',
  String tagB = 'golang',
  int declarers = 1,
}) => <String, Object?>{
  'tagA': tagA,
  'tagB': tagB,
  'declarationIds': <String>['event-b'],
  'strongestScore': 0.4,
  'declarerCount': declarers,
  'latestAt': 1700000200,
  'declarations': <Map<String, Object?>>[_declaration(id: 'event-b')],
  'conflicts': <Object?>[],
  'resultingGroups': <Map<String, Object?>>[_preview().groups.single.toJson()],
  'wantTags': <String>['go', 'golang', 'go-news'],
};

Map<String, Object?> _declaration({
  required String id,
  bool own = false,
  String state = 'pending',
}) => <String, Object?>{
  'eventId': id,
  'tagA': 'go',
  'tagB': 'golang',
  'declarerPubkey':
      'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
  'createdAt': 1700000100,
  'localState': state,
  'publicationStatus': own ? 'published' : 'received',
  'aliasingScore': 0.4,
  'endpointScores': <String, Object?>{'go': 0.8, 'golang': 0.4},
};

class _PreviewFixture {
  const _PreviewFixture(this.groups, this.conflicts, this.wantTags, this.key);

  final List<_GroupFixture> groups;
  final List<Map<String, Object?>> conflicts;
  final List<String> wantTags;
  final String key;

  Map<String, Object?> toMap() => <String, Object?>{
    'groups': groups.map((_GroupFixture group) => group.toJson()).toList(),
    'conflicts': conflicts,
    'wantTags': wantTags,
    'key': key,
  };
}

class _GroupFixture {
  const _GroupFixture(this.members);

  final List<String> members;

  Map<String, Object?> toJson() => <String, Object?>{
    'members': members,
    'displayTag': null,
    'declarationIds': <String>['event-own'],
    'blockedTags': <String>[],
    'key': 'exact-resulting-group',
  };
}

_PreviewFixture _preview({
  List<Map<String, Object?>> conflicts = const <Map<String, Object?>>[],
}) => _PreviewFixture(
  const <_GroupFixture>[
    _GroupFixture(<String>['go', 'golang', 'go-news']),
  ],
  conflicts,
  const <String>['go', 'golang', 'go-news'],
  'exact-resulting-group',
);

Map<String, Object?> _group(List<String> members) => <String, Object?>{
  'members': members,
  'displayTag': null,
  'declarationIds': <String>['event-own', 'event-b'],
  'blockedTags': <String>[],
  'key': 'accepted-group',
};

List<EngineRequest> _where(List<EngineRequest> requests, String operation) =>
    requests
        .where((EngineRequest request) => request.operation == operation)
        .toList();

EngineRequest _only(List<EngineRequest> requests, String operation) =>
    _where(requests, operation).single;

Object? _payload(EngineRequest request, String key) {
  final Map<String, Object?> payload = request.payload;
  return payload[key];
}
