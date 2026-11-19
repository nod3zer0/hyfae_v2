// The trust-breakdown sheet ("Why this score"): the fan-in map behind
// a post card's per-tag trust number. Wire shape, the three honest
// states (peers alone, own alone, nothing), the uncertainty word, the
// legend opening, and the card-side entry point - all over
// MockHyfaeEngine like every provider-facing test here.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/trust/trust_breakdown_sheet.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

final Profile _author = Profile(pubkey: 'a' * 64, nickname: 'Alice');

Map<String, Object?> _breakdownResponse(Map<String, Object?> tagData) {
  return <String, Object?>{
    'tags': <String, Object?>{'golang': tagData},
  };
}

Map<String, Object?> _peersOnlyTag() {
  return <String, Object?>{
    'explained': true,
    'ownR': 0,
    'ownW': 0,
    'peers': <Object>[
      <String, Object?>{
        'pubkey': 'b' * 64,
        'friend': true,
        'trustP': 0.8,
        'trustU': 0.15,
        'reportedR': 3,
        'reportedW': 0,
        'discountedR': 2.4,
        'discountedW': 0,
      },
    ],
    'fusedR': 2.4,
    'fusedW': 0,
    'fusedP': 0.55,
    'fusedU': 0.45,
  };
}

Future<List<EngineRequest>> _pumpSheet(
  WidgetTester tester, {
  required Map<String, Object?> breakdownTag,
  List<String> tags = const <String>['golang'],
}) async {
  final List<EngineRequest> sent = <EngineRequest>[];
  await pumpLocalizedApp(
    tester,
    Scaffold(
      body: TrustBreakdownSheet(author: _author, tags: tags),
    ),
    responses: <String, Map<String, Object?>>{
      'rating.trustBreakdown': _breakdownResponse(breakdownTag),
      'profile.get': <String, Object?>{'name': 'Faye', 'avatarUrl': ''},
    },
    onSend: sent.add,
  );
  await tester.pumpAndSettle();
  return sent;
}

void main() {
  testWidgets(
    'the peers-only map names its sentence, its author badge and its reporter',
    (WidgetTester tester) async {
      await _pumpSheet(tester, breakdownTag: _peersOnlyTag());

      expect(
        find.textContaining(
          'Under #golang, this score is built only from people you trust',
        ),
        findsOneWidget,
        reason: 'peers-only is a sentence, never a fabricated own voice',
      );
      expect(
        find.text('2.8 / 5'),
        findsOneWidget,
        reason:
            'the author badge reads the fused number on the card chip\'s /5 scale, never the raw 0.55 cell',
      );
      expect(
        find.text('Faye'),
        findsWidgets,
        reason: 'the reporter wears her known name',
      );
      expect(
        find.text('uncertain'),
        findsNothing,
        reason: 'u = 0.45 sits under the word threshold',
      );
      expect(
        find.textContaining('Your trust in a person decides'),
        findsOneWidget,
        reason: 'the explainer caption rides under the map',
      );
    },
  );

  testWidgets('the wire carries person and the selected tag per request', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = await _pumpSheet(
      tester,
      breakdownTag: _peersOnlyTag(),
    );
    final Iterable<EngineRequest> breakdownCalls = sent.where(
      (EngineRequest r) => r.operation == 'trustBreakdown',
    );
    expect(breakdownCalls, hasLength(1));
    expect(breakdownCalls.single.module, 'rating');
    expect(breakdownCalls.single.payload['person'], 'a' * 64);
    expect(breakdownCalls.single.payload['tags'], <String>['golang']);
  });

  testWidgets('a thick but both-sided pot reads the settled sentence', (
    WidgetTester tester,
  ) async {
    await _pumpSheet(
      tester,
      breakdownTag: <String, Object?>{
        'explained': true,
        'ownR': 1,
        'ownW': 0,
        'peers': <Object>[
          <String, Object?>{
            'pubkey': 'b' * 64,
            'friend': true,
            'trustP': 0.8,
            'trustU': 0.15,
            'reportedR': 3,
            'reportedW': 0,
            'discountedR': 2.4,
            'discountedW': 0,
          },
        ],
        'fusedR': 3.4,
        'fusedW': 0,
        'fusedP': 0.81,
        'fusedU': 0.37,
      },
    );
    expect(
      find.textContaining(
        'your own ratings and reported voices together give 4.1 / 5 (raw cell: 0.81)',
      ),
      findsOneWidget,
      reason: 'the /5 figure leads; the raw cell bridges the two scales',
    );
    expect(find.text('uncertain'), findsNothing);
  });

  testWidgets('a thin pot carries the uncertainty as a word, not a color', (
    WidgetTester tester,
  ) async {
    await _pumpSheet(
      tester,
      breakdownTag: <String, Object?>{
        'explained': true,
        'ownR': 0,
        'ownW': 0,
        'peers': <Object>[
          <String, Object?>{
            'pubkey': 'b' * 64,
            'friend': true,
            'trustP': 0.5,
            'trustU': 0.5,
            'reportedR': 1,
            'reportedW': 0,
            'discountedR': 0.3,
            'discountedW': 0,
          },
        ],
        'fusedR': 0.3,
        'fusedW': 0,
        'fusedP': 0.565,
        'fusedU': 0.87,
      },
    );
    expect(
      find.text('2.8 / 5'),
      findsOneWidget,
      reason: 'the fused 0.565 reads on the /5 scale on the author badge',
    );
    expect(
      find.text('uncertain'),
      findsAtLeastNWidgets(1),
      reason: 'high fused uncertainty is a WORD on the map, never color alone',
    );
  });

  testWidgets('nothing under the tag is a sentence, never a zero badge', (
    WidgetTester tester,
  ) async {
    await _pumpSheet(
      tester,
      breakdownTag: <String, Object?>{
        'explained': false,
        'ownR': 0,
        'ownW': 0,
        'peers': <Object>[],
        'fusedR': 0,
        'fusedW': 0,
        'fusedP': 0,
        'fusedU': 0,
      },
    );
    expect(
      find.textContaining('Nothing to explain under #golang yet'),
      findsOneWidget,
    );
    expect(find.text('0.00'), findsNothing);
  });

  testWidgets('a peer node prints its input numbers and the counted share', (
    WidgetTester tester,
  ) async {
    await _pumpSheet(tester, breakdownTag: _peersOnlyTag());
    expect(
      find.text('you trust 4.0 - says 4.0'),
      findsOneWidget,
      reason: 'trustP and the reported opinion both read on the /5 scale',
    );
    expect(
      find.text('80% counted'),
      findsOneWidget,
      reason: '2.4 of the 3 reported evidence mass reached the score',
    );
  });

  testWidgets('own-only reads its own sentence', (WidgetTester tester) async {
    await _pumpSheet(
      tester,
      breakdownTag: <String, Object?>{
        'explained': true,
        'ownR': 1,
        'ownW': 0,
        'peers': <Object>[],
        'fusedR': 1,
        'fusedW': 0,
        'fusedP': 0.67,
        'fusedU': 0.33,
      },
    );
    expect(
      find.textContaining(
        'this score is your own ratings of Alice, nothing else',
      ),
      findsOneWidget,
    );
  });

  testWidgets('the legend sheet opens from the map chrome', (
    WidgetTester tester,
  ) async {
    await _pumpSheet(tester, breakdownTag: _peersOnlyTag());
    await tester.tap(find.byIcon(Icons.info_outline));
    await tester.pumpAndSettle();
    expect(find.text('Reading the map'), findsOneWidget);
    expect(
      find.textContaining('the weight you give this person'),
      findsOneWidget,
      reason: 'the legend explains edge width, in words',
    );
    expect(
      find.textContaining('the counted share is what reached the score'),
      findsOneWidget,
      reason: 'the legend carries the projection formula the node captions use',
    );
  });

  testWidgets('the post card exposes the entry and it opens the sheet', (
    WidgetTester tester,
  ) async {
    int breakdownRequests = 0;
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            TwitterPostCard(
              post: Post(
                id: 'post1',
                author: _author,
                content: 'a post',
                timestamp: DateTime.now(),
                authorTrustPerTag: const <String, double>{'golang': 0.55},
              ),
            ),
          ],
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'rating.trustBreakdown': _breakdownResponse(_peersOnlyTag()),
        'profile.get': <String, Object?>{'name': 'Faye', 'avatarUrl': ''},
        'moderation.postLabels': <String, Object?>{
          'trusted': <Object>[],
          'untrusted': <Object>[],
          'applied': <Object>[],
          'prompt': <Object>[],
          'effectsEnabled': false,
        },
      },
      onSend: (EngineRequest r) {
        if (r.operation == 'trustBreakdown') breakdownRequests++;
      },
    );
    await tester.pumpAndSettle();

    // The card renders the live profile cache's name; the fixture's
    // profile.get answers Faye, so that is the tappable author row.
    await tester.tap(find.text('Faye').first);
    await tester.pumpAndSettle();
    expect(find.text('Why this score'), findsOneWidget);

    await tester.tap(find.text('Why this score'));
    await tester.pumpAndSettle();
    expect(find.text('Why this trust score'), findsOneWidget);
    expect(
      breakdownRequests,
      1,
      reason: 'the sheet reads the live engine on open',
    );
  });

  testWidgets('with no trusted axis the card shows no entry that would lie', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            TwitterPostCard(
              post: Post(
                id: 'post1',
                author: _author,
                content: 'a post',
                timestamp: DateTime.now(),
              ),
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Alice').first);
    await tester.pumpAndSettle();
    expect(
      find.text('Why this score'),
      findsNothing,
      reason:
          'no author-trust axis anywhere - a button to it would open only absents',
    );
    expect(find.text('Overall Trust Score'), findsOneWidget);
  });
}
