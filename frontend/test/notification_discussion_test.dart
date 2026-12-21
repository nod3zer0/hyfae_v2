import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _note(String id, String content) => {
  'ID': id,
  'Content': content,
  'Author': {
    'Node': {'Pubkey': 'artist-key'},
  },
  'Timestamp': '2026-12-19T00:00:00Z',
  'Tags': ['art'],
};

Map<String, Object?> _notification(
  String id,
  String type,
  Map<String, Object?> payload,
) => {
  'id': id,
  'module': 'post',
  'type': type,
  'payload': payload,
  'createdAt': 1,
  'read': false,
};

void main() {
  testWidgets('notification center shows watched active discussions', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: {
        'comment.activeThreads': {
          'threads': [
            {'note': _note('busy-root', 'Busy discussion'), 'commentCount': 2},
          ],
        },
        'notification.list': {'items': [], 'unreadCount': 0},
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Active discussions'), findsOneWidget);
    expect(
      find.text('Watched posts with comments in the last 7 days'),
      findsOneWidget,
    );
    expect(find.text('Busy discussion'), findsOneWidget);
    expect(find.text('Thread (2)'), findsOneWidget);
  });

  testWidgets('direct replies quotes and reposts have distinct rows', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: {
        'comment.activeThreads': {'threads': []},
        'notification.list': {
          'items': [
            _notification('reply', 'post.replyReceived', {
              'rootId': 'root',
              'commentId': 'reply-event',
              'excerpt': 'answering your point',
            }),
            _notification('quote', 'post.quoted', {
              'postId': 'quote-event',
              'by': 'bob',
              'excerpt': 'my commentary',
            }),
            _notification('repost', 'post.reposted', {
              'postId': 'root',
              'by': 'bob',
            }),
          ],
          'unreadCount': 3,
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('Reply to your comment'), findsOneWidget);
    expect(find.text('Your post was quoted'), findsOneWidget);
    expect(find.text('Your post was reposted'), findsOneWidget);
    expect(find.text('answering your point'), findsOneWidget);
  });
}
