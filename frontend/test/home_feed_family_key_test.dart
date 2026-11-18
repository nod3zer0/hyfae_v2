// The Home slice's family key must be STRUCTURAL, not list identity.
//
// The multi-tag family used to be keyed by the raw List the screen
// rebuilds every frame, so every rebuild minted a new provider: one
// more engine request, response, rebuild, new list, new provider,
// forever. The integration-test screenshot pass caught it (an eternally
// empty Home, requests in a endless drip); this pins it where the
// normal suite runs. The bug only bit WITH subscriptions — every
// existing widget test pumped Home with none, where Home collapses to
// All and the family is never watched.
//
// Bounded pumps, not pumpAndSettle: pre-fix the feed never settles, and
// a guard that hangs for ten minutes on regression is not a guard.
import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _postRow(String id) => <String, Object?>{
  'note': <String, Object?>{
    'ID': id,
    'Content': 'home slice row $id',
    'Tags': <String>['mycology'],
    'lang': 'en',
    'Author': <String, Object?>{
      'Node': <String, Object?>{
        'Pubkey': _authorPubkey,
        'Name': 'named home author',
      },
    },
    'Timestamp': '2026-01-01T00:00:00Z',
  },
  'repostCount': 0,
  'repostedBySelf': false,
  'numRaters': 0,
  'avgQuality': 0.5,
  'avgAgreement': 0.5,
};

void main() {
  testWidgets(
    'Home with subscriptions asks the engine for its page exactly once',
    (WidgetTester tester) async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      });
      final List<String> feedRequests = <String>[];
      await tester.binding.setSurfaceSize(const Size(400, 2000));
      await pumpLocalizedApp(
        tester,
        const TwitterFeedScreen(),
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
          'post.feed': <String, Object?>{
            'posts': <Object>[_postRow('a'), _postRow('b')],
          },
        },
        onSend: (EngineRequest request) {
          // Count only the FAMILY's asks: the plain-All provider also
          // reads post.feed (once, before the pins land and Home
          // switches to the family), and that request is legitimate.
          // The family's requests are the ones with a tag set.
          if (request.module == 'post' &&
              request.operation == 'feed' &&
              (request.payload['tags'] as List?)?.isNotEmpty == true) {
            feedRequests.add('post.feed');
          }
        },
      );
      // A fixed dose of pumping: enough for the storm's repeat requests
      // to fire if the key were still identity-based, and enough for
      // one response to land and render.
      for (int i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 200));
      }

      expect(
        feedRequests.length,
        1,
        reason:
            'the family re-requested ${feedRequests.length} times — '
            'a list-identity family key rebuilds the provider every '
            'frame (see MultiTagFeedKey)',
      );
      expect(
        find.byType(TwitterPostCard),
        findsWidgets,
        reason: 'the settled Home page must actually render its cards',
      );
    },
  );

  testWidgets('Discover reads the stranger ring, not the All feed', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final List<String> operations = <String>[];
    await tester.binding.setSurfaceSize(const Size(400, 2000));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(),
      responses: <String, Map<String, Object?>>{
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        'post.feed': <String, Object?>{'posts': <Object>[]},
        'post.discoveryFeed': <String, Object?>{
          'posts': <Object>[_postRow('stranger-ring')],
        },
      },
      onSend: (EngineRequest request) {
        operations.add('${request.module}.${request.operation}');
      },
    );
    for (int i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 200));
    }

    await tester.tap(find.text('Discover'));
    for (int i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 200));
    }

    expect(operations, contains('post.discoveryFeed'));
    expect(find.text('home slice row stranger-ring'), findsOneWidget);
  });
}
