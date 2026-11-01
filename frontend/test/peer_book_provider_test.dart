// relays-as-trackers ticket 10's UI half: the peer book crossing into Dart.
// The provider's two contracts are what every downstream surface inherits:
// grouping (one row per announced relay becomes one entry per peer, with the
// publisher's own relay order intact) and the positive-only rule (loading
// and error are indistinguishable from absence downstream, because the mark
// is a claim and "could not check" is not one).
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/peer_book_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test(
    'rows group into one entry per peer, publisher relay order kept',
    () async {
      final engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'net.peers': <String, Object?>{
            'peers': <Object?>[
              {'peer': 'bb', 'transport': 'webrtc', 'addr': ''},
              {'peer': 'aa', 'transport': 'webrtc', 'addr': 'wss://first'},
              {'peer': 'aa', 'transport': 'webrtc', 'addr': 'wss://second'},
              // A repeated row for the same relay must not repeat the line.
              {'peer': 'aa', 'transport': 'webrtc', 'addr': 'wss://first'},
            ],
          },
        },
      );
      await engine.initialize();
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(() async {
        container.dispose();
        await engine.shutdown();
      });

      final book = await container.read(peerBookProvider.future);
      expect(
        book.map((e) => e.pubkey),
        <String>['aa', 'bb'],
        reason: 'one entry per peer, sorted for a stable panel order',
      );
      expect(
        book[0].relays,
        <String>['wss://first', 'wss://second'],
        reason:
            "the publisher's own relay ranking survives - the dialer asks the first one first, so re-sorting here would silently replace it",
      );
      expect(
        book[1].relays,
        isEmpty,
        reason: 'an empty listen set is a bare claim, not a broken row',
      );
    },
  );

  test('the positive-only rule: no book is never a membership claim', () async {
    // No fixture at all: the mock answers ack, which EngineHelper reads as
    // no-data (an error), not as an empty book.
    final engine = MockHyfaeEngine();
    await engine.initialize();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(() async {
      container.dispose();
      await engine.shutdown();
    });

    // Still loading: already false, because the mark cannot be issued on a
    // guess.
    expect(container.read(runsHyfaeProvider('aa')), isFalse);

    final book = await container
        .read(peerBookProvider.future)
        .catchError((Object _) => const <PeerBookEntry>[]);
    expect(book, isEmpty);
    expect(
      container.read(runsHyfaeProvider('aa')),
      isFalse,
      reason: 'an engine error collapses to no mark - never to a negative',
    );
  });
}
