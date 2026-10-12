import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/dm/dm_chat_screen.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

/// Day-zero DM entry (live-testing audit): the conversation list only
/// ever shows threads that already exist, so the empty state's own
/// copy — "start one from a profile" — was a promise nothing kept. The
/// viewed author's profile now carries a chat action that opens (or
/// starts) a DM thread with them; the own profile has none.
void main() {
  const String authorPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Map<String, Map<String, Object?>> profileResponses() =>
      <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        'profile.get': <String, Object?>{
          'success': true,
          'name': '',
          'avatarUrl': '',
        },
      };

  testWidgets(
      "another user's profile opens a DM thread via the chat action",
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      ProfileScreen(authorPubkey: authorPubkey),
      responses: profileResponses(),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // The chat action is present on another user's profile.
    expect(find.byTooltip('Message'), findsOneWidget);
    await tester.tap(find.byTooltip('Message'));
    await tester.pumpAndSettle();

    expect(find.byType(DmChatScreen), findsOneWidget);
  });

  testWidgets('the own profile carries no chat action',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(),
      responses: profileResponses(),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.byTooltip('Message'), findsNothing);
  });
}
