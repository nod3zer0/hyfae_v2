import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/data_saver_screen.dart';
import 'package:frontend/modules/settings/resource_management_screen.dart';
import 'package:frontend/shared/providers/data_saver_provider.dart';

import 'localized_app_harness.dart';
import 'sharing_test_fixtures.dart';
import 'storage_test_fixtures.dart';

void main() {
  testWidgets('resource management composes data storage and network tabs', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const ResourceManagementScreen(),
      appTheme: true,
      responses: <String, Map<String, Object?>>{
        ...storageResponses(),
        ...sharingResponses(),
        'retention.get': retentionGetJson(),
        'dataSaver.get': <String, Object?>{
          'policy': const ResourcePolicy().toJson(),
          'condition': <String, Object?>{
            'Metered': false,
            'Charging': true,
            'BatteryPct': 90,
          },
          'posture': 0,
          'usedBytes': 0,
          'dayStart': '2026-12-04T00:00:00Z',
          'hourly': <Object?>[],
          'relayCapacity': <String, Object?>{
            'active': 0,
            'limit': 8,
            'configuredLimit': 8,
            'reduced': false,
          },
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('Resource management'), findsOneWidget);
    expect(find.text('Data & battery'), findsOneWidget);

    await tester.tap(find.text('Storage'));
    await tester.pumpAndSettle();
    expect(find.text('Active account only'), findsOneWidget);

    await tester.tap(find.text('Network'));
    await tester.pumpAndSettle();
    expect(find.text('Sharing bandwidth'), findsOneWidget);
    expect(
      find.byType(DataSaverScreen),
      findsNothing,
      reason: 'the network tab must not duplicate the data-saver form',
    );
  });
}
