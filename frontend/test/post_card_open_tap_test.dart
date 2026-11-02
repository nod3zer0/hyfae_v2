// The post card's OPEN gesture. The prose sits inside a SelectionArea
// (sketch-gaps ticket 01), which claims single taps that land on glyphs —
// until the card grew its own prose-level open tap, a reader tapping a
// post's body got nothing at all (probed in both bindings: prose tap
// opened=0, margin tap opened=1). These two assertions pin the split:
// prose tap opens, the show-more affordance still expands instead.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('a tap on the prose OPENS the post', (WidgetTester tester) async {
    int opened = 0;
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            TwitterPostCard(
              post: Post(
                id: 'post1',
                author: Profile(pubkey: 'a' * 64, nickname: 'Alice'),
                content:
                    'a long enough piece of prose to give the tap a word to land on, and then some more words to be sure',
                timestamp: DateTime.now(),
              ),
              onOpen: () => opened++,
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.textContaining('a long enough piece'));
    await tester.pumpAndSettle();
    expect(
      opened,
      1,
      reason: 'the body is the biggest open target the card has',
    );
  });

  testWidgets('the show-more affordance still EXPANDS, not opens', (
    WidgetTester tester,
  ) async {
    int opened = 0;
    final String long = List<String>.filled(60, 'filler words').join(' ');
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            TwitterPostCard(
              post: Post(
                id: 'post1',
                author: Profile(pubkey: 'a' * 64, nickname: 'Alice'),
                content: long,
                timestamp: DateTime.now(),
              ),
              onOpen: () => opened++,
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('show more'));
    await tester.pumpAndSettle();
    expect(opened, 0, reason: 'expanding is not leaving');
    expect(
      find.text('show less'),
      findsOneWidget,
      reason:
          'the affordance still belongs to the fold, innermost in the arena',
    );
  });
}
