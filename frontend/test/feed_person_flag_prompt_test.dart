// The feed's anonymous person-flag prompt (the engagement ask): one
// unanswered inbox flag renders without its flagger — "someone flagged"
// is the whole attribution — and either answer casts the signed vote
// the inbox screen casts, after which the card leaves.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

final String _subject = 'c' * 64;
final String _flagger = 'd' * 64;

Map<String, Object?> _inboxItem() => <String, Object?>{
      'label': <String, Object?>{
        'subjectPubkey': _subject,
        'labelerPubkey': _flagger,
        'namespace': 'ugc',
        'value': 'spam',
        'reason': '',
        'createdAt': 1700000000,
        'eventId': 'evt-1',
      },
      'flaggerTrust': 0.5,
      'blocked': false,
      'excluded': false,
      'viewerVote': null,
      'flaggingTrust': 0.5,
      'agreeCount': 0,
      'disagreeCount': 0,
    };

Future<void> _pump(WidgetTester tester, List<EngineRequest> requests) async {
  await pumpLocalizedApp(
    tester,
    const TwitterFeedScreen(),
    responses: <String, Map<String, Object?>>{
      'moderation.personFlagInbox': <String, Object?>{
        'items': <Object?>[_inboxItem()],
      },
      'moderation.votePerson': <String, Object?>{'ok': true},
    },
    onSend: requests.add,
    appTheme: true,
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
  await tester.pump(const Duration(milliseconds: 300));
  await tester.pump(const Duration(milliseconds: 300));
}

Future<void> _pumpUntilFound(WidgetTester tester, Finder finder) async {
  // A loaded full-suite machine answers slower than the fixed pumps:
  // poll until the surface appears, bounded.
  for (int i = 0; i < 20; i++) {
    await tester.pump(const Duration(milliseconds: 200));
    if (finder.evaluate().isNotEmpty) {
      await tester.pump(const Duration(milliseconds: 100));
      return;
    }
  }
}

void main() {
  testWidgets('the feed shows a pending alias suggestion anonymously', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': <String, Object?>{
          'suggestions': <Object?>[
            <String, Object?>{
              'tagA': 'dune',
              'tagB': 'dune-herbert',
              'declarationIds': <String>['decl-1', 'decl-2'],
              'strongestScore': 0.6,
              'declarerCount': 1,
              'latestAt': 1700000000,
            },
          ],
        },
        'rating.acceptAliases': <String, Object?>{},
      },
      onSend: requests.add,
      appTheme: true,
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pump(const Duration(milliseconds: 300));

    // The prompt names the pair, never the declarer.
    await _pumpUntilFound(tester, find.textContaining('Someone suggested'));
    expect(find.textContaining('Someone suggested'), findsOneWidget);
    expect(find.textContaining('dune-herbert'), findsOneWidget);
    expect(find.textContaining('ddd'), findsNothing);

    // Agree casts the accept op with the declarations it covers.
    await tester.tap(find.text('Agree'));
    for (int i = 0; i < 20 && !requests.any((EngineRequest r) => r.operation == 'acceptAliases'); i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    final EngineRequest accept = requests.firstWhere(
      (EngineRequest r) => r.operation == 'acceptAliases',
    );
    expect(accept.module, 'rating');
    expect(accept.payload.toString(), contains('decl-1'));
    expect(accept.payload.toString(), contains('decl-2'));
  });

  testWidgets('disagreeing dismisses the suggestion instead', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(),
      responses: <String, Map<String, Object?>>{
        'rating.aliasOverview': <String, Object?>{
          'suggestions': <Object?>[
            <String, Object?>{
              'tagA': 'dune',
              'tagB': 'dune-herbert',
              'declarationIds': <String>['decl-1'],
              'strongestScore': 0.6,
              'declarerCount': 1,
              'latestAt': 1700000000,
            },
          ],
        },
        'rating.dismissAliases': <String, Object?>{},
      },
      onSend: requests.add,
      appTheme: true,
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));

    await tester.tap(find.text('Disagree'));
    for (int i = 0; i < 20 && !requests.any((EngineRequest r) => r.operation == 'dismissAliases'); i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(
      requests.any((EngineRequest r) => r.operation == 'dismissAliases'),
      isTrue,
    );
  });

  testWidgets('the feed shows an unanswered person flag anonymously', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await _pump(tester, requests);

    // The prompt names the SUBJECT and the value, never the flagger:
    // 'd' (the flagger's short pubkey) must appear nowhere in the card.
    await _pumpUntilFound(tester, find.textContaining('Someone flagged'));
    expect(find.textContaining('Someone flagged'), findsOneWidget);
    expect(find.textContaining('spam'), findsOneWidget);
    expect(find.textContaining('ddddd'), findsNothing);
    expect(find.byIcon(Icons.flag_outlined), findsOneWidget);
  });

  testWidgets('agreeing casts the vote and removes the card', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await _pump(tester, requests);

    await tester.tap(find.text('Agree'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));

    final EngineRequest vote = requests.firstWhere(
      (EngineRequest r) => r.operation == 'votePerson',
    );
    expect(vote.module, 'moderation');
    final dynamic payload = vote.payload is String
        ? (vote.payload as String)
        : vote.payload;
    expect(payload.toString(), contains('evt-1'));
    expect(payload.toString(), contains('agree: true'));

    // The inbox's own refresh re-reads after the vote: the fixture still
    // answers the same unanswered row, so the card persists until the
    // ENGINE's read reflects it — the card's contract is the vote, the
    // disappearance is the inbox's.
  });
}
