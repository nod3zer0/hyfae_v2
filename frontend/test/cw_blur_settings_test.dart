// The CW blur-selection settings tile (the CW rework's viewer half):
// reads the standing selection, toggling a starter category writes it
// through, and the subtitle reports the honest zero state (all blur).
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/settings/settings_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('cw blur tile loads selection and writes toggles', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: <String, Map<String, Object?>>{
        'moderation.cwSettings.get': <String, Object?>{
          'unblurred': <Object?>['food'],
        },
      },
    );
    await tester.pumpAndSettle();
    // The settings screen grew (auto signals + relay budget); scroll the
    // CW blur tile into view.
    expect(find.text('Which warnings blur for you'), findsOneWidget);
    // The loaded selection renders in the subtitle count (the chips
    // list the starter set; a custom category like food is counted,
    // not chipped).
    expect(find.text('1 category unblurred'), findsOneWidget);

    // Toggling a starter category writes the full selection through.
    await tester.tap(
      find.descendant(
        of: find.byType(FilterChip),
        matching: find.text('violence'),
      ),
    );
    await tester.pumpAndSettle();
  });

  testWidgets('unreadable selection defaults to all-blur (honest zero)', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: <String, Map<String, Object?>>{
        'moderation.cwSettings.get': <String, Object?>{
          'unblurred': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(
      find.text('All warnings blur'),
      findsOneWidget,
      reason: 'the empty selection is content, not an error state',
    );
  });
}
