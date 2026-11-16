// Dense expertise chart (feed-integrity ticket 05): the profile radar
// draws a readable top slice and says so; the cloud below keeps every
// tag, so the slice is an explicit affordance, never a silent cap.
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

const String _author = 'author-key';

Map<String, Object?> _rating(String tag, int i) => <String, Object?>{
  'postId': 'post-$i',
  'authorPubkey': _author,
  'agreement': 0.5,
  'quality': 0.8,
  'createdAt': 100 + i,
  'excerpt': 'a post',
  'tags': <String>[tag],
  'source': 'compass',
};

Future<void> _settle(WidgetTester tester) async {
  for (int i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  testWidgets('the radar charts a top slice and the cloud keeps every tag', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final List<String> tags = <String>[
      for (int i = 0; i < 7; i++) 'dense-tag-$i',
    ];
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(authorPubkey: _author),
      responses: <String, Map<String, Object?>>{
        'rating.history': <String, Object?>{
          'ratings': <Object>[
            for (int i = 0; i < tags.length; i++) _rating(tags[i], i),
          ],
        },
        'rating.trustForPerson': <String, Object?>{
          'trust': <String, double>{for (final String tag in tags) tag: 0.7},
        },
        'follow.list': <String, Object?>{'pubkeys': <String>[]},
        'post.feed': <String, Object?>{'posts': <Object>[]},
      },
    );
    await _settle(tester);
    await tester.tap(find.text('Reputation').last);
    await _settle(tester);

    expect(
      find.text('5 of 7 tags charted; the cloud below lists all'),
      findsOneWidget,
      reason:
          'the radar names its readable slice instead of pretending '
          'it drew every tag',
    );
    for (final String tag in tags.skip(5)) {
      expect(
        find.text('#$tag', skipOffstage: false),
        findsOneWidget,
        reason: 'the cloud still represents the tail tags',
      );
    }
  });
}
