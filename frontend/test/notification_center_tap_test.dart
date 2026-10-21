import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/modules/twitter/twitter_post_screen.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';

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

  testWidgets('tapping a wiki.revised notification opens the article',
      (WidgetTester tester) async {
    // Fact-checks tickets 04+09: a foreign revision of an article the
    // reader has stake in. The row renders the revision's title and
    // taps through to the article reader at the payload's article —
    // not a post screen (there is no post on this row).
    final List<Map<String, Object?>> listRevisionsRequests =
        <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'n1',
              'module': 'wiki',
              'type': 'wiki.revised',
              'payload': <String, Object?>{
                'authorPubkey': 'article-author',
                'dTag': 'mycology-101',
                'title': 'A revised title',
              },
              'createdAt': 200,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
        'wiki.listRevisions': <String, Object?>{
          'revisions': <Object>[],
        },
      },
      onSend: (request) {
        if (request.module == 'wiki' && request.operation == 'listRevisions') {
          listRevisionsRequests.add(request.payload);
        }
      },
    );
    await tester.pumpAndSettle();

    // The row renders its spec title and the revision's title preview.
    expect(find.text('an article you follow was revised'), findsOneWidget);
    expect(find.text('A revised title'), findsOneWidget);

    await tester.tap(find.text('an article you follow was revised'));
    await tester.pumpAndSettle();

    expect(find.byType(WikiArticleScreen), findsOneWidget);
    expect(find.byType(TwitterPostScreen), findsNothing);
    expect(listRevisionsRequests, hasLength(1));
    expect(listRevisionsRequests.single['authorPubkey'], 'article-author');
    expect(listRevisionsRequests.single['dTag'], 'mycology-101');
  });
}
