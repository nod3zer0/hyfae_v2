import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/post_debug_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('raw event retries a failed read and renders the signed JSON', (
    WidgetTester tester,
  ) async {
    const postId = 'quote-id';
    final failures = <String, Map<String, Object?>>{
      'post.get': <String, Object?>{'message': 'temporary read failure'},
    };
    final requests = <EngineRequest>[];
    final raw = base64Encode(
      utf8.encode(
        jsonEncode(<String, Object?>{
          'id': postId,
          'kind': 1,
          'content': 'signed quote body',
          'tags': <Object?>[
            <Object?>['q', 'original-id'],
          ],
        }),
      ),
    );

    await pumpLocalizedApp(
      tester,
      const PostDebugScreen(postId: postId),
      responses: <String, Map<String, Object?>>{
        'post.get': <String, Object?>{
          'post': <String, Object?>{
            'note': <String, Object?>{
              'Raw': raw,
              'Kind': 1,
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': 'author-id'},
              },
              'Tags': <Object?>[],
              'Media': <Object?>[],
            },
          },
        },
      },
      failures: failures,
      onSend: (EngineRequest request) {
        if (request.module != 'post' || request.operation != 'get') return;
        requests.add(request);
        if (requests.length == 2) failures.remove('post.get');
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();

    expect(find.text('Retry'), findsOneWidget);
    expect(find.textContaining('signed quote body'), findsNothing);

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();

    expect(find.textContaining('signed quote body'), findsOneWidget);
    expect(find.textContaining('original-id'), findsOneWidget);
    expect(find.text('author-id'), findsOneWidget);
    expect(requests, hasLength(2));
    for (final request in requests) {
      expect(request.payload['_priority'], 'interactive');
    }
  });
}
