import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _post(String id, String content) => <String, Object?>{
  'note': <String, Object?>{
    'ID': id,
    'Content': content,
    'Timestamp': '2026-01-02T00:00:00Z',
    'Author': <String, Object?>{
      'Node': <String, Object?>{'Pubkey': 'author', 'Name': 'Alice'},
    },
    'Tags': <String>['golang'],
  },
  'numRaters': 0,
};

void main() {
  testWidgets('inserting a head post preserves the reading position', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(500, 700));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final prose = List<String>.filled(6, 'reading line').join('\n');
    final responses = <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{'pubkey': 'self'},
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'calendar.feed': <String, Object?>{'events': <Object?>[]},
      'post.feed': <String, Object?>{
        'posts': <Object?>[
          for (var i = 0; i < 6; i++) _post('old-$i', 'old-$i\n$prose'),
        ],
      },
    };
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(responses: responses, onSend: requests.add);
    await pumpLocalizedApp(
      tester,
      const FeedScreen(initialTag: 'golang'),
      engine: engine,
    );
    await tester.pumpAndSettle();

    final feed = find.byType(CustomScrollView);
    await tester.drag(feed, const Offset(0, -350));
    await tester.pumpAndSettle();
    final controller = tester.widget<CustomScrollView>(feed).controller!;
    expect(controller.offset, greaterThan(0));
    final before = tester.getRect(find.textContaining('old-3')).top;
    final beforeReads = requests
        .where((request) => request.operation == 'feed')
        .length;

    responses['post.feed'] = <String, Object?>{
      'posts': <Object?>[
        _post('new-head', 'new-head\n$prose'),
        for (var i = 0; i < 6; i++) _post('old-$i', 'old-$i\n$prose'),
      ],
    };
    engine.emit(
      const EngineEvent(
        type: 'notification',
        module: 'post',
        operation: 'post.ingested',
      ),
    );
    await tester.pump();
    await tester.pumpAndSettle();

    expect(
      requests.where((request) => request.operation == 'feed').length,
      greaterThan(beforeReads),
      reason: 'the ingest must actually refresh the feed',
    );
    final after = tester.getRect(find.textContaining('old-3')).top;
    expect(after, closeTo(before, 1));
  });
}
