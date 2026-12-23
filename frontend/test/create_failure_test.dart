import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/shared/providers/authored_delivery_provider.dart';

import 'localized_app_harness.dart';

/// A failed create keeps the authored draft in the shared delivery store,
/// marked failed with its engine error. Publication is background work: the
/// old composer-blocking snackbar is no longer the only place failure exists.
void main() {
  testWidgets('a failed create retains an optimistic failed post for retry', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
      },
      failures: <String, Map<String, Object?>>{
        'post.create': <String, Object?>{'message': 'engine says no'},
      },
    );

    await tester.enterText(find.byType(TextField).first, 'hello world');
    // The frame the draft needs: submit is disabled until there is
    // something to send, and `enterText` does not pump, so without this
    // the tap would land on the still-disabled button from the previous
    // build (a human's tap always comes after a frame).
    await tester.pump();
    // ADR 0029's gate refuses an untagged submit, so this test (about
    // what the engine answers *after* a well-formed create) tags first.
    await composerAddTag(tester, 'ffi');
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    // Small bounded pumps, not pumpAndSettle: a tagged composer keeps
    // the related rail and the tag-suggest debounce rescheduling work,
    // and settle's 1-second steps then burn the snack-bar's 4 s display
    // before the assert below ever runs. Three 300 ms frames cover the
    // mocked error reply (it rides the first microtask) and the
    // snack-bar's entrance without outrunning its lifetime.
    for (var i = 0; i < 3; i++) {
      await tester.pump(const Duration(milliseconds: 300));
    }

    final container = ProviderScope.containerOf(
      tester.element(find.byType(MaterialApp)),
    );
    final action = container.read(authoredDeliveryProvider).values.single;
    expect(action.status, AuthoredDeliveryStatus.failed);
    expect(action.post!.content, 'hello world');
    expect(action.error, contains('engine says no'));
    final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
    expect(find.textContaining(l10n.composeFailed('')), findsNothing);
  });

  testWidgets(
    'an untagged submit asks for a tag and sends nothing (ADR 0029)',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = <EngineRequest>[];
      await pumpLocalizedApp(tester, const ComposeScreen(), onSend: sent.add);

      await tester.enterText(find.byType(TextField).first, 'hello world');
      await tester.pump();
      await tester.ensureVisible(find.text('Sprout'));
      await tester.tap(find.text('Sprout'));
      await tester.pump();

      // The warning names the missing piece, nothing goes to the engine,
      // and the draft stays open to add one.
      final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
      expect(find.text(l10n.composeTagWarning), findsOneWidget);
      expect(
        sent.where(
          (EngineRequest r) => r.operation == BackendEndpoints.postCreate,
        ),
        isEmpty,
      );
      expect(find.byType(ComposeScreen), findsOneWidget);
    },
  );
}
