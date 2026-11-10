// Fact-checks ticket 09's feed-card half: the attachedCheck field's
// wire parse (ticket 07's backend field) and the marker row it drives
// on the post card — prominent renders accented with the tier,
// hidden renders nothing (hiding the check from this viewer is what
// that tier means), absent renders nothing.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'package:shared_preferences/shared_preferences.dart';
import 'localized_app_harness.dart';

final String _checkAuthor = 'c' * 64;

Map<String, Object?> _noteJson() => <String, Object?>{
  'ID': 'post1',
  'Content': 'a checked post',
  'Author': <String, Object?>{
    'Node': <String, Object?>{'Pubkey': 'authorpk'},
  },
  'Timestamp': '2026-01-01T00:00:00Z',
};

Post _postWithCheck(Map<String, Object?>? attachedCheck) {
  return PostSerializer.fromEngagement(_noteJson(), <String, Object?>{
    'repostCount': 0,
    'numRaters': 0,
    if (attachedCheck != null) 'attachedCheck': attachedCheck,
  });
}

Future<MockHyfaeEngine> _pumpCard(WidgetTester tester, Post post) async {
  final MockHyfaeEngine engine = await pumpLocalizedApp(
    tester,
    Scaffold(
      body: ListView(children: <Widget>[TwitterPostCard(post: post)]),
    ),
    // The article screen the marker opens: an empty revision list
    // settles fast and honestly ("no revisions yet") without a
    // forever-spinning progress indicator.
    responses: <String, Map<String, Object?>>{
      'wiki.listRevisions': <String, Object?>{'revisions': <Object>[]},
    },
  );
  await tester.pumpAndSettle();
  return engine;
}

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  test('attachedCheck parses the wire marker', () {
    final Post post = _postWithCheck(<String, Object?>{
      'authorPubkey': _checkAuthor,
      'dTag': 'atlas',
      'tier': 'prominent',
      'revisedAt': 1770000000,
    });
    final AttachedCheck check = post.attachedCheck!;
    expect(check.authorPubkey, _checkAuthor);
    expect(check.dTag, 'atlas');
    expect(check.tier, 'prominent');
    expect(check.revisedAt, 1770000000);
  });

  test('attachedCheck is null when the row carries none', () {
    expect(_postWithCheck(null).attachedCheck, isNull);
  });

  testWidgets('a prominent check renders the marker and opens the article', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      _postWithCheck(<String, Object?>{
        'authorPubkey': _checkAuthor,
        'dTag': 'atlas',
        'tier': 'prominent',
        'revisedAt': 1770000000,
      }),
    );

    // The marker row: the d-tag label plus this viewer's tier.
    expect(find.textContaining('atlas'), findsOneWidget);
    expect(find.text('well supported'), findsOneWidget);

    // Tapping opens the article reader at the check's article.
    await tester.tap(find.textContaining('checked by'));
    await tester.pumpAndSettle();
    expect(find.byType(WikiArticleScreen), findsOneWidget);
  });

  testWidgets('a hidden check renders no marker', (WidgetTester tester) async {
    await _pumpCard(
      tester,
      _postWithCheck(<String, Object?>{
        'authorPubkey': _checkAuthor,
        'dTag': 'atlas',
        'tier': 'hidden',
      }),
    );

    // Nothing: hiding the check from this viewer is what the hidden
    // tier means.
    expect(find.textContaining('checked by'), findsNothing);
    expect(find.text('well supported'), findsNothing);
  });

  testWidgets('a post without an attachment renders no marker', (
    WidgetTester tester,
  ) async {
    await _pumpCard(tester, _postWithCheck(null));
    expect(find.textContaining('checked by'), findsNothing);
  });
}
