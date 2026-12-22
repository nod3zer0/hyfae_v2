import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _wirePost() => <String, Object?>{
  'note': <String, Object?>{
    'ID': 'located-post',
    'Kind': 1,
    'Content': 'Meet at the repair cafe',
    'Timestamp': '2033-05-18T03:33:20Z',
    'Author': <String, Object?>{
      'Node': <String, Object?>{'Pubkey': 'author', 'Name': 'Author'},
    },
    'Tags': <String>['repair'],
    'g': 'u2fkb',
  },
};

void main() {
  testWidgets('post location chip opens its map even outside the geo page', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final post = Post(
      id: 'located-post',
      author: const Profile(pubkey: 'author', nickname: 'Author'),
      content: 'Meet at the repair cafe',
      timestamp: DateTime.utc(2033, 5, 18, 3, 33, 20),
      tags: const <String>['repair'],
      geohash: 'u2fkb',
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(body: PostCard(post: post)),
      responses: <String, Map<String, Object?>>{
        // Deliberately absent from the bounded map page: the card's own
        // location must still produce a marker.
        'post.geoFeed': <String, Object?>{'posts': <Object?>[]},
        'post.get': <String, Object?>{'post': _wirePost()},
        'comment.list': <String, Object?>{'comments': <Object?>[]},
        'rating.disputesFor': <String, Object?>{'disputes': <Object?>[]},
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(find.textContaining('u2fkb'));
    await tester.pumpAndSettle();
    expect(find.byType(FlutterMap), findsOneWidget);
    expect(find.byIcon(Icons.article_outlined), findsOneWidget);

    await tester.tap(find.byIcon(Icons.article_outlined));
    await tester.pumpAndSettle();
    expect(find.byType(PostScreen), findsOneWidget);
  });
}
