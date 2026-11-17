// Empty feeds (feed-integrity ticket 02): an empty slice must say that
// work is happening and name the relay plan, not render dead silence.
import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';

import 'localized_app_harness.dart';

Map<String, Map<String, Object?>> _responses() =>
    <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'localkey',
        'npub': 'npub1local',
      },
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'post.feed': <String, Object?>{'posts': <Object>[]},
      'post.tagCounts': <String, Object?>{'tags': <Object>[]},
      'post.trendingTags': <String, Object?>{'tags': <Object>[]},
      'relay.list': <String, Object?>{
        'items': <Object>[
          <String, Object?>{
            'url': 'wss://relay-one.example/',
            'isCustom': false,
            'relayType': 'general',
            'source': 'fallback',
            'disabled': false,
            'connected': true,
          },
          <String, Object?>{
            'url': 'wss://relay-two.example/',
            'isCustom': false,
            'relayType': 'general',
            'source': 'fallback',
            'disabled': false,
            'connected': true,
          },
          <String, Object?>{
            'url': 'wss://relay-off.example/',
            'isCustom': false,
            'relayType': 'general',
            'source': 'fallback',
            'disabled': true,
            'connected': false,
          },
        ],
      },
    };

void main() {
  testWidgets('an empty feed names the gathering work and relay hosts', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await tester.binding.setSurfaceSize(const Size(400, 1200));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(),
      responses: _responses(),
    );
    // The gathering card carries a live spinner, so bounded pumps—not
    // pumpAndSettle—are the correct wait here.
    for (int i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('Gathering posts'), findsOneWidget);
    expect(find.text('Asking 2 relays'), findsOneWidget);
    expect(find.text('relay-one.example'), findsOneWidget);
    expect(find.text('relay-two.example'), findsOneWidget);
    expect(find.text('relay-off.example'), findsNothing);
  });
}
