// i18n ticket 07, seam 5: the understood-languages filter in the feed
// screen — a reader who picked Czech sees no card for a German-only
// group, a mixed group still renders one card (the ticket-06 shape,
// in the understood language), and an empty preference passes
// everything.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _postRow(String id, String content, String lang,
    {String? editionRoot}) {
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

Future<void> _pumpFeed(WidgetTester tester,
    {required Map<String, Map<String, Object?>> responses}) async {
  await tester.binding.setSurfaceSize(const Size(400, 2000));
  await pumpLocalizedApp(
    tester,
    TwitterFeedScreen(),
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
      ...responses,
    },
  );
  await tester.pumpAndSettle(const Duration(seconds: 1));
}

void main() {
  testWidgets('a German-only group vanishes for a Czech reader, a mixed '
      'group still renders one card in the understood language',
      (WidgetTester tester) async {
    // The reader's understood languages, persisted before the pump.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'understood_languages': '["cs"]',
    });
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await _pumpFeed(
      tester,
      responses: <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{
          'posts': <Object>[
            // A German-only group: no member in an understood
            // language, no card.
            _postRow('de-a', 'deutsche fassung a', 'de', editionRoot: 'de-g'),
            _postRow('de-b', 'deutsche fassung b', 'de', editionRoot: 'de-g'),
            // A mixed group: the Czech member is understood, the
            // group renders as one Czech card.
            _postRow('orig', 'ceska verze', 'cs', editionRoot: 'orig'),
            _postRow('en-ed', 'english version', 'en', editionRoot: 'orig'),
          ],
        },
      },
    );

    expect(find.text('ceska verze'), findsOneWidget);
    expect(find.text('english version'), findsNothing);
    expect(find.text('deutsche fassung a'), findsNothing);
    expect(find.text('deutsche fassung b'), findsNothing);
  });

  testWidgets('an empty preference passes everything (no filter engaged)',
      (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await _pumpFeed(
      tester,
      responses: <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{
          'posts': <Object>[
            _postRow('de-a', 'deutsche fassung a', 'de', editionRoot: 'de-g'),
            _postRow('plain', 'ceska verze', 'cs'),
          ],
        },
      },
    );

    expect(find.text('deutsche fassung a'), findsOneWidget);
    expect(find.text('ceska verze'), findsOneWidget);
  });
}
