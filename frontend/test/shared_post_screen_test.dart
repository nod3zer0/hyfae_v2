import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/app.dart';
import 'package:frontend/modules/feed/shared_post_screen.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:frontend/shared/utils/nostr_event_link.dart';

import 'localized_app_harness.dart';

const eventId =
    '0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20';
const author =
    '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d';

Map<String, Object?> note() => {
  'ID': eventId,
  'Content': 'A publicly shared panel',
  'Author': {
    'Node': {'Pubkey': author},
  },
  'Timestamp': '2026-12-19T00:00:00Z',
  'Tags': ['comics'],
};

void main() {
  testWidgets('app routes an anonymous boot directly to its shared post', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues({});
    final engine = MockHyfaeEngine(
      responses: {
        'post.fetchById': {'found': true, 'kept': true, 'note': note()},
        'identity.whoami': {
          'pubkey': 'guest',
          'npub': 'npub1guest',
          'anonymous': true,
        },
      },
    );
    await engine.initialize();
    addTearDown(engine.shutdown);
    await tester.pumpWidget(
      HyfaeApp(
        engine: engine,
        initialSharedLink: const NostrEventLink(id: eventId, author: author),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('A publicly shared panel'), findsOneWidget);
    expect(find.text('Shared post'), findsOneWidget);
  });

  testWidgets(
    'anonymous shared page resolves and renders the event with account CTAs',
    (tester) async {
      var create = 0;
      var login = 0;
      await pumpLocalizedApp(
        tester,
        SharedPostScreen(
          target: NostrEventLink(
            id: eventId,
            author: author,
            relays: const ['wss://hint.example'],
          ),
          onCreateAccount: () => create++,
          onLogin: () => login++,
        ),
        responses: {
          'post.fetchById': {'found': true, 'kept': true, 'note': note()},
          'identity.whoami': {
            'pubkey': 'guest',
            'npub': 'npub1guest',
            'anonymous': true,
          },
        },
      );
      await tester.pumpAndSettle();
      expect(find.text('A publicly shared panel'), findsOneWidget);
      expect(find.textContaining('without an account'), findsOneWidget);
      await tester.tap(find.text('Create account'));
      await tester.tap(find.text('Log in'));
      expect(create, 1);
      expect(login, 1);
    },
  );

  testWidgets('a missing shared event is unavailable, not declared deleted', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      SharedPostScreen(
        target: const NostrEventLink(id: eventId),
        onCreateAccount: () {},
        onLogin: () {},
      ),
      responses: {
        'post.fetchById': {'found': false},
        'identity.whoami': {
          'pubkey': 'guest',
          'npub': 'npub1guest',
          'anonymous': true,
        },
      },
    );
    await tester.pumpAndSettle();
    expect(
      find.textContaining('may be unavailable rather than deleted'),
      findsOneWidget,
    );
    expect(find.text('Retry'), findsOneWidget);
  });
}
