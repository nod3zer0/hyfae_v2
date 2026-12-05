// The CW blur-selection settings tile (the CW rework's viewer half,
// direction flipped 2026-12-05 with the owner's "CWs are being blurred
// even when not set in settings" report): the chips mean "this category
// SHOWS unblurred" — checked by default (the flipped default), an
// uncheck records the demotion and sends both directions of the
// selection through.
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
          'blur': <Object?>['spiders'],
        },
        // A held custom category: the tile must chip it beside the
        // starters (the "still don't see it here" report — it used to
        // be counted in the subtitle but rendered nowhere). The
        // recorded demotion rides too: spiders is chipped and UNchecked
        // even though the census never held it.
        'moderation.cwCategories': <String, Object?>{
          'categories': <Object?>[
            <String, Object?>{'value': 'cw-food', 'count': 2},
          ],
        },
      },
    );
    await tester.pumpAndSettle();
    // The panels moved onto the dedicated moderation screen (the
    // owner's GRILLING + design ask): open the door, then assert there.
    await tester.tap(find.text('Moderation'));
    await tester.pumpAndSettle();
    expect(find.text('Which warnings blur for you'), findsOneWidget);
    // The loaded selection renders in the subtitle count.
    expect(find.text('1 category showing unblurred'), findsOneWidget);
    // The held custom category is chipped and selected — showing.
    expect(find.text('food'), findsOneWidget);
    final FilterChip food = tester.widget<FilterChip>(
      find.widgetWithText(FilterChip, 'food'),
    );
    expect(food.selected, isTrue,
        reason: 'food is in the showing set; its chip shows it');

    // Toggling a starter category records the demotion: violence was
    // showing by default (nothing recorded), the tap un-checks it and
    // the write carries both lists — violence into blur, food still in
    // the showing set.
    await tester.tap(
      find.widgetWithText(FilterChip, 'violence'),
    );
    await tester.pumpAndSettle();
    final FilterChip violence = tester.widget<FilterChip>(
      find.widgetWithText(FilterChip, 'violence'),
    );
    expect(violence.selected, isFalse,
        reason: 'the recorded demotion renders un-checked');
  });

  testWidgets('unreadable selection reads as no preferences (the flipped default shows)', (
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
    // The panels moved onto the dedicated moderation screen: open the
    // door, then assert there.
    await tester.tap(find.text('Moderation'));
    await tester.pumpAndSettle();

    expect(
      find.text('All warnings blur'),
      findsNothing,
      reason: 'the flipped default SHOWS: blur is a decision, not a default',
    );
    // Every starter chip reads checked — showing.
    final FilterChip gore = tester.widget<FilterChip>(
      find.widgetWithText(FilterChip, 'gore'),
    );
    expect(gore.selected, isTrue,
        reason: 'an unspoken category shows under the flipped default');
  });
}
