import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/devices/sync_conflicts_screen.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _record(String device, int revision, String value) =>
    <String, Object?>{
      'stream': 'settings',
      'recordId': 'theme',
      'deviceId': device,
      'revision': revision,
      'createdAt': 1766000000,
      'payload': <String, Object?>{'value': value},
    };

void main() {
  testWidgets('conflict inspector compares payloads and marks reviewed', (
    tester,
  ) async {
    final responses = <String, Map<String, Object?>>{
      'sync.conflicts': {
        'conflicts': <Object?>[
          {
            'stream': 'settings',
            'recordId': 'theme',
            'conflicting': _record('pc-device', 10, 'light'),
            'canonical': _record('android-device', 11, 'dark'),
            'reviewed': false,
          },
        ],
      },
      'sync.conflict.review': <String, Object?>{},
      'sync.devices': {'devices': <Object?>[]},
    };
    await pumpLocalizedApp(
      tester,
      const SyncConflictsScreen(),
      responses: responses,
      onSend: (request) {
        if (request.module == 'sync' &&
            request.operation == 'conflict.review') {
          responses['sync.conflicts'] = {
            'conflicts': <Object?>[
              {
                'stream': 'settings',
                'recordId': 'theme',
                'conflicting': _record('pc-device', 10, 'light'),
                'canonical': _record('android-device', 11, 'dark'),
                'reviewed': true,
              },
            ],
          };
        }
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('settings / theme'));
    await tester.pumpAndSettle();
    expect(find.text('Current canonical record'), findsOneWidget);
    expect(find.text('Conflicting record'), findsOneWidget);
    expect(find.textContaining('"value": "dark"'), findsOneWidget);
    expect(find.textContaining('"value": "light"'), findsOneWidget);

    await tester.tap(find.text('Mark reviewed'));
    await tester.pumpAndSettle();
    expect(find.text('Reviewed'), findsOneWidget);
  });
}
