import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/profile/profile_editor_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets(
    'opening the editor loads the stored profile without an assertion',
    (tester) async {
      await pumpLocalizedApp(
        tester,
        const ProfileEditorScreen(),
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'localkey',
            'npub': 'npub1localidentity0000000000000000000000',
          },
          'profile.get': <String, Object?>{
            'name': 'nick',
            'avatarUrl': '',
            'about': 'Comics from Brno',
            'website': 'https://artist.example',
          },
        },
      );
      await tester.pumpAndSettle();
      // Three fields now: nickname, about, and website. The avatar URL
      // field stays gone; the camera badge owns attachment upload.
      expect(find.byType(TextField), findsNWidgets(3));
      expect(find.widgetWithText(TextField, 'nick'), findsOneWidget);
      expect(
        find.widgetWithText(TextField, 'Comics from Brno'),
        findsOneWidget,
      );
      expect(
        find.widgetWithText(TextField, 'https://artist.example'),
        findsOneWidget,
      );
    },
  );

  testWidgets('editor saves about and website through profile.set', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const ProfileEditorScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'profile.get': <String, Object?>{'name': 'nick', 'avatarUrl': ''},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(1), 'Comics from Brno');
    await tester.enterText(
      find.byType(TextField).at(2),
      'https://artist.example',
    );
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final set = requests.singleWhere((r) => r.operation == 'set');
    expect(set.module, 'profile');
    expect(set.payload['about'], 'Comics from Brno');
    expect(set.payload['website'], 'https://artist.example');
  });
}
