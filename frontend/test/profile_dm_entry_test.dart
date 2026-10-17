import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

/// The review round's DM-entry finding (block-and-report): the
/// profile's chat-bubble entry is hidden for a muted peer — the
/// conversation list already hides their thread and dm.send refuses a
/// muted peer loudly, so the entry would park the user on a chat that
/// can only error. The unmute is the door.
void main() {
  const String authorPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Map<String, Map<String, Object?>> baseResponses({
    List<String> muted = const <String>[],
  }) {
    return <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      'follow.list': <String, Object?>{'success': true, 'pubkeys': <String>[]},
      'moderation.mutes': <String, Object?>{'success': true, 'pubkeys': muted},
      'profile.get': <String, Object?>{
        'success': true,
        'name': '',
        'avatarUrl': '',
      },
    };
  }

  Future<void> pumpProfile(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    await pumpLocalizedApp(
      tester,
      ProfileScreen(authorPubkey: authorPubkey),
      responses: responses,
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));
  }

  testWidgets(
    'the chat-bubble entry is offered for an unmuted peer',
    (WidgetTester tester) async {
      // The day-zero DM entry's whole point: a user with no
      // conversations can start one from a profile.
      await pumpProfile(tester, responses: baseResponses());
      expect(find.byTooltip('Message'), findsOneWidget);
    },
  );

  testWidgets(
    'the chat-bubble entry is hidden for a muted peer',
    (WidgetTester tester) async {
      // The conversation list already hides their thread and dm.send
      // refuses a muted peer loudly — the entry would park the user
      // on a chat that can only error. The unmute is the door.
      await pumpProfile(
        tester,
        responses: baseResponses(muted: <String>[authorPubkey]),
      );
      expect(find.byTooltip('Message'), findsNothing);
    },
  );
}
