import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/devices/devices_screen.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets(
    'device screen explains enrollment sync and opens related tools',
    (tester) async {
      await pumpLocalizedApp(
        tester,
        const DevicesScreen(),
        responses: {
          'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
          'sync.device': {'deviceId': 'installation-123'},
          'sync.devices': {
            'devices': <Object?>[
              {
                'deviceId': 'installation-123',
                'current': true,
                'state': 'this-device',
                'lastSeenAt': 1766000000,
                'lastStream': 'drafts',
                'lastRevision': 12,
                'conflicts': 0,
              },
              {
                'deviceId': 'remote-device-abcdef',
                'current': false,
                'state': 'recent-sync',
                'lastSeenAt': 1766000000,
                'lastStream': 'settings',
                'lastRevision': 12,
                'conflicts': 0,
              },
              {
                'deviceId': 'legacy-device-abcdef',
                'current': false,
                'state': 'attention',
                'lastSeenAt': 100,
                'lastStream': 'outbox',
                'lastRevision': 7,
                'conflicts': 2,
              },
            ],
          },
          'sync.list': {'records': <Object>[], 'conflicts': <Object>[]},
          'circle.list': {'circles': <Object>[]},
        },
      );
      await tester.pumpAndSettle();
      expect(find.text('One account on every device'), findsOneWidget);
      expect(
        find.text('No master device is required for signing.'),
        findsOneWidget,
      );
      expect(find.text('installation-123'), findsOneWidget);
      expect(find.text('Account devices'), findsOneWidget);
      expect(find.text('Recent sync'), findsOneWidget);
      expect(find.text('Sync conflicts need review'), findsOneWidget);
      expect(find.text('settings · revision 12'), findsOneWidget);
      expect(find.text('2 conflicts'), findsOneWidget);
      await tester.drag(find.byType(ListView), const Offset(0, -600));
      await tester.pumpAndSettle();
      expect(
        find.textContaining('Roster revocation alone cannot stop'),
        findsOneWidget,
      );

      await tester.ensureVisible(find.text('Open key transfer'));
      await tester.tap(find.text('Open key transfer'));
      await tester.pumpAndSettle();
      expect(find.text('Keys & Security'), findsOneWidget);
      await tester.pageBack();
      await tester.pumpAndSettle();
      await tester.tap(find.text('Manage circles'));
      await tester.pumpAndSettle();
      expect(find.text('Circles'), findsWidgets);
    },
  );
}
