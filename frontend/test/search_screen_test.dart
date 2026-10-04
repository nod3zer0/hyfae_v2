import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/modules/search/search_screen.dart';
import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// The unified search screen (user-search ticket 01): the one surface
/// over the search module's query op — people, tags and articles
/// sections from one response, scope chips intact. The wire shape is
/// what this pins: module "search", operation "query", the trimmed
/// query and the default limit in the payload, and each section
/// rendered under its header.
void main() {
  const String alicePubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Future<List<EngineRequest>> pumpSearch(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: responses,
      onSend: sent.add,
    );
    await engine.initialize();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [engineProvider.overrideWithValue(engine)],
        child: const MaterialApp(home: SearchScreen()),
      ),
    );
    return sent;
  }

  testWidgets(
      'a query runs search.query and renders the three sections',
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
          'people': <Object?>[
            <String, Object?>{
              'pubkey': alicePubkey,
              'name': 'Alice',
              'avatarUrl': '',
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
        (EngineRequest r) => r.module == 'search' && r.operation == 'query');
    expect(req.payload['query'], 'myc');
    expect(req.payload['limit'], 40);

    expect(find.text('Alice'), findsOneWidget);
    expect(find.text('Follow'), findsOneWidget);
    expect(find.text('#mycology'), findsOneWidget);
    expect(find.text('Golang Basics'), findsOneWidget);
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

    final EngineRequest broadcast = sent.firstWhere(
        (EngineRequest r) => r.module == 'rendezvous');
    expect(broadcast.operation, 'wantlist.broadcast');
    expect(broadcast.payload['type'], 'name-search');
    expect(broadcast.payload['query'], 'stranger');
  });

  // The three row types must navigate, not dead-tap (the user's
  // live-test report: "when I click on something on the search it
  // does nothing"). The tag row was the concrete regression — no
  // onTap at all; the people and article rows push the profile and
  // article screens, which the navigation assertions pin from the
  // pushed screen being there after the tap.
  testWidgets('search result rows navigate on tap', (WidgetTester tester) async {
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

    // Back again: an article hit pushes the wiki article screen.
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Golang Basics'));
    await tester.pumpAndSettle();
    expect(find.byType(WikiArticleScreen), findsOneWidget);
  });
}
