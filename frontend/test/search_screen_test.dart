import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/modules/search/search_screen.dart';
import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

/// The unified search screen (user-search ticket 01): the one surface
/// over the search module's query op — people, tags and articles
/// sections from one response, scope chips intact. The wire shape is
/// what this pins: module "search", operation "query", the trimmed
/// query and the default limit in the payload, and each section
/// rendered under its header.
void main() {
  const String alicePubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  Future<List<EngineRequest>> pumpSearch(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const SearchScreen(),
      responses: <String, Map<String, Object?>>{
        'retention.interest.get': <String, Object?>{
          'rows': <Object?>[],
          'sources':
              'backend exact-tag registry plus live followed-author edges',
        },
        ...responses,
      },
      onSend: sent.add,
    );
    return sent;
  }

  testWidgets('a query runs search.query and renders all four sections', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = await pumpSearch(
      tester,
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        'search.query': <String, Object?>{
          'success': true,
          'people': <Object?>[
            <String, Object?>{
              'pubkey': alicePubkey,
              'name': 'Alice',
              'avatarUrl': '',
            },
          ],
          'posts': <Object?>[
            <String, Object?>{
              'id': 'post-1',
              'authorPubkey': alicePubkey,
              'content': 'Fungal networks exchange nutrients.',
              'tags': <String>['mycology'],
              'createdAt': 123,
            },
          ],
          'tags': <Object?>[
            <String, Object?>{'tag': 'mycology', 'count': 2},
          ],
          'articles': <Object?>[
            <String, Object?>{
              'authorPubkey': alicePubkey,
              'dTag': 'my-article',
              'title': 'Golang Basics',
            },
          ],
        },
      },
    );

    await tester.enterText(find.byType(TextField), 'myc');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle(const Duration(seconds: 1));

    final EngineRequest req = sent.firstWhere(
      (EngineRequest r) => r.module == 'search' && r.operation == 'query',
    );
    expect(req.payload['query'], 'myc');
    expect(req.payload['limit'], 40);

    expect(find.text('Alice'), findsOneWidget);
    expect(find.text('Follow'), findsOneWidget);
    expect(find.text('#mycology'), findsOneWidget);
    expect(find.text('Golang Basics'), findsOneWidget);
    expect(find.text('Fungal networks exchange nutrients.'), findsOneWidget);
  });

  testWidgets(
    'an empty local result offers the network ask (name-search broadcast)',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = await pumpSearch(
        tester,
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'success': true,
            'pubkey': 'localkey',
            'npub': 'npub1localidentity0000000000000000000000',
          },
          'follow.list': <String, Object?>{
            'success': true,
            'pubkeys': <String>[],
          },
          'search.query': <String, Object?>{
            'success': true,
            'people': <Object?>[],
            'tags': <Object?>[],
            'articles': <Object?>[],
          },
          'rendezvous.wantlist.broadcast': <String, Object?>{
            'success': true,
            'queryId': 'name-search:stranger',
            'handle': 'h1',
          },
        },
      );

      await tester.enterText(find.byType(TextField), 'stranger');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle(const Duration(seconds: 1));

      expect(find.text('Ask the network'), findsOneWidget);
      await tester.tap(find.text('Ask the network'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('Send this public request?'), findsOneWidget);

      // Refusal publishes nothing and does not even start a second local
      // query, so the empty-result state before the tap remains untouched.
      final int queriesBeforeNo = sent
          .where((r) => r.module == 'search')
          .length;
      await tester.tap(find.text('No'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(sent.where((r) => r.module == 'rendezvous'), isEmpty);
      expect(sent.where((r) => r.module == 'search').length, queriesBeforeNo);
      expect(find.text('Nothing found in your held data.'), findsOneWidget);

      // A refusal is not stored authorization: the next tap asks again.
      await tester.tap(find.text('Ask the network'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('Send this public request?'), findsOneWidget);
      await tester.tap(find.text('Yes'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      final EngineRequest broadcast = sent.firstWhere(
        (EngineRequest r) => r.module == 'rendezvous',
      );
      expect(broadcast.operation, 'wantlist.broadcast');
      expect(broadcast.payload['type'], 'name-search');
      expect(broadcast.payload['query'], 'stranger');
      final EngineRequest networkQuery = sent.lastWhere(
        (EngineRequest r) => r.module == 'search' && r.operation == 'query',
      );
      expect(networkQuery.payload['askNetwork'], isTrue);
      expect(find.text('Refresh local results'), findsOneWidget);

      final SharedPreferences prefs = await SharedPreferences.getInstance();
      expect(
        prefs.containsKey('network_ask_consent_given'),
        isFalse,
        reason: 'session consent never writes the retired persisted grant',
      );

      // This session's action-scoped affirmative applies to the next tap.
      await tester.tap(find.text('Ask the network'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('Send this public request?'), findsNothing);
      expect(sent.where((r) => r.module == 'rendezvous').length, 2);
    },
  );

  // The scope chips are an active control, not decoration (the code
  // review's worst finding: the chips toggled local state the query
  // never read). Toggling one re-runs the last query with the scopes
  // in the payload.
  testWidgets('scope chips re-run the query scoped to the selection', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = await pumpSearch(
      tester,
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        'search.query': <String, Object?>{
          'success': true,
          'people': <Object?>[
            <String, Object?>{
              'pubkey': alicePubkey,
              'name': 'Alice',
              'avatarUrl': '',
            },
          ],
          'tags': <Object?>[],
          'articles': <Object?>[],
        },
      },
    );

    await tester.enterText(find.byType(TextField), 'alice');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // The first query carries all four scopes.
    final EngineRequest first = sent.firstWhere(
      (EngineRequest r) => r.module == 'search' && r.operation == 'query',
    );
    expect(
      first.payload['scopes'],
      containsAll(<String>['people', 'posts', 'tags', 'articles']),
    );

    // Deselect People: the re-run carries only the rest.
    await tester.tap(find.text('People'));
    await tester.pumpAndSettle(const Duration(seconds: 1));
    final EngineRequest second = sent.lastWhere(
      (EngineRequest r) => r.module == 'search' && r.operation == 'query',
    );
    expect(second.payload['scopes'], isNot(contains('people')));
    expect(
      second.payload['scopes'],
      containsAll(<String>['posts', 'tags', 'articles']),
    );
    expect(second.payload['query'], 'alice');
  });

  // The full-npub short-circuit (the spec review's finding: pasting an
  // npub searched names instead of resolving the key). A query that IS
  // a key never runs search.query — it fires profile.fetch for the
  // decoded hex and pushes the profile screen.
  testWidgets('a full npub short-circuits to the profile flow', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = await pumpSearch(
      tester,
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        // go-nostr's reference vector (npub_test.dart): decodes to
        // 3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d.
        'profile.fetch': <String, Object?>{'success': true},
      },
    );

    await tester.enterText(
      find.byType(TextField),
      'npub180cvv07tjdrrgpa0j7j7tmnyl2yr6yr7l8j4s3evf6u64th6gkwsyjh6w6',
    );
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(
      sent.where((EngineRequest r) => r.module == 'search'),
      isEmpty,
      reason: 'a full npub never runs the name search',
    );
    final EngineRequest fetch = sent.firstWhere(
      (EngineRequest r) => r.module == 'profile' && r.operation == 'fetch',
    );
    expect(
      fetch.payload['pubkeys'],
      contains(
        '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d',
      ),
    );

    expect(
      find.byType(ProfileScreen),
      findsOneWidget,
      reason: 'the npub pushes the decoded key\'s profile',
    );
  });

  // The three row types must navigate, not dead-tap (the user's
  // live-test report: "when I click on something on the search it
  // does nothing"). The tag row was the concrete regression — no
  // onTap at all; the people and article rows push the profile and
  // article screens, which the navigation assertions pin from the
  // pushed screen being there after the tap.
  testWidgets('search result rows navigate on tap', (
    WidgetTester tester,
  ) async {
    await pumpSearch(
      tester,
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        'search.query': <String, Object?>{
          'success': true,
          'people': <Object?>[
            <String, Object?>{
              'pubkey': alicePubkey,
              'name': 'Alice',
              'avatarUrl': '',
            },
          ],
          'posts': <Object?>[
            <String, Object?>{
              'id': 'post-1',
              'authorPubkey': alicePubkey,
              'content': 'Fungal networks exchange nutrients.',
              'tags': <String>['mycology'],
              'createdAt': 123,
            },
          ],
          'tags': <Object?>[
            <String, Object?>{'tag': 'mycology', 'count': 2},
          ],
          'articles': <Object?>[
            <String, Object?>{
              'authorPubkey': alicePubkey,
              'dTag': 'my-article',
              'title': 'Golang Basics',
            },
          ],
        },
      },
    );

    await tester.enterText(find.byType(TextField), 'myc');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // A tag hit pushes the feed screen opened into that tag's slice.
    await tester.tap(find.text('#mycology'));
    await tester.pumpAndSettle();
    expect(find.byType(TwitterFeedScreen), findsOneWidget);

    // Back on the search screen: a person hit pushes the profile.
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Alice'));
    await tester.pumpAndSettle();
    expect(find.byType(ProfileScreen), findsOneWidget);

    // Back again: an article hit pushes the wiki article screen. The new
    // posts section made this row lazy-list content below the first viewport.
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('Golang Basics'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Golang Basics'));
    await tester.pumpAndSettle();
    expect(find.byType(WikiArticleScreen), findsOneWidget);
  });

  testWidgets(
    'merged tag hits use compact +N labels and disclose every member',
    (WidgetTester tester) async {
      await pumpSearch(
        tester,
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'success': true,
            'pubkey': 'localkey',
            'npub': 'npub1localidentity0000000000000000000000',
          },
          'follow.list': <String, Object?>{
            'success': true,
            'pubkeys': <String>[],
          },
          'search.query': <String, Object?>{
            'success': true,
            'people': <Object?>[],
            'posts': <Object?>[],
            'articles': <Object?>[],
            'tags': <Object?>[
              <String, Object?>{
                'tag': 'go',
                'count': 3,
                'members': <String>['go', 'golang', 'go-news'],
              },
            ],
          },
        },
      );
      await tester.enterText(find.byType(TextField), 'go');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle(const Duration(seconds: 1));

      expect(find.text('#go + #golang +1'), findsOneWidget);
      expect(find.text('#go-news'), findsNothing);
      await tester.tap(find.text('3 held posts'));
      await tester.pumpAndSettle();
      expect(find.text('#go'), findsOneWidget);
      expect(find.text('#golang'), findsOneWidget);
      expect(find.text('#go-news'), findsOneWidget);
    },
  );
}
