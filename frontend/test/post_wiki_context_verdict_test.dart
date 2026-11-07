import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/post_wiki_context_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// Answers post.getContext with one voted row and one unvoted row —
/// the post-improve-flow ticket-02 fixture: tally and tier ride every
/// voted attachment, myVote appears only once the viewer cast one.
class _GetContextEngine implements HyfaeEngine {
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    _controller.add(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: <String, Object?>{
          'contexts': <Object>[
            <String, Object?>{
              'context': <String, Object?>{
                'revisionId': 'rev-atlas',
                'authorPubkey': 'carol-key',
                'dTag': 'atlas',
                'attacherPubkey': 'frank-key',
                'revision': <String, Object?>{
                  'title': 'Atlas',
                  'content': 'the article body',
                },
              },
              'wotScore': 0.6,
              'tally': 0.5667,
              'tier': 'plain',
              'myVote': true,
              'attachedByViewer': true,
            },
            <String, Object?>{
              'context': <String, Object?>{
                'revisionId': 'rev-bonfire',
                'authorPubkey': 'carol-key',
                'dTag': 'bonfire',
                'attacherPubkey': 'dave-key',
                // A reference-only row: the node never fetched this
                // revision, so the title is absent too.
              },
              'wotScore': 0.2,
              'tally': 0,
            },
          ],
        },
      ),
    );
    return 0;
  }
}

void main() {
  test('getContext rows decode their verdict state', () async {
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(_GetContextEngine())],
    );
    addTearDown(container.dispose);
    final listener = container.listen(
      postWikiContextProvider('post-1'),
      (_, __) {},
    );

    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(const Duration(milliseconds: 50));

    final state = listener.read();
    expect(state.hasError, isFalse);
    final blocks = state.value!;
    expect(blocks, hasLength(2));

    final voted = blocks[0];
    expect(voted.id, 'rev-atlas');
    expect(voted.author, 'carol-key');
    expect(voted.dTag, 'atlas');
    expect(voted.attacher, 'frank-key');
    expect(voted.title, 'Atlas');
    expect(voted.content, 'the article body');
    expect(voted.wotScore, 3.0); // 0.6 on the engine scale, ×5 at the parse
    expect(voted.tier, 'plain');
    expect(voted.myVote, isTrue);
    expect(voted.attachedByViewer, isTrue);
    expect(voted.copyWith(title: 'copied').attachedByViewer, isTrue);

    final unvoted = blocks[1];
    expect(unvoted.title, '', reason: 'a reference-only row has no revision');
    expect(unvoted.tier, isNull);
    expect(
      unvoted.myVote,
      isNull,
      reason: 'omitted on the wire until the viewer votes',
    );
    expect(unvoted.attachedByViewer, isFalse);
  });
}
