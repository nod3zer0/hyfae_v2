// relays-as-trackers ticket 10's UI half: the peer-plane section on Node
// Status. The section is the operator-facing answer to "is anyone directly
// fetchable" - and the pins are the three shapes honesty demands of it:
// the populated list says WHAT membership means (the lead line), the empty
// book is a true statement in the content tier, and a load error keeps its
// words on the text tier with a way back.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/settings/node_status_screen.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;

import 'localized_app_harness.dart';

const String _peerA =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _peerB =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

Map<String, Map<String, Object?>> _shellResponses() {
  return <String, Map<String, Object?>>{
    'relay.list': <String, Object?>{'items': <Object?>[]},
    'rendezvous.coverage.get': <String, Object?>{
      'totalFollows': 0,
      'reachableFollows': 0,
      'coverageRatio': 0.0,
      'perRelay': <Object?>[],
    },
  };
}

void main() {
  testWidgets('announced peers are listed with their relays and what the '
      'list means', (WidgetTester tester) async {
    final responses = _shellResponses()
      ..addAll(<String, Map<String, Object?>>{
        'net.peers': <String, Object?>{
          'peers': <Object?>[
            {'peer': _peerA, 'transport': 'webrtc', 'addr': 'wss://hub.a'},
            {'peer': _peerB, 'transport': 'webrtc', 'addr': ''},
          ],
        },
        // The mock keys by module.operation alone, so one canned kind-0
        // dresses every row; that is enough for the name/fallback split:
        // _peerB gets the name too in this fixture, and the fallback case
        // below is the one that pins the npub short form.
        'profile.get': <String, Object?>{'name': 'Mira', 'avatarUrl': ''},
      });
    await pumpLocalizedApp(
      tester,
      const NodeStatusScreen(),
      responses: responses,
    );
    await tester.pumpAndSettle();

    expect(find.text('Peer Plane'), findsOneWidget);
    expect(
      find.text(
        'These peers announced running hyfae; their posts can be '
        'fetched from them directly.',
      ),
      findsOneWidget,
      reason:
          'the lead line is the honest scope: announced + direct, not a contact list',
    );
    expect(find.text('Mira'), findsNWidgets(2));
    expect(find.text('announces on wss://hub.a'), findsOneWidget);
    expect(
      find.text('announces with no relay named'),
      findsOneWidget,
      reason: 'a bare claim is reachable, not broken - the subtitle says so',
    );
  });

  testWidgets('a nameless peer falls back to the honest npub short form', (
    WidgetTester tester,
  ) async {
    final responses = _shellResponses()
      ..addAll(<String, Map<String, Object?>>{
        'net.peers': <String, Object?>{
          'peers': <Object?>[
            {'peer': _peerA, 'transport': 'webrtc', 'addr': 'wss://hub.a'},
          ],
        },
        // No profile.get fixture: the ask fails (ack-as-no-data), the
        // enrichment is swallowed, and the row must not spin or crash on it.
      });
    await pumpLocalizedApp(
      tester,
      const NodeStatusScreen(),
      responses: responses,
    );
    await tester.pumpAndSettle();

    expect(find.text(npub.shortPubkey(_peerA)), findsOneWidget);
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });

  testWidgets('the empty book is a true statement, the failure has a way '
      'back', (WidgetTester tester) async {
    final responses = _shellResponses()
      ..addAll(<String, Map<String, Object?>>{
        'net.peers': <String, Object?>{'peers': <Object?>[]},
      });
    await pumpLocalizedApp(
      tester,
      const NodeStatusScreen(),
      responses: responses,
    );
    await tester.pumpAndSettle();

    expect(
      find.textContaining('No peer announcements yet'),
      findsOneWidget,
      reason:
          'empty means "nobody announced recently" - the copy says that, at the content tier',
    );
  });

  testWidgets('a failed book keeps its words readable and offers retry', (
    WidgetTester tester,
  ) async {
    final responses = _shellResponses();
    await pumpLocalizedApp(
      tester,
      const NodeStatusScreen(),
      responses: responses,
      failures: <String, Map<String, Object?>>{
        'net.peers': <String, Object?>{'message': 'boom'},
      },
    );
    await tester.pumpAndSettle();

    expect(find.textContaining('Peer list unavailable'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
  });
}
