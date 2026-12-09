// i18n ticket 07, seam 5: the understood-languages filter in the feed
// screen — a reader who picked Czech sees no card for a German-only
// group, a mixed group still renders one card (the ticket-06 shape,
// in the understood language), and an empty preference passes
// everything.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/widgets/language_picker_section.dart';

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
        'Node': <String, Object?>{
          'Pubkey': _authorPubkey,
          'Name': 'Language Author',
        },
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

Future<void> _pumpFeed(
  WidgetTester tester, {
  required Map<String, Map<String, Object?>> responses,
}) async {
  await tester.binding.setSurfaceSize(const Size(400, 2000));
  await pumpLocalizedApp(
    tester,
    FeedScreen(),
    responses: <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      // Home is the default slice since 76dc79cb, and an empty Home
      // (no follows, no subscriptions) fires NO feed request at all —
      // the cold-start gathering state is the designed empty. These
      // tests exercise the post rows, so the author is followed: the
      // home authors branch then fires post.feed with the seeded
      // author, and the canned response supplies the rows.
      'follow.list': <String, Object?>{
        'success': true,
        'pubkeys': <String>[_authorPubkey],
      },
      ...responses,
    },
  );
  // The feed's gather affordance carries a live spinner, so bounded
  // pumps—not pumpAndSettle—are the correct wait here
  // (empty_feed_gathering_test's own note).
  for (int i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  testWidgets('a German-only group vanishes for a Czech reader, a mixed '
      'group still renders one card in the understood language', (
    WidgetTester tester,
  ) async {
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

  testWidgets('an empty preference passes everything (no filter engaged)', (
    WidgetTester tester,
  ) async {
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

  testWidgets('the filter FAB exists on the All slice and opens the '
      'language-only sheet', (WidgetTester tester) async {
    // Ticket 04's FAB gating rendered the filter FAB only on composing
    // slices (tag, aggregate, Home-with-subscriptions) — but the sheet's
    // language filter is every-slice by design, so on All/Friends/
    // Discovery the FAB's disappearance removed the feed screen's only
    // door to it. The FAB now renders everywhere; non-composing slices
    // open the sheet without the dials (showDials: false) instead of
    // promising a recomposition those slices never do.
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await _pumpFeed(
      tester,
      responses: <String, Map<String, Object?>>{
        'post.feed': <String, Object?>{
          'posts': <Object>[_postRow('plain', 'ceska verze', 'cs')],
        },
      },
    );

    // The All slice (follow.list empty -> All) still renders the FAB.
    // The test locale is Czech (the harness sets it per-test above).
    final Finder fab = find.byTooltip('Filtrovat příspěvky');
    expect(fab, findsOneWidget);

    await tester.tap(fab);
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // Language section present, dials absent — the every-slice filter
    // without the composing-only half.
    expect(find.byType(LanguagePickerSection), findsOneWidget);
    expect(find.byType(Slider), findsNothing);
  });
}
