// The one-time name step after a create (live report 2026-10-29: a create
// never asked). Pinned here: the step is skippable on purpose and what a save
// actually sends, none of which the screen's own prose can prove by being on
// it. The flow half - that the app hands the reader to this screen right after
// the phrase - is pinned in account_screen_test.dart, next to the flag it is
// wired through.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_name_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  testWidgets('an empty name is nothing to publish, so Publish stays off', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      AccountNameScreen(onDone: () {}),
      responses: const <String, Map<String, Object?>>{},
    );
    await tester.pumpAndSettle();

    final FilledButton save = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, l10n.accountNameActionSave),
    );
    expect(save.onPressed, isNull);

    await tester.enterText(find.byType(TextFormField), ' Marta ');
    await tester.pump();
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, l10n.accountNameActionSave),
          )
          .onPressed,
      isNotNull,
    );
  });

  testWidgets('publish sends the trimmed name, then ends the step', (
    WidgetTester tester,
  ) async {
    int done = 0;
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountNameScreen(onDone: () => done++),
      onSend: sent.add,
    );

    expect(find.text(l10n.accountNameTitle), findsOneWidget);
    expect(find.text(l10n.accountNameBody), findsOneWidget);

    await tester.enterText(find.byType(TextFormField), ' Marta ');
    await tester.pump();
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountNameActionSave),
    );
    await tester.pumpAndSettle();

    // The request the whole screen exists to make, and the contents it is
    // made with: profile.set, self's name, whitespace that was typed past the
    // name nowhere in it.
    expect(
      sent.where(
        (EngineRequest r) =>
            r.module == 'profile' && r.operation == 'set',
      ),
      hasLength(1),
    );
    final Map<String, Object?> payload = sent
        .firstWhere(
          (EngineRequest r) => r.module == 'profile' && r.operation == 'set',
        )
        .payload;
    expect(payload['name'], 'Marta');
    expect(done, 1);
  });

  testWidgets('a failed publish stays put, says so, and keeps the name', (
    WidgetTester tester,
  ) async {
    int done = 0;
    await pumpLocalizedApp(
      tester,
      AccountNameScreen(onDone: () => done++),
      failures: <String, Map<String, Object?>>{
        'profile.set': <String, Object?>{'message': 'store closed'},
      },
    );
    await tester.pumpAndSettle();

    await tester.enterText(find.byType(TextFormField), 'Marta');
    await tester.pump();
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountNameActionSave),
    );
    await tester.pumpAndSettle();

    expect(done, 0);
    expect(find.textContaining('store closed'), findsOneWidget);
    // A retry is one tap, not a re-type: the node, not the draft, was the
    // thing that failed, so the draft is still standing where it was typed.
    expect(
      tester.widget<TextFormField>(find.byType(TextFormField)).controller!.text,
      'Marta',
    );
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, l10n.accountNameActionSave),
          )
          .onPressed,
      isNotNull,
    );
  });

  testWidgets('skipping ends the step without sending a thing', (
    WidgetTester tester,
  ) async {
    int done = 0;
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountNameScreen(onDone: () => done++),
      onSend: sent.add,
    );

    await tester.tap(find.text(l10n.accountNameActionSkip));
    await tester.pumpAndSettle();

    expect(done, 1);
    expect(
      sent.where(
        (EngineRequest r) =>
            r.module == 'profile' && r.operation == 'set',
      ),
      isEmpty,
    );
  });
}
