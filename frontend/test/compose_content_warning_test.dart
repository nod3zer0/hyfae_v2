import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('composer sends selected NIP-36 warning categories', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
      onSend: requests.add,
    );
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await tester.enterText(find.byType(TextField).first, 'warning example');
    await tester.pump();
    await composerAddTag(tester, 'art');
    final cwDropdown = find.byWidgetPredicate(
      (widget) =>
          widget is DropdownButtonFormField<String> &&
          widget.decoration.labelText == l10n.moderationCwSelectCategory,
    );
    await tester.ensureVisible(cwDropdown);
    await tester.tap(cwDropdown);
    await tester.pumpAndSettle();
    await tester.tap(find.text(l10n.moderationReasonCwViolence).last);
    await tester.pumpAndSettle();
    final selectedChip = tester.widget<InputChip>(
      find.widgetWithText(InputChip, l10n.moderationReasonCwViolence),
    );
    expect(selectedChip.selected, isTrue);
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    for (var i = 0; i < 3; i++) {
      await tester.pump(const Duration(milliseconds: 300));
    }

    final create = requests.singleWhere(
      (request) => request.operation == BackendEndpoints.postCreate,
    );
    expect(create.payload['contentWarnings'], <String>['violence']);
  });
}
