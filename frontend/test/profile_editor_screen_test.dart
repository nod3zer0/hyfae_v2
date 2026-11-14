import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/profile/profile_editor_screen.dart';

import 'localized_app_harness.dart';

// The profile editor's regression test: opening it must not throw.
// The original bug (found live by the user): _loadCurrent ran from
// initState and read AppLocalizations.of(context) BEFORE the awaits,
// which throws the dependOnInheritedWidget assertion before initState
// completes - the editor crashed on every open.
void main() {
  testWidgets('opening the editor loads the stored profile without '
      'an inherited-lookup assertion', (tester) async {
    await pumpLocalizedApp(
      tester,
      const ProfileEditorScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'profile.get': <String, Object?>{
          'success': true,
          'name': 'nick',
          'avatarUrl': '',
        },
      },
    );
    await tester.pumpAndSettle();
    // One TextField now (the nickname): the avatar URL field is gone
    // (the owner's parity-fix direction — the camera badge on the
    // ring is the one door, carrying the full attachment identity).
    expect(find.byType(TextField), findsOneWidget);
    // The loaded values landed in the field.
    expect(find.widgetWithText(TextField, 'nick'), findsOneWidget);
  });
}
