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
    await tester.ensureVisible(find.text(l10n.cwGroupViolence));
    await tester.tap(find.text(l10n.cwGroupViolence));
    await tester.pumpAndSettle();
    await Scrollable.ensureVisible(
      tester.element(find.text(l10n.moderationReasonCwViolence)),
      alignment: 0.5,
    );
    await tester.pump();
    await tester.tap(find.text(l10n.moderationReasonCwViolence));
    await tester.pump();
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
