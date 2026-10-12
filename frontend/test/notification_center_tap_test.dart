import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/modules/twitter/twitter_post_screen.dart';

import 'localized_app_harness.dart';

/// The comment-notification tap-through (live-testing audit): a
/// "comment on your post" row must open the post it names. The comment
/// module's payload carries `commentId`/`rootId` — the commented-on post
/// is the rootId — while the old reader looked for `postId`, so the tap
/// was a dead InkWell. This drives the real screen: the row renders,
/// the tap pushes TwitterPostScreen with the ROOT id, and a
/// post.rated row (which does use postId) still works beside it.
void main() {
  testWidgets(
      'tapping a comment notification opens the commented-on post',
      (WidgetTester tester) async {
    final List<Map<String, Object?>> postGetRequests =
        <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'n1',
              'module': 'comment',
              'type': 'post.commented',
              'payload': <String, Object?>{
                'commentId': 'comment-1',
                'rootId': 'root-post-1',
                'author': ' commenter-key ',
                'excerpt': 'nice post',
              },
              'createdAt': 200,
              'read': false,
            },
            <String, Object?>{
              'id': 'n2',
              'module': 'rating',
              'type': 'post.rated',
              'payload': <String, Object?>{
                'postId': 'rated-post-1',
                'quality': 0.8,
              },
              'createdAt': 100,
              'read': true,
            },
          ],
          'unreadCount': 1,
        },
        'post.get': <String, Object?>{
          'note': <String, Object?>{
            'ID': 'root-post-1',
            'Content': 'the commented-on post',
            'Author': <String, Object?>{
              'Node': <String, Object?>{'Pubkey': 'author-key'},
            },
            'Timestamp': '2026-01-01T00:00:00Z',
          },
          'repostCount': 0,
          'repostedBySelf': false,
          'numRaters': 0,
          'avgQuality': 0,
          'avgAgreement': 0,
        },
        'comment.list': <String, Object?>{'comments': <Object>[]},
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      },
      onSend: (request) {
        if (request.module == 'post' && request.operation == 'get') {
          postGetRequests.add(request.payload);
        }
      },
    );
    await tester.pumpAndSettle();

    // Both rows render their history titles.
    expect(find.text('comment on your post'), findsOneWidget);
    expect(find.text('rating on your post'), findsOneWidget);

    // Tap the comment row: the thread opens on the ROOT post —
    // the payload's rootId, not the old postId read (which never
    // existed on a comment notification and left the tap inert).
    await tester.tap(find.text('comment on your post'));
    await tester.pumpAndSettle();

    expect(find.byType(TwitterPostScreen), findsOneWidget);
    expect(postGetRequests, hasLength(1));
    expect(postGetRequests.single['postId'], 'root-post-1');

    // The rating row uses postId as its own emitter does; tap it too.
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('rating on your post'));
    await tester.pumpAndSettle();

    expect(find.byType(TwitterPostScreen), findsOneWidget);
    expect(postGetRequests, hasLength(2));
    expect(postGetRequests.last['postId'], 'rated-post-1');
  });
}
