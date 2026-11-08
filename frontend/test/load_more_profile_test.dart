import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  setUp(() => WidgetController.hitTestWarningShouldBeFatal = true);
  tearDown(() => WidgetController.hitTestWarningShouldBeFatal = false);

  testWidgets('an approved Shelf action is optional and preserves held posts', (
    WidgetTester tester,
  ) async {
    final queries = <EngineRequest>[];
    final responses = <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'signed-in',
        'npub': 'npub1signedin',
      },
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'post.feed': <String, Object?>{'posts': <Object>[]},
    };
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(authorPubkey: 'viewed-author'),
      responses: responses,
      onSend: (request) {
        if (request.operation == 'feed') {
          queries.add(request);
        }
        if (request.module == 'post' && request.operation == 'feed') {
          final isAsk = request.payload['askNetwork'] == true;
          responses['post.feed'] = <String, Object?>{
            'posts': <Object>[
              <String, Object?>{
                'note': <String, Object?>{
                  'ID': 'held-post',
                  'Content': 'The held post stays visible.',
                  'Timestamp': '2026-01-01T00:00:00Z',
                  'Author': <String, Object?>{
                    'Node': <String, Object?>{'Pubkey': 'viewed-author'},
                  },
                },
              },
            ],
            'pending': isAsk,
            'askIssued': isAsk,
            if (isAsk) 'queryId': 'shelf-query-1',
          };
        }
      },
    );
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(queries, isNotEmpty);

    await tester.ensureVisible(find.text('Load older posts'));
    await tester.pump();
    await tester.tap(find.text('Load older posts'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('No').hitTestable());
    await tester.pumpAndSettle();
    expect(queries.where((q) => q.payload['askNetwork'] == true), isEmpty);

    await tester.ensureVisible(find.text('Load older posts'));
    await tester.pump();
    await tester.tap(find.text('Load older posts'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Yes').hitTestable());
    await tester.pumpAndSettle();
    final asks = queries
        .where((q) => q.payload['askNetwork'] == true)
        .toList(growable: false);
    expect(asks, hasLength(1));
    expect(asks.single.payload['authors'], <String>['viewed-author']);
    expect(find.text('The held post stays visible.'), findsOneWidget);
    expect(find.text('Asking for older posts'), findsOneWidget);
  });
}
