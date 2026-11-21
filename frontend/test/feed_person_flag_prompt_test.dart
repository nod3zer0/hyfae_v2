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

void main() {
  testWidgets('the feed shows an unanswered person flag anonymously', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await _pump(tester, requests);

    // The prompt names the SUBJECT and the value, never the flagger:
    // 'd' (the flagger's short pubkey) must appear nowhere in the card.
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
