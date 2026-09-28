import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// User report: "there should be button directly at user profile for
/// following users" — the viewed author's profile renders a Follow (or
/// Unfollow, when already followed) button that issues follow.add /
/// follow.remove and refreshes the follows list.
void main() {
  const String authorPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Future<List<EngineRequest>> pumpProfile(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: responses,
      onSend: sent.add,
    );
    await engine.initialize();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          engineProvider.overrideWithValue(engine),
        ],
        child: const MaterialApp(
            home: ProfileScreen(authorPubkey: authorPubkey)),
      ),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));
    return sent;
  }

  testWidgets('viewing another user shows a Follow button wired to follow.add',
      (WidgetTester tester) async {
    final List<EngineRequest> sent = await pumpProfile(
      tester,
      responses: <String, Map<String, Object?>>{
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
      },
    );

    expect(find.text('Follow'), findsOneWidget);
    await tester.tap(find.text('Follow'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // follow.add with the viewed author's pubkey.
    expect(
      sent.any((r) => r.module == 'follow' && r.operation == 'add'),
      isTrue,
    );
  });

  testWidgets(
      'an already-followed author shows Unfollow wired to follow.remove',
      (WidgetTester tester) async {
    final List<EngineRequest> sent = await pumpProfile(
      tester,
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[authorPubkey],
        },
        'profile.get': <String, Object?>{
          'success': true,
          'name': '',
          'avatarUrl': '',
        },
      },
    );

    expect(find.text('Unfollow'), findsOneWidget);
    await tester.tap(find.text('Unfollow'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(
      sent.any((r) => r.module == 'follow' && r.operation == 'remove'),
      isTrue,
    );
  });
}
