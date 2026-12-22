import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Future<List<EngineRequest>> _openModeration(
  WidgetTester tester, {
  required Map<String, Object?> cw,
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    'app_locale_preference': 'en',
  });
  await tester.binding.setSurfaceSize(const Size(600, 2400));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  final requests = <EngineRequest>[];
  await pumpLocalizedApp(
    tester,
    const Scaffold(body: SettingsScreen()),
    responses: <String, Map<String, Object?>>{
      'moderation.cwSettings.get': cw,
      'moderation.cwCategories': <String, Object?>{
        'categories': <Object?>[
          <String, Object?>{'value': 'cw-food', 'count': 2},
        ],
      },
    },
    onSend: requests.add,
  );
  await tester.pumpAndSettle();
  await tester.tap(find.text('Moderation'));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Content-warning responses'));
  await tester.pumpAndSettle();
  return requests;
}

void main() {
  testWidgets('default CW action and synonyms round-trip through settings', (
    WidgetTester tester,
  ) async {
    final requests = await _openModeration(
      tester,
      cw: <String, Object?>{
        'default': 'show',
        'actions': <String, Object?>{'food': 'show', 'spiders': 'blur'},
        'synonyms': <String, Object?>{'strobe': 'flashing'},
      },
    );
    expect(find.text('Content-warning responses'), findsOneWidget);
    expect(find.text('strobe → flashing'), findsOneWidget);
    final ChoiceChip show = tester.widget<ChoiceChip>(
      find.widgetWithText(ChoiceChip, 'Show').first,
    );
    expect(show.selected, isTrue);

    await tester.tap(find.widgetWithText(ChoiceChip, 'Hide').first);
    await tester.pumpAndSettle();
    final write = requests.lastWhere(
      (request) => request.operation == 'cwSettings.set',
    );
    expect(write.payload['default'], 'hide');
    expect(write.payload['actions'], <String, Object?>{
      'food': 'show',
      'spiders': 'blur',
    });
    expect(write.payload['synonyms'], <String, Object?>{'strobe': 'flashing'});
  });

  testWidgets('a user-defined synonym selects its canonical category', (
    WidgetTester tester,
  ) async {
    final requests = await _openModeration(
      tester,
      cw: <String, Object?>{
        'default': 'show',
        'actions': <String, Object?>{},
        'synonyms': <String, Object?>{'strobe': 'flashing'},
      },
    );
    await tester.enterText(find.widgetWithText(TextField, 'Alias'), 'Strobes');
    await tester.enterText(
      find.widgetWithText(TextField, 'Canonical category'),
      'Strobe',
    );
    await tester.tap(find.byTooltip('Add warning synonym'));
    await tester.pumpAndSettle();
    final write = requests.lastWhere(
      (request) => request.operation == 'cwSettings.set',
    );
    expect(write.payload['synonyms'], <String, Object?>{
      'strobe': 'flashing',
      'strobes': 'flashing',
    });
  });
}
