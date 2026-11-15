import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/twitter/widgets/tag_alias_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Future<void> _tapDeclare(WidgetTester tester, AppLocalizations l10n) async {
  const String region = 'tag-alias-overview-scroll';
  await tester.scrollUntilVisible(
    find.text(l10n.tagAliasDeclareButton).last,
    100,
    scrollable: find.descendant(
      of: find.byKey(const PageStorageKey<String>(region)),
      matching: find.byWidgetPredicate(
        (Widget widget) =>
            widget is Scrollable && widget.restorationId == region,
      ),
    ),
  );
  await tester.pumpAndSettle();
  await tester.tap(find.text(l10n.tagAliasDeclareButton).last);
}

void main() {
  testWidgets('the catalogue creates an alias pair with the existing API', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: '')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': <String, Object?>{
          'declarations': <Object?>[],
          'suggestions': <Object?>[],
          'dismissed': <Object?>[],
          'groups': <Object?>[],
          'withdrawals': <Object?>[],
        },
        'rating.declareAlias': <String, Object?>{'published': true},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );

    expect(
      find.byType(TextField),
      findsNWidgets(2),
      reason: 'catalog-only creation needs a base tag and the other spelling',
    );
    await tester.enterText(find.byType(TextField).first, 'Mycology');
    await tester.enterText(find.byType(TextField).last, 'FUNGI');
    await _tapDeclare(tester, l10n);
    await tester.pumpAndSettle();

    final EngineRequest write = requests.singleWhere(
      (EngineRequest req) => req.operation == 'declareAlias',
    );
    expect(write.payload, <String, Object?>{
      'tagA': 'mycology',
      'tagB': 'fungi',
    });
  });

  testWidgets('the catalogue rejects self-aliasing instead of publishing', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: TagAliasSheet(seedTag: '')),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': <String, Object?>{
          'declarations': <Object?>[],
          'suggestions': <Object?>[],
          'dismissed': <Object?>[],
          'groups': <Object?>[],
          'withdrawals': <Object?>[],
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    await tester.enterText(find.byType(TextField).first, 'same-tag');
    await tester.enterText(find.byType(TextField).last, 'same-tag');
    await _tapDeclare(tester, l10n);
    await tester.pumpAndSettle();
    expect(requests.where((req) => req.operation == 'declareAlias'), isEmpty);
    expect(find.text(l10n.tagAliasNameOtherSpelling), findsOneWidget);
  });
}
