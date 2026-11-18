// The people section atop a tag feed (people-discovery ticket 01):
// the ranked people row renders on the tag slice, names and all, and
// a tag nobody knows renders the honest empty line instead of a
// fabricated community.
import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';

import 'localized_app_harness.dart';

const String _alicePubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Map<String, Object?>> _baseResponses() =>
    <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      'follow.list': <String, Object?>{'success': true, 'pubkeys': <String>[]},
      'post.feed': <String, Object?>{'posts': <Object>[]},
      'post.tagCounts': <String, Object?>{
        'tags': <Object>[
          <String, Object?>{'tag': 'mycology', 'count': 3},
        ],
      },
      'post.trendingTags': <String, Object?>{'tags': <Object>[]},
      'rendezvous.people.activeInTag': <String, Object?>{
        'tag': 'mycology',
        'people': <Object>[
          <String, Object?>{
            'pubkey': _alicePubkey,
            'name': 'Alice Mycelia',
            'avatarUrl': '',
            'score': 12.5,
            'serves': true,
            'lastSeen': 1770000000,
          },
          <String, Object?>{
            'pubkey': 'bob' * 21,
            'name': '',
            'avatarUrl': '',
            'score': 3.0,
            'serves': false,
            'lastSeen': 1770000000,
          },
        ],
      },
    };

void main() {
  testWidgets('the tag slice shows the people row, named people first', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(initialTag: 'mycology'),
      responses: _baseResponses(),
    );
    await tester.pumpAndSettle();

    expect(
      find.text('Alice Mycelia'),
      findsOneWidget,
      reason: 'the ranked people row carries names, not bare pubkeys',
    );
  });

  testWidgets('a tag nobody knows renders the honest empty line', (
    WidgetTester tester,
  ) async {
    final responses = _baseResponses();
    responses['rendezvous.people.activeInTag'] = <String, Object?>{
      'tag': 'mycology',
      'people': <Object>[],
    };
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(initialTag: 'mycology'),
      responses: responses,
    );
    await tester.pumpAndSettle();

    expect(find.text('No one known here yet — try widening'), findsOneWidget);
  });
}
