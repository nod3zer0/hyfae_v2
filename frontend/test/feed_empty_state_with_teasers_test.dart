// A cold start with ZERO posts but a held wiki article must still show
// the empty state and its onboarding affordances.
//
// The feed used to treat "the wiki-teaser rail has something" as
// "there is something to show", which suppressed the whole empty state
// - message, interest picker, discover-people card alike. A fresh
// device whose relay delivered wiki articles before posts then opened
// on one teaser card and a void, with no door anywhere (the screenshot
// pass photographed it; this pins it where the normal suite runs).
// The teasers are content riding above the list, never a replacement
// for the state that explains the screen.
import 'dart:ui' show Size;

import 'package:flutter/material.dart' show CustomScrollView;
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/modules/twitter/widgets/wiki_article_teaser_card.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Map<String, Object?>> _coldNodeWithOneArticle() =>
    <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      'follow.list': <String, Object?>{'success': true, 'pubkeys': <String>[]},
      'post.feed': <String, Object?>{'posts': <Object>[]},
      'post.tagCounts': <String, Object?>{'tags': <Object>[]},
      'post.trendingTags': <String, Object?>{'tags': <Object>[]},
      'wiki.trending': <String, Object?>{
        'articles': <Object?>[
          <String, Object?>{
            'authorPubkey': _authorPubkey,
            'dTag': 'substrate-pasteurization',
            'wotScore': 2.4,
            'revision': <String, Object?>{
              'id': 'rev-1',
              'dTag': 'substrate-pasteurization',
              'title': 'Substrate pasteurization',
              'content': 'Hold at 60-80 C, never boil it.',
              'tags': <String>['cultivation'],
              'authorPubkey': _authorPubkey,
              'createdAt': 1770000000,
              'forkOf': '',
              'rawEvent': '',
            },
          },
        ],
      },
    };

void main() {
  testWidgets(
    'a held wiki article does not swallow the cold-start empty state',
    (WidgetTester tester) async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': 'en',
        // No pins, no picker-history: the true first-run state.
      });
      await tester.binding.setSurfaceSize(const Size(390, 844));
      await pumpLocalizedApp(
        tester,
        const TwitterFeedScreen(),
        responses: _coldNodeWithOneArticle(),
      );
      for (int i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 200));
      }

      // The state that explains the screen and offers the doors comes
      // FIRST (the cold-start affordances are the point; held wiki
      // content follows below the fold, one honest scroll away). This
      // is the assertion the old gate failed.
      expect(
        find.text('No posts yet. Tap + to post.'),
        findsOneWidget,
        reason: 'an empty feed names itself even when a wiki card is up',
      );
      expect(
        find.text('Pick interests'),
        findsOneWidget,
        reason:
            'cold start must offer the interest picker - the teaser '
            'card is not onboarding',
      );
      // And the wiki content the node holds is still there to reach.
      await tester.drag(find.byType(CustomScrollView), const Offset(0, -600));
      await tester.pump(const Duration(milliseconds: 200));
      expect(
        find.byType(WikiArticleTeaserCard),
        findsWidgets,
        reason: 'the teaser rail must still show what the node holds',
      );
    },
  );
}
