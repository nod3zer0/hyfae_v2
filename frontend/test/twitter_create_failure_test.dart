import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/twitter/twitter_compose_screen.dart';

import 'localized_app_harness.dart';

/// The local-first create flow's honesty contract: the optimistic post
/// stays in the feed (real state, reconciled on the next read), but a
/// FAILED create must reach the composer — its catch shows the failure
/// snackbar. The old shape returned the local placeholder id on every
/// error branch, so the composer treated the failure as success, popped,
/// and the user's post silently never synced.
void main() {
  testWidgets('a failed create surfaces the failure snackbar and keeps '
      'the composer open', (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      const TwitterComposeScreen(),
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
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // The failure snackbar is showing, and the composer did NOT pop —
    // the catch branch's setState(_posting = false) keeps it on screen
    // for a retry.
    final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
    expect(find.textContaining(l10n.composeFailed('')), findsOneWidget);
    expect(find.byType(TwitterComposeScreen), findsOneWidget);
  });
}
