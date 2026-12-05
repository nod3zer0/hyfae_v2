import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/widgets/content_warning_picker.dart';
import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('custom CW is created with normalized wire and separate reason', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ModerationSheet(postId: 'root', authorNickname: 'Alice'),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    // Cold node still gets starter categories and a real add-new control.
    expect(find.text(l10n.moderationReasonCwViolence), findsOneWidget);
    await tester.tap(find.text(l10n.moderationCwAdd));
    await tester.pump();
    await tester.enterText(
      find.byWidgetPredicate(
        (Widget w) =>
            w is TextField &&
            w.decoration?.hintText == l10n.moderationCwCustomHint,
      ),
      'Alien Sightings',
    );
    await tester.tap(find.byIcon(Icons.check));
    await tester.pump();

    // Prose reason is independent of the content-warning category.
    await tester.enterText(
      find.byWidgetPredicate(
        (Widget w) =>
            w is TextField &&
            w.decoration?.hintText == l10n.moderationReasonHint,
      ),
      'Context to explain, not the category',
    );
    await tester.ensureVisible(find.text(l10n.moderationSubmitReport));
    await tester.tap(find.text(l10n.moderationSubmitReport));
    await tester.pumpAndSettle();

    final EngineRequest flag = requests.singleWhere(
      (EngineRequest req) =>
          req.module == 'moderation' && req.operation == 'flag',
    );
    expect(flag.payload, <String, Object?>{
      'postId': 'root',
      'namespace': 'annotation',
      'value': 'cw-alien-sightings',
      'reason': 'Context to explain, not the category',
    });
  });

  testWidgets('an existing CW is selected, not duplicated', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    String? selected;
    await pumpLocalizedApp(
      tester,
      StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => Scaffold(
          body: ContentWarningPicker(
            selected: selected,
            onSelected: (String? category) =>
                setState(() => selected = category),
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{
          'categories': <Object?>[
            <String, Object?>{'value': 'cw-elephants', 'count': 4},
          ],
        },
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text(l10n.moderationCwAdd));
    await tester.pump();
    await tester.enterText(find.byType(TextField), ' Elephants ');
    await tester.tap(find.byIcon(Icons.check));
    await tester.pump();
    expect(selected, 'elephants');
    expect(find.text('elephants'), findsOneWidget);
  });

  testWidgets('a never-held custom category stays visible once picked', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    String? selected;
    await pumpLocalizedApp(
      tester,
      StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => Scaffold(
          body: ContentWarningPicker(
            selected: selected,
            onSelected: (String? category) =>
                setState(() => selected = category),
          ),
        ),
      ),
      // No held labels at all: the seen list carries nothing, so the
      // typed category exists only in the pending selection. This is
      // where it used to vanish — picked, then rendered nowhere.
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{
          'categories': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text(l10n.moderationCwAdd));
    await tester.pump();
    await tester.enterText(find.byType(TextField), 'Chemical Burns');
    await tester.tap(find.byIcon(Icons.check));
    await tester.pumpAndSettle();
    expect(selected, 'chemical-burns');
    // The chip the user just picked must be on screen, selected — not
    // only in the state the submit reads.
    expect(find.text('chemical-burns'), findsOneWidget);
  });

  testWidgets('the add-content-warning entry shows no report form', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ModerationSheet(
          postId: 'root',
          authorNickname: 'Alice',
          preselectCw: true,
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    // Its own frame, named for its intent: not "Report post".
    expect(find.text(l10n.moderationCwTitle), findsOneWidget);
    expect(find.text(l10n.moderationReportPost), findsNothing);
    // The report form's parts stay out: target checkboxes, reason
    // groups, custom-value field, block section.
    expect(find.text(l10n.moderationTargetAuthor), findsNothing);
    expect(find.text(l10n.moderationTargetPost), findsNothing);
    expect(find.text(l10n.moderationTargetMedia), findsNothing);
    expect(find.text(l10n.moderationReasonSpam), findsNothing);
    expect(find.text(l10n.moderationCustomValueHint), findsNothing);
    expect(find.text(l10n.moderationBlockTagSection), findsNothing);
    // The picker itself is the vocabulary, and the submit speaks the
    // attach verb with its warning glyph.
    expect(find.text(l10n.moderationCwSection), findsOneWidget);
    expect(find.text(l10n.moderationCwSubmit), findsOneWidget);
  });
}

