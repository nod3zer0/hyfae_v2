// The participation provider's wire contract (relays-as-trackers ticket
// 08): the backend's `rendezvous.participation` payload parses into the
// typed snapshot the diagnostics section renders. The parse is a pure
// function — the test pins the shapes the backend emits, not the widget
// tree's scrolling behavior.
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/providers/participation_provider.dart';

Map<String, Object?> _side(int items, {int bytes = 0, int answered = 0}) =>
    <String, Object?>{
      'items': items,
      'bytes': bytes,
      'requests': 0,
      'answered': answered,
      'declined': 0,
    };

Map<String, Object?> _window(int out, int inb, {double served = -1.0}) =>
    <String, Object?>{
      'out': _side(out),
      'in': _side(inb),
      'servedRatio': served,
      'exchangeRatio': 0.0,
    };

void main() {
  test('the populated payload parses into the typed snapshot', () {
    final snapshot = parseParticipationPayload(<String, Object?>{
      'self': <String, Object?>{
        'pubkey': 'self',
        'day': _window(2, 1),
        'week': _window(40, 20),
        'month': _window(90, 45),
        'classification': 'seed',
        'relayHelpBonus': 0.1,
      },
      'peers': <Object?>[
        <String, Object?>{
          'pubkey': 'aaa',
          'day': _window(1, 3),
          'week': _window(5, 30),
          'month': _window(12, 80),
          'classification': 'leech',
          'relayHelpBonus': 0.05,
        },
        <String, Object?>{
          'pubkey': 'bbb',
          'day': _window(3, 3),
          'week': _window(20, 20),
          'month': _window(50, 50),
          'classification': 'balanced',
          'relayHelpBonus': 0.0,
        },
      ],
    });

    expect(snapshot.self.pubkey, 'self');
    expect(snapshot.self.week.out.items, 40);
    expect(snapshot.self.week.inbound.items, 20);
    expect(snapshot.self.classification, 'seed');

    // The peers sort by pubkey: the section's deterministic rendering.
    expect(snapshot.peers.length, 2);
    expect(snapshot.peers[0].pubkey, 'aaa');
    expect(snapshot.peers[0].classification, 'leech');
    expect(snapshot.peers[0].week.out.items, 5);
    expect(snapshot.peers[1].pubkey, 'bbb');
    expect(snapshot.peers[1].classification, 'balanced');
  });

  test('the empty payload is a valid answer, not an error', () {
    final snapshot = parseParticipationPayload(<String, Object?>{
      'self': <String, Object?>{
        'pubkey': 'self',
        'day': _window(0, 0),
        'week': _window(0, 0),
        'month': _window(0, 0),
        'classification': '',
        'relayHelpBonus': 0.0,
      },
      'peers': <Object?>[],
    });

    expect(snapshot.peers, isEmpty);
    expect(snapshot.self.classification, '');
    expect(snapshot.self.week.out.items, 0);
  });

  test('malformed rows are skipped, not thrown', () {
    final snapshot = parseParticipationPayload(<String, Object?>{
      'self': <String, Object?>{'pubkey': 'self'},
      'peers': <Object?>[
        // Not a map: skipped.
        'garbage',
        // A map with no pubkey: skipped.
        <String, Object?>{'classification': 'seed'},
        // A real row: kept.
        <String, Object?>{
          'pubkey': 'ccc',
          'day': _window(1, 0),
          'week': _window(2, 0),
          'month': _window(3, 0),
          'classification': 'seed',
          'relayHelpBonus': 0.0,
        },
      ],
    });

    expect(snapshot.peers.length, 1);
    expect(snapshot.peers[0].pubkey, 'ccc');
  });

  test('a missing payload degrades to the empty snapshot', () {
    final snapshot = parseParticipationPayload(<String, Object?>{});
    expect(snapshot.peers, isEmpty);
    expect(snapshot.self.pubkey, '');
    expect(snapshot.self.classification, '');
  });
}
