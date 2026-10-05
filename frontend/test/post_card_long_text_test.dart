import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// Long posts fold behind a "show more" affordance (the user's
/// report: walls of text in the feed). A post that fits the clamp
/// window renders with no affordance at all; a long one folds and
/// expands on tap.
void main() {
  Post postWithContent(String content) {
    return Post(
      id: 'post-1',
      author: Profile(pubkey: 'a' * 64, nickname: 'alice'),
      content: content,
      timestamp: DateTime.now(),
    );
  }

  Widget host(Post post) => ProviderScope(
        overrides: [
          engineProvider.overrideWithValue(MockHyfaeEngine()),
        ],
        child: MaterialApp(
          // Scrollable: the real feed scrolls, so an expanded card
          // grows past the viewport without erroring — the test host
          // must allow the same or every expansion overflows the
          // fixed test surface.
          home: Scaffold(
            body: SingleChildScrollView(
              child: TwitterPostCard(post: post),
            ),
          ),
        ),
      );

  testWidgets('a long post folds behind show more and expands on tap',
      (tester) async {
    final String wall = List<String>.filled(60, 'paragraph of text').join('\n');
    await tester.pumpWidget(host(postWithContent(wall)));
    // The overflow measurement lands via a post-frame callback: one
    // extra pump lets the fold state settle before asserting.
    await tester.pump();

    // The fold exists: the affordance renders.
    expect(find.text('show more'), findsOneWidget);

    // The full text is NOT laid out while folded (clamped).
    final Text prose = tester.widget<Text>(
      find.text(wall),
    );
    expect(prose.maxLines, 8, reason: 'folded prose is clamped to the window');

    await tester.tap(find.text('show more'));
    await tester.pumpAndSettle();

    final Text expanded = tester.widget<Text>(find.text(wall));
    expect(expanded.maxLines, isNull, reason: 'expanded prose is unclamped');
    expect(find.text('show less'), findsOneWidget);

    // And it folds back — the affordance may sit below the fold once
    // the text expanded, so bring it into view first.
    await tester.ensureVisible(find.text('show less'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('show less'));
    await tester.pumpAndSettle();
    expect(find.text('show more'), findsOneWidget);
  });

  testWidgets('a short post renders no affordance', (tester) async {
    await tester.pumpWidget(host(postWithContent('fits the window')));
    await tester.pumpAndSettle();
    expect(find.text('show more'), findsNothing);
  });
}
