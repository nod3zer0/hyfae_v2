import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/network_map_screen.dart';
import 'package:frontend/modules/profile/network_graph_provider.dart';
import 'package:frontend/shared/providers/participation_provider.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('map build with errored participation does not crash during build', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(400, 2000));
    final errors = <String>[];
    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: {
        'rendezvous.graph': {
          'self': 'a' * 64,
          'people': [
            {'pubkey': 'b' * 64, 'name': 'W', 'followed': true, 'follower': false, 'trust': 0, 'trustFound': false, 'trustTags': {}, 'agreement': 0, 'agreementFound': false},
          ],
          'follows': [],
          'relays': [
            {'url': 'wss://one', 'kind': 'both', 'users': ['b' * 64]},
            {'url': 'wss://two', 'kind': 'both', 'users': ['b' * 64]},
            {'url': 'wss://three', 'kind': 'both', 'users': ['b' * 64]},
          ],
          'selfRelays': [],
        },
      },
      failures: {'rendezvous.participation.get': {'message': 'boom'}},
    );
    // participationProvider fails → error state; then the retry/notify path
    for (int i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 300));
    }
    expect(tester.takeException(), isNull);
  });
}
