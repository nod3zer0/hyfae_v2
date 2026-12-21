import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/sharing_devices_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';
import 'sharing_test_fixtures.dart';

void main() {
  testWidgets('device UI enrolls proof, hands off roster, and revokes', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const SharingDevicesScreen(),
      responses: sharingResponses(),
      onSend: requests.add,
      appTheme: true,
    );
    await tester.pumpAndSettle();
    expect(find.text('home-server'), findsOneWidget);

    await tester.tap(find.text('Add availability device'));
    await tester.pumpAndSettle();
    expect(find.textContaining('-roster-version 4'), findsOneWidget);
    await tester.enterText(
      find.widgetWithText(TextField, '2. Paste device proof JSON'),
      jsonEncode(sharingDeviceProofJson()),
    );
    await tester.tap(find.text('Sign & enroll'));
    await tester.pumpAndSettle();
    expect(find.text('Update hyfaed roster'), findsOneWidget);
    expect(find.text('Copy roster JSON'), findsOneWidget);
    final enroll = requests.lastWhere(
      (request) =>
          request.module == 'sharing' && request.operation == 'device.enroll',
    );
    expect((enroll.payload['proof']! as Map)['kind'], 21011);
    await tester.tap(find.text('Close'));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Revoke device'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Revoke home-server?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Revoke device'));
    await tester.pumpAndSettle();
    expect(find.text('Update hyfaed roster'), findsOneWidget);
    expect(
      requests.any(
        (request) =>
            request.module == 'sharing' &&
            request.operation == 'device.revoke' &&
            request.payload['pubkey'] == sharingDevicePubkey,
      ),
      isTrue,
    );
  });
}
