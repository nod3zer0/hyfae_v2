import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'localized_app_harness.dart';

Map<String, Object?> _post(String id, String name) => <String, Object?>{
  'note': <String, Object?>{
    'ID': id,
    'Content': '$id content',
    'Tags': <String>['mycology'],
    'lang': 'en',
    'Timestamp': '2026-01-01T00:00:00Z',
    'Author': <String, Object?>{
      'Node': <String, Object?>{
        'Pubkey': id == 'named' ? 'a' * 64 : 'b' * 64,
        'Name': name,
      },
    },
  },
  'numRaters': 0,
};

void main() {
  testWidgets('the feed renders named authors and defers nameless rows', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await tester.binding.setSurfaceSize(const Size(400, 1200));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(initialTag: 'mycology'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'localkey',
          'npub': 'npub1local',
        },
        'follow.list': <String, Object?>{'pubkeys': <String>[]},
        'post.feed': <String, Object?>{
          'posts': <Object>[_post('named', 'Alice'), _post('nameless', '')],
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('named content'), findsOneWidget);
    expect(find.text('nameless content'), findsNothing);
  });
}
