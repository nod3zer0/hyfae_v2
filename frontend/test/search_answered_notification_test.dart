import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

// The search-answer notification's frontend half (2026-12-09): a
// search.wantAnswered row renders the query text as its title and the
// answering peer's short npub as its preview — the "answered from whom"
// the standing menu's row shapes promise. The generic-title variant
// covers a tag-shaped want whose payload carries no query text.
void main() {
  testWidgets(
    'search.wantAnswered names the ask and the answering peer',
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
                'type': 'search.wantAnswered',
                'payload': <String, Object?>{
                  'handle': 'want-1',
                  'query': 'lichen network',
                  'peer':
                      '3b590e1a9b7e8c1a2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c',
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

      expect(find.text('Someone is answering: lichen network'), findsOneWidget);
      // The responder chip renders through the shared npub shortening —
      // raw hex never appears on a notification row.
      expect(find.textContaining('npub1'), findsOneWidget);
    },
  );

  testWidgets(
    'a tag-shaped answer falls back to the generic title',
    (WidgetTester tester) async {
      await pumpLocalizedApp(
        tester,
        const NotificationCenterScreen(),
        responses: <String, Map<String, Object?>>{
          'notification.list': <String, Object?>{
            'items': <Object>[
              <String, Object?>{
                'id': 'n2',
                'module': 'network',
                'type': 'search.wantAnswered',
                'payload': <String, Object?>{
                  'handle': 'want-2',
                  'query': '',
                  'peer':
                      'aa00000000000000000000000000000000000000000000000000000000000000',
                },
                'createdAt': 201,
                'read': true,
              },
            ],
            'unreadCount': 0,
          },
          'identity.whoami': <String, Object?>{
            'pubkey': 'self',
            'npub': 'npub1self',
          },
        },
      );
      await tester.pumpAndSettle();

      expect(find.text('Someone is answering your search'), findsOneWidget);
    },
  );

  // The row is clickable (the owner's follow-up, 2026-12-09): a
  // search.wantAnswered row opens the ANSWERING PEER's profile — the
  // "answered from whom" the row exists to show. Mirrors the
  // follow.received tap test's shape.
  testWidgets(
    'search.wantAnswered opens the answering peer profile',
    (WidgetTester tester) async {
      await pumpLocalizedApp(
        tester,
        const NotificationCenterScreen(),
        responses: <String, Map<String, Object?>>{
          'notification.list': <String, Object?>{
            'items': <Object>[
              <String, Object?>{
                'id': 'n3',
                'module': 'network',
                'type': 'search.wantAnswered',
                'payload': <String, Object?>{
                  'handle': 'want-9',
                  'query': 'lichen network',
                  'peer':
                      '3b590e1a9b7e8c1a2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c',
                },
                'createdAt': 202,
                'read': false,
              },
            ],
            'unreadCount': 1,
          },
          'social.follows': <String, Object?>{'pubkeys': <String>[]},
          'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
          'identity.get': <String, Object?>{'pubkey': 'local-user'},
        },
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Someone is answering: lichen network'));
      await tester.pumpAndSettle();

      final ProfileScreen profile = tester.widget(find.byType(ProfileScreen));
      expect(
        profile.authorPubkey,
        '3b590e1a9b7e8c1a2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c',
      );
    },
  );
}
