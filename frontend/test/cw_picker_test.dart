import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/widgets/content_warning_picker.dart';
import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Future<void> _pickCategory(
  WidgetTester tester,
  AppLocalizations l10n,
  String label,
) async {
  final dropdown = find.byWidgetPredicate(
    (widget) =>
        widget is DropdownButtonFormField<String> &&
        widget.decoration.labelText == l10n.moderationCwSelectCategory,
  );
  await tester.tap(dropdown);
  await tester.pumpAndSettle();
  if (label == l10n.moderationReasonCwSpoilers) {
    for (var i = 0; i < 14; i++) {
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
      await tester.pump();
    }
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
  } else {
    await tester.tap(find.text(label).last);
  }
  await tester.pumpAndSettle();
}

Future<void> _addCustom(
  WidgetTester tester,
  AppLocalizations l10n,
  String text,
) async {
  await tester.tap(find.text(l10n.moderationCwAdd));
  await tester.pump();
  await tester.enterText(
    find.byWidgetPredicate(
      (Widget w) =>
          w is TextField &&
          w.decoration?.hintText == l10n.moderationCwCustomHint,
    ),
    text,
  );
  await tester.ensureVisible(find.byIcon(Icons.check));
  await tester.tap(find.byIcon(Icons.check));
  await tester.pump();
}

void main() {
  testWidgets('custom CW is created with normalized wire and separate reason', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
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
    await _addCustom(tester, l10n, 'Alien Sightings');
    await tester.enterText(
      find.byWidgetPredicate(
        (Widget w) =>
            w is TextField &&
            w.decoration?.hintText == l10n.moderationReasonHint,
      ),
      'Context to explain, not the category',
    );
    await tester.ensureVisible(find.text(l10n.moderationCwSubmit));
    await tester.tap(find.text(l10n.moderationCwSubmit));
    await tester.pumpAndSettle();

    final flag = requests.singleWhere(
      (request) =>
          request.module == 'moderation' && request.operation == 'flag',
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
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    final selected = <String>{};
    await pumpLocalizedApp(
      tester,
      StatefulBuilder(
        builder: (context, setState) => Scaffold(
          body: ContentWarningPicker(
            selected: selected,
            onSelected: (category) => setState(() => selected.add(category)),
            onDeselected: (category) =>
                setState(() => selected.remove(category)),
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
    await _addCustom(tester, l10n, ' Elephants ');
    expect(selected, <String>{'elephants'});
    expect(find.text('elephants'), findsOneWidget);
  });

  testWidgets('a never-held custom category stays visible once picked', (
    WidgetTester tester,
  ) async {
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    final selected = <String>{};
    await pumpLocalizedApp(
      tester,
      StatefulBuilder(
        builder: (context, setState) => Scaffold(
          body: ContentWarningPicker(
            selected: selected,
            onSelected: (category) => setState(() => selected.add(category)),
            onDeselected: (category) =>
                setState(() => selected.remove(category)),
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
    );
    await tester.pumpAndSettle();
    await _addCustom(tester, l10n, 'Chemical Burns');
    expect(selected, <String>{'chemical-burns'});
    final chip = tester.widget<InputChip>(
      find.widgetWithText(InputChip, 'chemical-burns'),
    );
    expect(chip.selected, isTrue);
  });

  testWidgets('several picked categories fan out one flag per category', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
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
        'moderation.cwCategories': <String, Object?>{
          'categories': <Object?>[
            <String, Object?>{'value': 'cw-flashing', 'count': 1},
          ],
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    await _pickCategory(tester, l10n, l10n.moderationReasonCwGore);
    await _addCustom(tester, l10n, 'Strobes');
    await tester.ensureVisible(find.text(l10n.moderationCwSubmit));
    await tester.tap(find.text(l10n.moderationCwSubmit));
    await tester.pumpAndSettle();

    final flags = requests.where(
      (request) =>
          request.module == 'moderation' && request.operation == 'flag',
    );
    expect(flags.map((request) => request.payload['value']), <Object?>[
      'cw-gore',
      'cw-strobes',
    ]);
  });

  testWidgets('the warning flow picks categories without a report catalog', (
    WidgetTester tester,
  ) async {
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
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
    );
    await tester.pumpAndSettle();
    expect(find.text(l10n.moderationCwTitle), findsOneWidget);
    expect(find.text(l10n.moderationReasonSpam), findsNothing);
    expect(find.byType(DropdownButtonFormField<String>), findsOneWidget);
    expect(find.byType(ExpansionTile), findsNothing);

    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ModerationSheet(postId: 'root', authorNickname: 'Alice'),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byType(DropdownButtonFormField<String>), findsNothing);
  });

  testWidgets('a user synonym composes the canonical warning', (
    WidgetTester tester,
  ) async {
    final selected = <String>{};
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      StatefulBuilder(
        builder: (context, setState) => Scaffold(
          body: ContentWarningPicker(
            selected: selected,
            onSelected: (category) => setState(() => selected.add(category)),
            onDeselected: (category) =>
                setState(() => selected.remove(category)),
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
        'moderation.cwSettings.get': <String, Object?>{
          'default': 'show',
          'actions': <String, Object?>{},
          'synonyms': <String, Object?>{'strobe': 'flashing'},
        },
      },
    );
    await tester.pumpAndSettle();
    await _addCustom(tester, l10n, 'Strobe');
    expect(selected, <String>{'flashing'});
  });

  testWidgets('dropdown selection highlights and submits spoilers', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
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
    await _pickCategory(tester, l10n, l10n.moderationReasonCwSpoilers);
    final chip = tester.widget<InputChip>(
      find.widgetWithText(InputChip, l10n.moderationReasonCwSpoilers),
    );
    expect(chip.selected, isTrue);

    await tester.ensureVisible(find.text(l10n.moderationCwSubmit));
    await tester.tap(find.text(l10n.moderationCwSubmit));
    await tester.pumpAndSettle();
    final flag = requests.singleWhere(
      (request) =>
          request.module == 'moderation' && request.operation == 'flag',
    );
    expect(flag.payload['value'], 'cw-spoilers');
  });
}
