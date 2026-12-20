import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/modules/profile/profile_activity_tab.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;

import 'localized_app_harness.dart';

const String _author =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _bob =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const String _carol =
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
const String _dave =
    'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';

Map<String, Map<String, Object?>> _responses({
  List<String> following = const <String>[_bob, _carol],
  List<String> followers = const <String>[_carol, _dave],
}) {
  return <String, Map<String, Object?>>{
    'identity.whoami': <String, Object?>{
      'success': true,
      'pubkey': 'self',
      'npub': 'npub1self',
    },
    'follow.list': <String, Object?>{
      'success': true,
      'pubkeys': <String>[_bob],
    },
    'follow.person': <String, Object?>{
      'success': true,
      'following': following,
      'followers': followers,
    },
    'profile.get': <String, Object?>{
      'success': true,
      'name': '',
      'avatarUrl': '',
    },
    'post.personContent': <String, Object?>{
      'success': true,
      'posts': <Object>[
        <String, Object?>{'ID': 'post-1', 'Content': 'A post', 'Kind': 1},
      ],
      'comments': <Object>[
        <String, Object?>{
          'ID': 'reply-1',
          'Content': 'A clickable reply',
          'Kind': 1111,
        },
      ],
    },
    'post.get': <String, Object?>{
      'success': true,
      'note': <String, Object?>{
        'ID': 'reply-1',
        'Content': 'A clickable reply',
        'Kind': 1111,
      },
    },
  };
}

Future<void> _pumpActivity(WidgetTester tester) async {
  await tester.binding.setSurfaceSize(const Size(500, 2400));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await pumpLocalizedApp(
    tester,
    const Scaffold(body: ProfileActivityTab(authorPubkey: _author)),
    responses: _responses(),
  );
  await tester.pumpAndSettle(const Duration(seconds: 1));
}

void main() {
  testWidgets(
    'activity lists both relationship directions and opens a person',
    (WidgetTester tester) async {
      await _pumpActivity(tester);

      expect(find.text('Following'), findsNWidgets(2));
      expect(find.text('Followers'), findsNWidgets(2));
      expect(find.text('Mutual'), findsOneWidget);
      expect(find.text(npub.shortPubkey(_bob)), findsOneWidget);
      expect(find.text(npub.shortPubkey(_carol)), findsNWidgets(2));
      expect(find.text(npub.shortPubkey(_dave)), findsOneWidget);
      expect(find.text('A clickable reply'), findsOneWidget);

      await tester.tap(find.text(npub.shortPubkey(_bob)));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.byType(ProfileScreen), findsOneWidget);
    },
  );

  testWidgets('a recent reply opens its post detail', (
    WidgetTester tester,
  ) async {
    await _pumpActivity(tester);

    await tester.tap(find.text('A clickable reply'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.byType(PostScreen), findsOneWidget);
  });

  testWidgets('activity cards filter each relationship set and post type', (
    WidgetTester tester,
  ) async {
    await _pumpActivity(tester);

    await tester.tap(find.text('Mutual'));
    await tester.pumpAndSettle();
    expect(find.text(npub.shortPubkey(_carol)), findsOneWidget);
    expect(find.text(npub.shortPubkey(_bob)), findsNothing);
    expect(find.text(npub.shortPubkey(_dave)), findsNothing);

    await tester.tap(find.text('Followers').first);
    await tester.pumpAndSettle();
    expect(find.text(npub.shortPubkey(_carol)), findsOneWidget);
    expect(find.text(npub.shortPubkey(_dave)), findsOneWidget);
    expect(find.text(npub.shortPubkey(_bob)), findsNothing);

    await tester.tap(find.text('Following').first);
    await tester.pumpAndSettle();
    expect(find.text(npub.shortPubkey(_bob)), findsOneWidget);
    expect(find.text(npub.shortPubkey(_carol)), findsOneWidget);
    expect(find.text(npub.shortPubkey(_dave)), findsNothing);

    await tester.tap(find.text('Recent posts'));
    await tester.pumpAndSettle();
    expect(find.text('A post'), findsOneWidget);
    expect(find.text('A clickable reply'), findsNothing);

    await tester.tap(find.text('Recent replies'));
    await tester.pumpAndSettle();
    expect(find.text('A clickable reply'), findsOneWidget);
    expect(find.text('A post'), findsNothing);

    await tester.tap(find.text('All activity'));
    await tester.pumpAndSettle();
    expect(find.text('Following'), findsNWidgets(2));
    expect(find.text('Followers'), findsNWidgets(2));
  });

  testWidgets(
    'mutual filter shows an honest empty state with no intersection',
    (WidgetTester tester) async {
      await tester.binding.setSurfaceSize(const Size(500, 1200));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await pumpLocalizedApp(
        tester,
        const Scaffold(body: ProfileActivityTab(authorPubkey: _author)),
        responses: _responses(
          following: const <String>[_bob],
          followers: const <String>[_dave],
        ),
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));

      await tester.tap(find.text('Mutual'));
      await tester.pumpAndSettle();
      expect(
        find.text('No mutual connections stored on this device.'),
        findsOneWidget,
      );
      expect(find.text(npub.shortPubkey(_bob)), findsNothing);
      expect(find.text(npub.shortPubkey(_dave)), findsNothing);
    },
  );
}
