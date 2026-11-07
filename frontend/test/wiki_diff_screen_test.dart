import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/wiki/wiki_diff_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('revision diff preserves raw wikilink syntax', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const WikiDiffScreen(
        primaryLabel: 'Original',
        primaryContent: 'Read [[Original Article]].',
        alternateLabel: 'Proposal',
        alternateContent: 'Read [[Proposed Article]].',
      ),
    );
    await tester.pumpAndSettle();

    // This is a revision comparison, not an article reading path. Both
    // source texts remain literal, including the double-bracket markers.
    expect(find.text('Read [[Original Article]].'), findsOneWidget);
    expect(find.text('Read [[Proposed Article]].'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
