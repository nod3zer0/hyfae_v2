// NIP-18 quote flow: an ordinary post with a q target, not a thread
// comment. Covers the write contract, source embedding, missing-target
// honesty, and bounded rendering when the target itself has a q tag.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/widgets/quoted_post_block.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Post _source() => Post(
  id: 'a' * 64,
  author: Profile(pubkey: 'a' * 64, nickname: 'Alice'),
  content: 'the original post',
  timestamp: DateTime.parse('2026-11-14T10:00:00Z'),
  tags: const <String>['mycology'],
);

Map<String, Object?> _sourcePayload() => <String, Object?>{
  'post': <String, Object?>{
    'note': <String, Object?>{
      'ID': _source().id,
      'Content': _source().content,
      'Timestamp': _source().timestamp.toIso8601String(),
      'Author': <String, Object?>{
        'Node': <String, Object?>{
          'Pubkey': _source().author.pubkey,
          'Name': 'Alice',
        },
      },
      // Even an adversarial back-reference cannot expand the preview
      // recursively: this renderer names the preview's fields directly.
      'quoteId': 'a' * 64,
    },
  },
};

void main() {
  testWidgets('the quote button creates a post with q and inherited tags', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(body: TwitterPostCard(post: _source())),
      onSend: requests.add,
    );
    await tester.tap(find.byIcon(Icons.repeat));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'my quoted commentary');
    await tester.tap(find.text('Quote').last);
    await tester.pumpAndSettle();

    final EngineRequest created = requests.singleWhere(
      (EngineRequest req) => req.module == 'post' && req.operation == 'create',
    );
    expect(created.payload, <String, Object?>{
      'content': 'my quoted commentary',
      'quoteId': 'a' * 64,
      'tags': <String>['mycology'],
    });
    expect(
      requests.any(
        (EngineRequest req) =>
            req.module == 'comment' && req.operation == 'create',
      ),
      isFalse,
      reason: 'quoted commentary must not masquerade as a thread comment',
    );
  });

  testWidgets('a q row embeds the original without nested post controls', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            TwitterPostCard(
              post: _source().copyWith(
                id: 'b' * 64,
                content: 'my commentary',
                quoteId: 'a' * 64,
              ),
            ),
          ],
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'post.get': _sourcePayload(),
        'postLabels': <String, Object?>{'applied': <Object?>[]},
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('my commentary'), findsOneWidget);
    expect(find.text('the original post'), findsOneWidget);
    expect(find.byType(QuotedPostBlock), findsOneWidget);
    // Exactly one card exists: the source is a bounded inline preview,
    // not a recursively nested post card (the q-back-ref is harmless).
    expect(find.byType(TwitterPostCard), findsOneWidget);
  });

  testWidgets('an unavailable q target stays an honest source placeholder', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: QuotedPostBlock(quoteId: 'missing')),
      failures: <String, Map<String, Object?>>{
        'post.get': <String, Object?>{'message': 'not held'},
      },
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('not available on this device'), findsOneWidget);
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });
}
