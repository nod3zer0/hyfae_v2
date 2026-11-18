// i18n ticket 06, the code-review coverage fix: the author's profile
// groups language editions into one card — the same collapse the feed
// applies, because the feed's editionRoot key rides every row
// regardless of which list rendered it. Without the pass, an author
// with a Czech and an English edition of one thought showed two cards
// for that thought on their own profile.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _postRow(
  String id,
  String content,
  String lang, {
  String? editionRoot,
}) {
  final Map<String, Object?> row = <String, Object?>{
    'note': <String, Object?>{
      'ID': id,
      'Content': content,
      // network.Note's one lowercase wire key (json:"lang").
      'lang': lang,
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': _authorPubkey},
      },
      'Timestamp': '2026-01-01T00:00:00Z',
    },
    'repostCount': 0,
    'repostedBySelf': false,
    'numRaters': 0,
    'avgQuality': 0,
    'avgAgreement': 0,
  };
  if (editionRoot != null) {
    row['editionRoot'] = editionRoot;
  }
  return row;
}

void main() {
  testWidgets(
    'the author profile renders one card per edition group, not one per '
    'language',
    (WidgetTester tester) async {
      await tester.binding.setSurfaceSize(const Size(400, 2000));
      tester.platformDispatcher.localeTestValue = const Locale('cs');
      addTearDown(tester.platformDispatcher.clearLocaleTestValue);

      await pumpLocalizedApp(
        tester,
        ProfileScreen(authorPubkey: _authorPubkey),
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
            'name': 'author',
            'avatarUrl': '',
          },
          // Two editions of one thought (sharing editionRoot) plus one
          // plain monolingual post: the profile must show two cards,
          // not three.
          'post.feed': <String, Object?>{
            'posts': <Object>[
              _postRow('orig', 'ceska verze', 'cs', editionRoot: 'orig'),
              _postRow('en-ed', 'english version', 'en', editionRoot: 'orig'),
              _postRow('plain', 'plain monolingual post', 'cs'),
            ],
          },
        },
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));

      // The collapsed card renders the viewer-locale edition (cs), the
      // other edition is not a second card, and the plain post stands.
      expect(find.text('ceska verze'), findsOneWidget);
      expect(find.text('english version'), findsNothing);
      expect(find.text('plain monolingual post'), findsOneWidget);
    },
  );
}
