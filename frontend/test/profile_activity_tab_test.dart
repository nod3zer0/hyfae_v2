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

Map<String, Map<String, Object?>> _responses() {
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
      'following': <String>[_bob, _carol],
      'followers': <String>[_carol, _dave],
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
}
