import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

// The boost path (moderation-standing successor, owner report "boost
// without quoting is not working"): the quote sheet's Boost button must
// reach the post.repost op and the sheet must close; the op's success is
// what the backend tests pin (TestPost_RepostPublishesWrappedKind6...),
// this pins the frontend half — the button wired at all.
void main() {
  testWidgets('boost button reaches post.repost and closes the sheet', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: PostCard(
          post: Post(
            id: 'post-1',
            author: const Profile(pubkey: 'author-pubkey', nickname: 'Author'),
            content: 'A post worth boosting',
            timestamp: DateTime.utc(2026),
            tags: const <String>['author-tag'],
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{'name': 'Author'},
        'moderation.getEffects': <String, Object?>{'enabled': true},
      },
      onSend: (EngineRequest request) {
        requests.add(request);
        if ('${request.module}.${request.operation}' == 'post.repost') {
          // The op answers the stored row shape; the sheet reads
          // payload['published'] for the user-facing outcome.
        }
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.repeat));
    await tester.pumpAndSettle();

    // The sheet is open: Boost and Quote-commentary affordances visible.
    expect(find.text('Boost'), findsOneWidget);
    await tester.tap(find.text('Boost'));
    await tester.pumpAndSettle();

    final reposts = requests
        .where(
          (EngineRequest r) =>
              r.module == 'post' && r.operation == 'repost',
        )
        .toList();
    expect(reposts, hasLength(1), reason: 'Boost must reach post.repost');
    expect(_payload(reposts.single)['postId'], 'post-1');
    // The sheet closed after submit (Navigator.pop before the call).
    expect(find.text('Boost'), findsNothing);
  });
}

Map<String, dynamic> _payload(EngineRequest request) {
  final Object payload = request.payload;
  return payload is String
      ? (const JsonDecoder().convert(payload) as Map).cast<String, dynamic>()
      : (payload as Map).cast<String, dynamic>();
}
