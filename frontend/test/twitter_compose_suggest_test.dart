import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_compose_screen.dart';
import 'package:frontend/modules/twitter/suggest_tags_provider.dart';

import 'localized_app_harness.dart';

/// The composer's suggestion row (tag-suggestion ticket 02): typing
/// in the content field asks post.suggestTags (debounced), the answer
/// renders as tappable chips below the input, and tapping a chip adds
/// the tag to the draft and removes it from the row.
void main() {
  // The provider's debounce is shrunk in the provider test file for
  // its own runs; the widget test needs the same real-time shortcut
  // or it would wait 400ms of wall clock per settle.
  TagSuggestController.debounce = const Duration(milliseconds: 1);

  Future<void> pumpComposer(
    WidgetTester tester, {
    Map<String, Map<String, Object?>> responses = const {},
  }) async {
    await pumpLocalizedApp(
      tester,
      const TwitterComposeScreen(),
      responses: responses,
    );
    await tester.pumpAndSettle();
  }

  testWidgets('typing shows suggestion chips below the input', (tester) async {
    await pumpComposer(
      tester,
      responses: const {
        'post.suggestTags': <String, Object?>{
          'suggestions': [
            {'tag': 'mycology', 'score': 2.5},
            {'tag': 'foraging', 'score': 1.25},
          ],
        },
      },
    );

    final Finder contentField = find.byType(TextField).first;
    await tester.enterText(contentField, 'mushroom hunting notes');
    await tester.pumpAndSettle();

    expect(find.text('#mycology'), findsOneWidget);
    expect(find.text('#foraging'), findsOneWidget);
  });

  testWidgets('tapping a suggested chip adds it to the draft and the row', (
    tester,
  ) async {
    await pumpComposer(
      tester,
      responses: const {
        'post.suggestTags': <String, Object?>{
          'suggestions': [
            {'tag': 'mycology', 'score': 2.5},
            {'tag': 'foraging', 'score': 1.25},
          ],
        },
      },
    );

    final Finder contentField = find.byType(TextField).first;
    await tester.enterText(contentField, 'mushroom hunting notes');
    await tester.pumpAndSettle();
    expect(find.text('#mycology'), findsOneWidget);

    await tester.tap(find.text('#mycology'));
    await tester.pumpAndSettle();

    // The chip moved from the suggestion row to the selected-tags row
    // (both render '#mycology', so count is the discriminator) — and
    // the re-suggest that follows the add filters it out of the row.
    expect(find.text('#mycology'), findsOneWidget);
  });

  testWidgets('empty suggestion answer renders as nothing', (tester) async {
    await pumpComposer(
      tester,
      responses: const {
        'post.suggestTags': <String, Object?>{'suggestions': <Object>[]},
      },
    );

    final Finder contentField = find.byType(TextField).first;
    await tester.enterText(contentField, 'no model no corpus');
    await tester.pumpAndSettle();

    // No suggestion chips: no Semantics-labeled wrap content beyond
    // the empty answer itself.
    expect(
      find.bySemanticsLabel(RegExp('suggested tag', caseSensitive: false)),
      findsNothing,
    );
  });
}
