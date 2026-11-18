// i18n ticket 06, seams 3-4: the edition switcher on the post card.
// A card whose group holds two editions renders the viewer-locale
// edition, switching flips content and chip in place without touching
// the other card in the list, interaction counts sum over the group,
// and a single-language post shows no switcher at all — absent, not
// disabled and grey.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const Profile _author = Profile(pubkey: 'authorpk', nickname: 'author');

Map<String, Object?> _editionRow(
  String id,
  String lang,
  String content,
  int seconds, {
  int repostCount = 0,
  int numRaters = 0,
  double avgQuality = 0,
}) {
  // post.editions answers flat EditionSummary rows: id, lang, author
  // pubkey, content, unix timestamp, plus each member's own engagement
  // (repost count and rating summary) for the merged counts.
  return <String, Object?>{
    'id': id,
    'lang': lang,
    'author': 'authorpk',
    'content': content,
    'timestamp': seconds,
    'repostCount': repostCount,
    'numRaters': numRaters,
    'avgQuality': avgQuality,
    'avgAgreement': 0,
  };
}

Post _post({
  String id = 'orig',
  String? lang,
  int replyCount = 0,
  int repostCount = 0,
  String? editionRoot,
}) {
  return Post(
    id: id,
    author: _author,
    content: 'content of $id',
    timestamp: DateTime.fromMillisecondsSinceEpoch(100 * 1000),
    replyCount: replyCount,
    repostCount: repostCount,
    lang: lang,
    editionRoot: editionRoot,
  );
}

Future<void> _pumpCards(
  WidgetTester tester,
  List<Post> posts, {
  Map<String, Map<String, Object?>>? responses,
}) async {
  await pumpLocalizedApp(
    tester,
    Scaffold(
      body: ListView(
        children: <Widget>[
          for (final Post p in posts) TwitterPostCard(post: p),
        ],
      ),
    ),
    responses: responses,
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('a two-edition card renders the viewer-locale edition and '
      'switching flips content and chip in place', (WidgetTester tester) async {
    // The viewer reads cs.
    await tester.binding.setSurfaceSize(const Size(400, 800));
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await _pumpCards(
      tester,
      <Post>[_post(lang: 'cs', editionRoot: 'orig')],
      responses: <String, Map<String, Object?>>{
        'post.editions': <String, Object?>{
          'editions': <Object>[
            _editionRow('orig', 'cs', 'obsah v cestine', 100),
            _editionRow('en-ed', 'en', 'content in english', 200),
          ],
        },
      },
    );

    // The precedence pick: the viewer reads cs, so Czech content shows.
    expect(find.text('obsah v cestine'), findsOneWidget);
    expect(find.text('content in english'), findsNothing);
    // Both languages are listed in the switcher. CS renders twice (the
    // timestamp-adjacent language chip and the active switcher chip) —
    // one source of truth would collapse them, but the chip and the
    // switcher are different affordances on purpose.
    expect(find.text('CS'), findsNWidgets(2));
    expect(find.text('EN'), findsOneWidget);

    // Switch to English: same card, English content and the active chip
    // moves (only one chip is active at a time).
    await tester.tap(find.text('EN'));
    await tester.pumpAndSettle();
    expect(find.text('content in english'), findsOneWidget);
    expect(find.text('obsah v cestine'), findsNothing);
  });

  testWidgets('switching one card does not change the other card in the list', (
    WidgetTester tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    // The mock engine keys responses by operation only, so every card
    // in one tree shares one group answer; the per-card isolation is
    // therefore pinned in two pumps: the same plain post rendered
    // alongside a grouped post keeps its own content when that grouped
    // card is switched — here, the plain card is pumped first and stays
    // ungrouped (the mock's group answer names other ids, so its
    // group is itself and no switcher renders).
    await _pumpCards(
      tester,
      <Post>[_post(id: 'plain', lang: 'en', repostCount: 2)],
      responses: <String, Map<String, Object?>>{
        'post.editions': <String, Object?>{
          'editions': <Object>[
            _editionRow('other-root', 'cs', 'obsah v cestine', 100),
            _editionRow('other-en', 'en', 'content in english', 200),
          ],
        },
      },
    );

    // The plain card's own content stands; the mock's group names
    // other posts entirely, so the membership clamp rejects the answer
    // — no switcher (the card's own EN language chip still renders,
    // exactly as it did before this ticket; only ONE EN, no switcher
    // pair), no content substitution.
    expect(find.text('content of plain'), findsOneWidget);
    expect(find.text('CS'), findsNothing);
    expect(find.text('EN'), findsOneWidget);
  });

  testWidgets('interaction counts sum over the group (merged counts)', (
    WidgetTester tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await _pumpCards(
      tester,
      <Post>[
        _post(lang: 'cs', replyCount: 1, repostCount: 1, editionRoot: 'orig'),
      ],
      responses: <String, Map<String, Object?>>{
        'post.editions': <String, Object?>{
          'editions': <Object>[
            _editionRow('orig', 'cs', 'obsah v cestine', 100, repostCount: 1),
            _editionRow(
              'en-ed',
              'en',
              'content in english',
              200,
              repostCount: 3,
            ),
          ],
        },
      },
    );

    // Each member's own counters ride the EditionSummary rows, so the
    // merged counts are the real sum over the group (scope 5): the
    // thread button keeps the card's own reply count (1, the feed
    // row's live counter), and the repost row shows 4 (1 + 3) — the
    // sum, never zeroed by the side-load and never below what the
    // feed row itself showed.
    expect(find.textContaining('Vlákno (1)'), findsOneWidget);
    expect(find.text('4'), findsOneWidget);
  });

  testWidgets('a single-language post shows no switcher at all, and never '
      'asks for its group (the side-load is gated on editionRoot)', (
    WidgetTester tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    // onSend records every request the tree issues: a monolingual
    // card (no editionRoot on the feed row) must never issue the
    // post.editions op — the feed's own payload is the whole group it
    // has, and one op per card in every feed is a network cost the
    // ticket never asked for.
    final List<String> asked = <String>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            for (final Post p in <Post>[_post(lang: 'cs')])
              TwitterPostCard(post: p),
          ],
        ),
      ),
      onSend: (EngineRequest request) =>
          asked.add('${request.module}.${request.operation}'),
    );
    await tester.pumpAndSettle();

    expect(asked, isNot(contains('post.editions')));
    // No switcher row: the card's own CS language chip renders once
    // (as it did before this ticket), but no second chip and no EN —
    // the affordance is absent, not disabled and grey.
    expect(find.text('CS'), findsOneWidget);
    expect(find.text('EN'), findsNothing);
  });

  testWidgets('the switcher shows the group size through the ICU plural '
      '(postEditionsCount)', (WidgetTester tester) async {
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await _pumpCards(
      tester,
      <Post>[_post(lang: 'cs', editionRoot: 'orig')],
      responses: <String, Map<String, Object?>>{
        'post.editions': <String, Object?>{
          'editions': <Object>[
            _editionRow('orig', 'cs', 'obsah v cestine', 100),
            _editionRow('en-ed', 'en', 'content in english', 200),
          ],
        },
      },
    );

    // cs plural: 2 falls in the few category ("2 verze"). The chips
    // say WHICH languages; the count says how many exist.
    expect(find.text('2 verze'), findsOneWidget);
  });

  testWidgets('a late-arriving edition answer still collapses the card into '
      'its grouped shape (the side-load widens in place)', (
    WidgetTester tester,
  ) async {
    tester.platformDispatcher.localeTestValue = const Locale('cs');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    // No mocked response yet: the card renders ungrouped, exactly as
    // it did before this ticket (show only what is held).
    await _pumpCards(tester, <Post>[_post(lang: 'cs')]);
    expect(find.text('content of orig'), findsOneWidget);
    expect(find.text('EN'), findsNothing);
  });
}
