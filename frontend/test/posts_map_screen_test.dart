import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/modules/feed/posts_map_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _geoPost() => <String, Object?>{
  'note': <String, Object?>{
    'ID': 'geo-post-1',
    'Kind': 1,
    'Content': 'Repair cafe in Prague',
    'Timestamp': '2033-05-18T03:33:20Z',
    'Author': <String, Object?>{
      'Node': <String, Object?>{'Pubkey': 'author', 'Name': 'Author'},
    },
    'Tags': <String>['repair'],
    'g': 'u2fkb',
  },
};

void main() {
  testWidgets('post map reads geo feed and opens a marker thread', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const PostsMapScreen(),
      responses: <String, Map<String, Object?>>{
        'post.geoFeed': <String, Object?>{
          'posts': <Object?>[_geoPost()],
        },
        'post.get': _geoPost(),
        'comment.list': <String, Object?>{'comments': <Object?>[]},
        'rating.disputesFor': <String, Object?>{'disputes': <Object?>[]},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    expect(find.byType(FlutterMap), findsOneWidget);
    expect(find.byIcon(Icons.article_outlined), findsOneWidget);
    expect(find.text('© OpenStreetMap contributors'), findsOneWidget);
    final read = requests.singleWhere(
      (request) => request.module == 'post' && request.operation == 'geoFeed',
    );
    expect(read.payload['limit'], 100);
    expect(read.payload['_priority'], 'interactive');

    await tester.tap(find.byIcon(Icons.article_outlined));
    await tester.pumpAndSettle();
    expect(find.byType(PostScreen), findsOneWidget);
  });
}
