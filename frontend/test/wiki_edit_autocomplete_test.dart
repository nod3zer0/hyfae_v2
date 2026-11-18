import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_edit_screen.dart';
import 'package:frontend/modules/wiki/widgets/wiki_wikilink_autocomplete.dart';

import 'localized_app_harness.dart';

/// The editor's [[ autocomplete (ticket 03): typing inside a [[...]]
/// span surfaces locally-held articles (wiki.search, debounced); tapping
/// a row replaces the span with the collision-proof [[Title@id]] form.
void main() {
  Map<String, Map<String, Object?>> responses() =>
      <String, Map<String, Object?>>{
        'wiki.search': <String, Object?>{
          'revisions': <Object?>[
            <String, Object?>{
              'id': 'rev-target',
              'dTag': 'mushroom-identification',
              'title': 'Mushroom Identification',
              'content': '# Heading\n\nSpore prints and cap morphology.',
              'authorPubkey': 'b' * 64,
              'createdAt': 1770000001,
            },
          ],
          'consultedRelays': <String>[],
        },
      };

  Future<void> pumpEditor(WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      const WikiEditScreen(isNewArticle: true),
      responses: responses(),
    );
    await tester.pumpAndSettle();
  }

  /// The markdown body field: the only expands:true TextField (the
  /// title and tag inputs don't expand).
  Finder markdownField() =>
      find.byWidgetPredicate((Widget w) => w is TextField && w.expands == true);

  testWidgets('typing inside [[ opens the suggestion overlay', (
    WidgetTester tester,
  ) async {
    await pumpEditor(tester);

    await tester.enterText(markdownField(), 'see [[Mushroom');
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pumpAndSettle();

    // The debounce (250ms) has elapsed and the search answered.
    expect(find.byType(WikilinkAutocompleteOverlay), findsOneWidget);
    expect(find.text('Mushroom Identification'), findsOneWidget);
    // The snippet row: the first non-heading line.
    expect(find.textContaining('Spore prints'), findsOneWidget);
  });

  testWidgets('tapping a suggestion replaces the span with [[Title@id]]', (
    WidgetTester tester,
  ) async {
    await pumpEditor(tester);

    await tester.enterText(markdownField(), 'see [[Mushroom');
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Mushroom Identification'));
    await tester.pumpAndSettle();

    // The span was replaced by the id form; the overlay is gone.
    final TextEditingController controller =
        (markdownField().evaluate().single.widget as TextField).controller!;
    expect(controller.text, 'see [[Mushroom Identification@rev-target]]');
    expect(find.byType(WikilinkAutocompleteOverlay), findsNothing);
    // The caret sits right after the closing brackets.
    expect(controller.selection.extentOffset, controller.text.length);
  });

  testWidgets('typing outside a span keeps the overlay hidden', (
    WidgetTester tester,
  ) async {
    await pumpEditor(tester);

    await tester.enterText(markdownField(), 'plain text, no brackets');
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pumpAndSettle();

    expect(find.byType(WikilinkAutocompleteOverlay), findsNothing);
  });
}
