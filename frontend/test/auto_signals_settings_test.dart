// The auto topic-signal toggle (network-pooling ticket 03's settings
// half): the switch persists to SharedPreferences, arms the topic
// module's worker with topic.autoSignals on toggle and on boot, and
// stays off until the reader opts in.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/settings/settings_screen.dart';

import 'localized_app_harness.dart';

const Map<String, Map<String, Object?>> _responses = <String, Map<String, Object?>>{
  'topic.autoSignals': <String, Object?>{'success': true},
};

Finder _autoSignalsTile() =>
    find.widgetWithText(SwitchListTile, 'Auto relay signals');

void main() {
  testWidgets('default is off; toggling on persists and sends the op', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    final List<Map<String, Object?>> sent = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: _responses,
      onSend: (request) {
        if (request.module == 'topic' &&
            request.operation == 'autoSignals') {
          sent.add(
            (request.payload as Map<String, Object?>?) ??
                <String, Object?>{},
          );
        }
      },
    );
    await tester.pumpAndSettle();

    expect(_autoSignalsTile(), findsOneWidget);
    final SwitchListTile tile = tester.widget(_autoSignalsTile());
    expect(tile.value, isFalse, reason: 'a fresh device starts opted out');

    await tester.tap(_autoSignalsTile());
    await tester.pumpAndSettle();

    final SwitchListTile after = tester.widget(_autoSignalsTile());
    expect(after.value, isTrue);
    expect(sent, hasLength(1));
    expect(sent.single['enabled'], isTrue);
  });

  testWidgets('a stored true re-arms the worker on boot', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
      'autoSignalsEnabled': true,
    });
    final List<Map<String, Object?>> sent = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: _responses,
      onSend: (request) {
        if (request.module == 'topic' &&
            request.operation == 'autoSignals') {
          sent.add(
            (request.payload as Map<String, Object?>?) ??
                <String, Object?>{},
          );
        }
      },
    );
    await tester.pumpAndSettle();

    final SwitchListTile tile = tester.widget(_autoSignalsTile());
    expect(tile.value, isTrue, reason: 'the stored preference renders on');
    expect(sent, hasLength(1), reason: 'the boot re-arm sends the op');
    expect(sent.single['enabled'], isTrue);
  });

  testWidgets('toggling off persists and sends the disable', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
      'autoSignalsEnabled': true,
    });
    final List<Map<String, Object?>> sent = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: SettingsScreen()),
      responses: _responses,
      onSend: (request) {
        if (request.module == 'topic' &&
            request.operation == 'autoSignals') {
          sent.add(
            (request.payload as Map<String, Object?>?) ??
                <String, Object?>{},
          );
        }
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(_autoSignalsTile());
    await tester.pumpAndSettle();

    final SwitchListTile tile = tester.widget(_autoSignalsTile());
    expect(tile.value, isFalse);
    expect(sent, hasLength(2),
        reason: 'the boot re-arm then the disable');
    expect(sent.last['enabled'], isFalse);
  });
}
