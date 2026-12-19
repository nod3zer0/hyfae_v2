import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/locality_sparse_notice.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

import 'localized_app_harness.dart';

Post _post(RecommendationLocality locality, String id) => Post(
  id: id,
  author: const Profile(pubkey: 'author', nickname: 'Alice'),
  content: 'A post with an exposure reason',
  timestamp: DateTime.utc(2026, 12, 19),
  tags: const ['art'],
  locality: locality,
);

void main() {
  testWidgets('cards expose all three locality reasons', (tester) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: [
            PostCard(post: _post(RecommendationLocality.near, 'near')),
            PostCard(post: _post(RecommendationLocality.wider, 'wider')),
            PostCard(post: _post(RecommendationLocality.explore, 'explore')),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Near you'), findsOneWidget);
    expect(find.text('Wider network'), findsOneWidget);
    expect(find.text('New to you'), findsOneWidget);
  });

  testWidgets('sparse notice names every unavailable exposure lane', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: LocalitySparseNotice(sparse: ['near', 'wider', 'explore']),
      ),
    );
    expect(
      find.text('Not enough nearby posts; wider results filled this page.'),
      findsOneWidget,
    );
    expect(
      find.text(
        'Not enough wider-network posts; nearby results filled this page.',
      ),
      findsOneWidget,
    );
    expect(
      find.text('Few new or uncertain authors were available for this page.'),
      findsOneWidget,
    );
  });
}
