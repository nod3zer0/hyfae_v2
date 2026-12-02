// Empty tag asks (feed-integrity ticket 02): a cold tag surface names
// the relay plan, publishes the want only after consent, reports a
// failed ask, and re-reads the slice when the ask's arrival lands.
import 'package:flutter/widgets.dart' show debugDumpApp, debugPrint;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

const String _tag = 'mycology';

Map<String, Map<String, Object?>> _responses({required int candidateCount}) =>
    <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'localkey',
        'npub': 'npub1local',
      },
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'post.feed': <String, Object?>{'posts': <Object>[]},
      // The tag slice's side queries (the merged flow): an empty
      // catalogue and an empty people strip.
      'rating.aliasOverview': <String, Object?>{
        'suggestions': <Object>[],
        'dismissed': <Object>[],
        'groups': <Object>[],
        'declarations': <Object>[],
      },
      'rendezvous.people.activeInTag': <String, Object?>{
        'people': <Object>[],
      },
      'post.tagCounts': <String, Object?>{'tags': <Object>[]},
      'post.trendingTags': <String, Object?>{'tags': <Object>[]},
      'topic.candidates': <String, Object?>{
        'tag': _tag,
        'candidates': <Object>[
          for (int i = 0; i < candidateCount; i++)
            <String, Object?>{
              'relay': 'wss://candidate-$i.example/',
              'weight': 0.8,
              'signalers': <String>['signaler-$i'],
            },
        ],
      },
      'relay.list': <String, Object?>{
        'items': <Object>[
          <String, Object?>{
            'url': 'wss://fallback.example/',
            'isCustom': false,
            'relayType': 'general',
            'source': 'fallback',
            'disabled': false,
            'connected': true,
          },
        ],
      },
    };

Future<MockHyfaeEngine> _pump(
  WidgetTester tester, {
  required int candidateCount,
  bool askFails = false,
  void Function(EngineRequest request)? onSend,
}) {
  SharedPreferences.setMockInitialValues(<String, Object>{});
  return pumpLocalizedApp(
    tester,
    const FeedScreen(initialTag: _tag),
    responses: _responses(candidateCount: candidateCount),
    failures: askFails
        ? <String, Map<String, Object?>>{
            'rendezvous.wantlist.broadcast': <String, Object?>{
              'message': 'refused',
            },
          }
        : null,
    onSend: onSend,
  ).then((MockHyfaeEngine engine) async {
    try {
      await tester.pumpAndSettle();
    } catch (_) {
      debugDumpApp();
      rethrow;
    }
    return engine;
  });
}

void main() {
  testWidgets('an empty tag names the relay plan and asks after consent', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await _pump(tester, candidateCount: 2, onSend: requests.add);
    expect(find.text('No posts under #mycology yet'), findsOneWidget);
    expect(
      find.text('Checking 2 relays via wss://candidate-0.example/'),
      findsOneWidget,
    );
    expect(find.text('Ask the network for #mycology'), findsOneWidget);

    await tester.tap(find.text('Ask the network for #mycology'));
    await tester.pumpAndSettle();
    expect(find.text('Send this public request?'), findsOneWidget);
    await tester.tap(find.text('Yes'));
    // Bounded pumps only: the ask's own 30s settle timer must not run
    // before we assert the in-flight bar.
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('Ask sent; waiting for peers'), findsOneWidget);
    expect(find.text('Querying network...'), findsOneWidget);
    expect(
      requests.any(
        (EngineRequest request) =>
            request.module == 'rendezvous' &&
            request.operation == 'wantlist.broadcast',
      ),
      isTrue,
      reason: 'the consented ask publishes the tag-range want',
    );
  });

  testWidgets('a refused ask reports the failure instead of spinning', (
    WidgetTester tester,
  ) async {
    await _pump(tester, candidateCount: 1, askFails: true);
    await tester.tap(find.text('Ask the network for #mycology'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Yes'));
    await tester.pumpAndSettle();

    expect(
      find.text('Network request could not be started. Try again.'),
      findsOneWidget,
    );
    expect(find.text('Ask sent; waiting for peers'), findsNothing);
  });

  testWidgets('an arrival event re-reads the tag slice in place', (
    WidgetTester tester,
  ) async {
    MockHyfaeEngine? engine;
    final List<EngineRequest> requests = <EngineRequest>[];
    engine =
        await pumpLocalizedApp(
          tester,
          const FeedScreen(initialTag: _tag),
          responses: _responses(candidateCount: 1),
          onSend: requests.add,
        ).then((MockHyfaeEngine e) async {
          await tester.pumpAndSettle();
          return e;
        });

    await tester.tap(find.text('Ask the network for #mycology'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Yes'));
    await tester.pumpAndSettle();

    final EngineRequest ask = requests.singleWhere(
      (EngineRequest request) =>
          request.module == 'rendezvous' &&
          request.operation == 'wantlist.broadcast',
    );
    final int until = (ask.payload['until'] as num?)?.toInt() ?? 0;
    engine!.emit(
      EngineEvent(
        type: 'notification',
        module: 'network',
        operation: 'content.requestReady',
        payload: <String, Object?>{
          'payload': <String, Object?>{'queryId': 'tag-range:$_tag:0:$until'},
        },
      ),
    );
    await tester.pumpAndSettle();

    final int feedReads = requests
        .where(
          (EngineRequest request) =>
              request.module == 'post' && request.operation == 'feed',
        )
        .length;
    expect(
      feedReads,
      greaterThan(1),
      reason: 'the completed ask re-reads the tag slice without navigation',
    );
  });
}
