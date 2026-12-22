import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/sharing_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';
import 'sharing_test_fixtures.dart';

void main() {
  testWidgets('simple sharing console edits storage, bandwidth, and resets', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const SharingScreen(),
      responses: sharingResponses(),
      onSend: requests.add,
      appTheme: true,
    );
    await tester.pumpAndSettle();

    expect(find.text('Serving'), findsOneWidget);
    expect(
      find.textContaining('does not change who can read your posts'),
      findsOneWidget,
    );
    expect(find.widgetWithText(Tab, 'Rules'), findsNothing);
    expect(find.widgetWithText(Tab, 'Content'), findsNothing);
    expect(find.widgetWithText(Tab, 'Activity'), findsNothing);
    expect(find.widgetWithText(Tab, 'Devices'), findsOneWidget);

    await tester.tap(find.widgetWithText(Tab, 'Storage'));
    await tester.pumpAndSettle();
    expect(find.text('Retention & storage'), findsOneWidget);
    expect(find.text('120 days'), findsOneWidget);
    expect(find.text('60 days'), findsOneWidget);
    expect(find.text('768 MiB'), findsOneWidget);
    expect(find.text('Per-person and per-tag overrides'), findsOneWidget);

    await tester.tap(find.text('Default person limits'));
    await tester.pumpAndSettle();
    expect(find.text('Maximum authored age (days)'), findsOneWidget);
    expect(find.text('Maximum unique objects'), findsNothing);
    expect(find.text('Evictable media cap (MiB)'), findsNothing);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Total evictable cache limit'));
    await tester.pumpAndSettle();
    expect(find.text('Total evictable cache (MiB)'), findsOneWidget);
    expect(find.text('Maximum authored age (days)'), findsNothing);
    expect(find.text('Evictable media cap (MiB)'), findsNothing);
    await tester.enterText(
      find.widgetWithText(TextField, 'Total evictable cache (MiB)'),
      '1024',
    );
    await tester.tap(find.text('Review changes'));
    await tester.pumpAndSettle();
    final preview = requests.lastWhere(
      (request) =>
          request.module == 'retention' && request.operation == 'preview',
    );
    final global = ((preview.payload['config']! as Map)['global']! as Map)
        .cast<String, Object?>();
    expect(global['maxEvictableBytes'], 1024 * 1024 * 1024);
    expect(global['maxEvictableMediaBytes'], 512 * 1024 * 1024);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();

    await tester.tap(find.widgetWithText(Tab, 'Network'));
    await tester.pumpAndSettle();
    expect(find.text('Sharing bandwidth'), findsOneWidget);
    expect(find.text('On a metered network'), findsOneWidget);
    await tester.drag(find.byType(ListView).first, const Offset(0, -350));
    await tester.pumpAndSettle();
    expect(find.text('Daily data cap'), findsOneWidget);
    await tester.enterText(
      find.widgetWithText(TextField, 'Upload limit (KiB/s)'),
      '256',
    );
    await tester.tap(find.text('Save bandwidth'));
    await tester.pumpAndSettle();
    final save = requests.lastWhere(
      (request) =>
          request.module == 'sharing' && request.operation == 'policy.set',
    );
    expect(save.payload['policy'], isA<Map>());
    expect(
      (save.payload['policy']! as Map)['uploadBytesPerSecond'],
      256 * 1024,
    );
    expect((save.payload['policy']! as Map)['rules'], isA<List>());
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Reset sharing defaults'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Retention, storage, daily traffic'), findsOne);
    await tester.tap(
      find.widgetWithText(FilledButton, 'Reset sharing defaults'),
    );
    await tester.pumpAndSettle();
    expect(find.text('Sharing defaults restored.'), findsOneWidget);
    expect(
      requests.any(
        (request) =>
            request.module == 'sharing' && request.operation == 'policy.reset',
      ),
      isTrue,
    );
  });
}
