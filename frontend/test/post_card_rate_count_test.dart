// Ticket 09 finding 4: the Rate button carries the post's rater count
// (the wire's numRaters, parsed into Post.likeCount), the way other
// social networks keep a popularity deck next to the action - and an
// unrated post renders the bare word, never "Rate (0 raters)".
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

import 'localized_app_harness.dart';

void main() {
  Widget card({int likeCount = 0}) {
    return Scaffold(
      body: ListView(
        children: <Widget>[
          TwitterPostCard(
            post: Post(
              id: 'post1',
              author: Profile(pubkey: 'a' * 64, nickname: 'Alice'),
              content: 'a post',
              timestamp: DateTime.now(),
              likeCount: likeCount,
            ),
          ),
        ],
      ),
    );
  }

  testWidgets('a rated post counts its raters by the Rate action', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(tester, card(likeCount: 3));
    await tester.pumpAndSettle();
    expect(find.text('Rate (3 raters)'), findsOneWidget);
  });

  testWidgets('a single rater reads as one', (WidgetTester tester) async {
    await pumpLocalizedApp(tester, card(likeCount: 1));
    await tester.pumpAndSettle();
    expect(find.text('Rate (1 rater)'), findsOneWidget);
  });

  testWidgets('an unrated post keeps the bare word - absence, not a zero', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(tester, card());
    await tester.pumpAndSettle();
    expect(find.text('Rate'), findsOneWidget);
    expect(find.textContaining('Rate ('), findsNothing);
  });
}
