import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/feedback/report_flow.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

/// The product-insights tickets' client halves (the sweep's grilling
/// 2026-11-20): the daily counters (ticket 01) and the report sheet's
/// gates (ticket 02).
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await TelemetryService.instance.reset();
    await TelemetryService.instance.start();
    // The consent default is now OFF (the field-study spec); the record*
    // contract under test is what consented collection buffers.
    await TelemetryService.instance.setShareEnabled(true);
  });

  test('the record* calls buffer raw events without throwing', () async {
    // The daily counters ride prefs (the grilling's Q3) and the raw
    // events ride the buffer; the observable contract here: the
    // record* surface never throws, and the buffer carries the events
    // the flush will send.
    TelemetryService.instance.recordNav('feed', enter: true);
    TelemetryService.instance.recordBytes(900);
    expect(TelemetryService.instance.pendingCount, greaterThanOrEqualTo(2));
  });

  testWidgets('the report sheet renders its gates without an endpoint', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: const ReportIssueSheet(screenName: 'feed'),
      ),
      responses: <String, Map<String, Object?>>{},
    );
    await tester.pumpAndSettle();

    // The sheet's gates (the sweep's product-insights grilling): the
    // description hint, the privacy-check line, the category chips,
    // and the no-capture placeholder (the harness has no shell
    // boundary). The send stays gated on the description.
    expect(find.text('Report an issue'), findsOneWidget);
    expect(find.text('What happened?'), findsOneWidget);
    expect(
      find.textContaining('Check the screenshot'),
      findsOneWidget,
      reason: 'the pre-send privacy check is always visible',
    );
    expect(find.text('Bug'), findsOneWidget);
    expect(find.text('Improvement'), findsOneWidget);
    expect(find.text('UX'), findsOneWidget);

    // No REPORT_URL in this build: sending surfaces the missing
    // endpoint instead of failing silently.
    await tester.enterText(find.byType(TextField), 'the tag rail overflows');
    await tester.tap(find.text('Send report'));
    await tester.pumpAndSettle();
    expect(
      find.text('No report endpoint is configured in this build'),
      findsOneWidget,
    );
  });
}
