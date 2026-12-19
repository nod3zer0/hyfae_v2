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
      expect(
        find.textContaining('Roster revocation alone cannot stop'),
        findsOneWidget,
      );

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
