import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets(
    'Shelf readiness preserves its query and opens the asked author',
    (WidgetTester tester) async {
      await pumpLocalizedApp(
        tester,
        const NotificationCenterScreen(),
        responses: <String, Map<String, Object?>>{
          'notification.list': <String, Object?>{
            'items': <Object>[
              <String, Object?>{
                'id': 'n1',
                'module': 'network',
                'type': 'content.requestReady',
                'payload': <String, Object?>{
                  'kind': 'shelf',
                  'target': 'alice',
                  'tag': 'golang',
                  'queryId': 'shelf-query-123',
                },
                'createdAt': 200,
                'read': false,
              },
            ],
            'unreadCount': 1,
          },
          'identity.whoami': <String, Object?>{
            'pubkey': 'self',
            'npub': 'npub1self',
          },
        },
      );
      await tester.pumpAndSettle();

      expect(find.text('new Shelf posts are ready'), findsOneWidget);
      expect(find.text('Request shelf-query-123'), findsOneWidget);
      await tester.tap(find.text('new Shelf posts are ready'));
      for (var i = 0; i < 8; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
      expect(
        tester.widget<ProfileScreen>(find.byType(ProfileScreen)).authorPubkey,
        'alice',
      );
    },
  );
}
