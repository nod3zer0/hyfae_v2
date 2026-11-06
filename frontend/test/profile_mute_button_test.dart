import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

/// The profile's mute surface (block-and-report ticket 01, re-homed to
/// the AppBar kebab's actions sheet when the page's verbs were
/// re-ordered): viewing another user's profile offers Mute behind a
/// confirmation dialog that issues moderation.mute; an already-muted
/// author shows Unmute, which un-mutes immediately (nothing was
/// deleted, so there is nothing to restore). The own profile offers
/// neither — the kebab itself is absent there (self-mute is refused
/// server-side, and there is nothing to report about oneself).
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

  Future<List<EngineRequest>> pumpProfile(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      ProfileScreen(authorPubkey: authorPubkey),
      responses: responses,
      onSend: sent.add,
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));
    return sent;
  }

  /// Opens the kebab's author-actions sheet. The tap-and-confirm
  /// assertions below only make sense from inside it — finding the
  /// row first is what proves the sheet owns the verbs.
  Future<void> openActionsSheet(WidgetTester tester) async {
    await tester.tap(find.byTooltip('Author actions'));
    await tester.pumpAndSettle(const Duration(seconds: 1));
  }

  testWidgets(
    'viewing another user shows a Mute action that confirms before sending',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = await pumpProfile(
        tester,
        responses: baseResponses(),
      );

      // The body's first row is the follow verb; the mute row sits in
      // the actions sheet instead.
      expect(find.text('Mute'), findsNothing);
      expect(find.text('Follow'), findsOneWidget);
      expect(find.text('Send Friend Request'), findsNothing);

      await openActionsSheet(tester);
      expect(find.text('Mute'), findsOneWidget);

      // Tapping Mute alone sends nothing — the confirmation dialog is
      // the gate, not a speed bump.
      await tester.tap(find.text('Mute'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(
        sent.any((r) => r.module == 'moderation' && r.operation == 'mute'),
        isFalse,
        reason: 'no moderation.mute before the dialog is confirmed',
      );

      // Confirm in the dialog, then the op goes out. (The sheet has
      // popped by now, so 'Mute' is the dialog's action button.)
      await tester.tap(find.text('Mute'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(
        sent.any((r) => r.module == 'moderation' && r.operation == 'mute'),
        isTrue,
      );
    },
  );

  testWidgets(
    'an already-muted author shows Unmute wired straight to moderation.unmute',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = await pumpProfile(
        tester,
        responses: baseResponses(muted: <String>[authorPubkey]),
      );

      await openActionsSheet(tester);
      expect(find.text('Unmute'), findsOneWidget);

      // No dialog on the way back: unmuting only makes content reappear.
      await tester.tap(find.text('Unmute'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      expect(
        sent.any((r) => r.module == 'moderation' && r.operation == 'unmute'),
        isTrue,
      );
      expect(
        find.byType(AlertDialog),
        findsNothing,
        reason: 'unmute asks nothing',
      );
    },
  );

  testWidgets('the local user\'s own profile has no actions kebab at all', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(),
      responses: baseResponses(),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.byTooltip('Author actions'), findsNothing);
    expect(find.text('Mute'), findsNothing);
    expect(find.text('Unmute'), findsNothing);
  });
}
