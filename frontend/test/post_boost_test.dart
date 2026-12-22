import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _boostWire() => <String, Object?>{
  'note': <String, Object?>{
    'ID': 'target-post',
    'Content': 'ordinary target body',
    'Author': <String, Object?>{
      'Node': <String, Object?>{'Pubkey': 'target-author'},
    },
    'Timestamp': '2026-01-01T00:00:00Z',
  },
  'repostCount': 1,
  'repostedBySelf': true,
  'boostedBy': <String>['bob-reposter'],
  'boostedAt': 200,
  'numRaters': 0,
  'avgQuality': 0,
  'avgAgreement': 0,
};

void main() {
  test('boost attribution decodes independently of viewer repost state', () {
    final post = PostSerializer.fromJson(_boostWire());
    expect(post.id, 'target-post');
    expect(post.boostedBy, ['bob-reposter']);
    expect(post.boostedAt, 200);
  });

  testWidgets('a boost renders as the ordinary target card with attribution', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            PostCard(
              post: Post(
                id: 'target-post',
                author: Profile(pubkey: 'a' * 64, nickname: 'Alice'),
                content: 'ordinary target body',
                timestamp: DateTime.utc(2026),
                boostedBy: const <String>['bob-reposter'],
                boostedAt: 200,
              ),
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('ordinary target body'), findsOneWidget);
    expect(find.text('↻ bob-reposter boosted'), findsOneWidget);
    expect(find.text('↑ ranked by your network'), findsNothing);
  });
}
