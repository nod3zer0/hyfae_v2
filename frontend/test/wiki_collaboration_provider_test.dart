import 'dart:async';

// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show ProviderListenable;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_collaboration_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'wiki_collaboration_test_engine.dart';

void main() {
  ProviderContainer container(WikiCollaborationTestEngine engine) {
    final ProviderContainer value = ProviderContainer(
      overrides: <Override>[engineProvider.overrideWithValue(engine)],
    );
    addTearDown(value.dispose);
    return value;
  }

  Future<void> loaded(
    ProviderContainer container,
    ProviderListenable<Object?> provider,
  ) {
    final Completer<void> done = Completer<void>();
    late final ProviderSubscription<Object?> subscription;
    subscription = container.listen<Object?>(provider, (_, Object? next) {
      final bool loading = switch (next) {
        WikiDebateState state => state.loading,
        WikiBlameState state => state.loading,
        WikiViewerEndorsementState state => state.loading,
        _ => false,
      };
      if (!loading && !done.isCompleted) done.complete();
    }, fireImmediately: true);
    addTearDown(subscription.close);
    container.read(provider);
    return done.future.timeout(const Duration(seconds: 2));
  }

  test('debate maps real IDs and creates root and parent replies', () async {
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
    engine.comments['rev-a'] = <Map<String, Object?>>[
      WikiCollaborationTestEngine.note(
        id: 'root-comment',
        parentId: 'rev-a',
        content: 'Root comment',
        author: 'alice',
      ),
      WikiCollaborationTestEngine.note(
        id: 'reply-comment',
        parentId: 'root-comment',
        content: 'Existing reply',
        author: 'bob',
      ),
    ];
    final ProviderContainer providers = container(engine);
    final Future<void> initial = loaded(providers, wikiDebateProvider('rev-a'));
    providers.read(wikiDebateProvider('rev-a'));
    await initial;

    WikiDebateState state = providers.read(wikiDebateProvider('rev-a'));
    expect(state.comments.map((WikiDebateComment c) => c.id), <String>[
      'root-comment',
      'reply-comment',
    ]);
    expect(state.comments[1].parentId, 'root-comment');
    expect(state.comments[1].authorPubkey, 'bob-pubkey');

    final WikiDebateController controller = providers.read(
      wikiDebateProvider('rev-a').notifier,
    );
    await controller.post('New top level');
    await controller.post('Nested response', parentId: 'root-comment');

    final List<EngineRequest> creates = engine.requests
        .where(
          (EngineRequest request) =>
              request.module == 'comment' && request.operation == 'create',
        )
        .toList(growable: false);
    expect(creates[0].payload, <String, Object?>{
      'rootId': 'rev-a',
      'content': 'New top level',
    });
    expect(creates[1].payload, <String, Object?>{
      'rootId': 'rev-a',
      'parentId': 'root-comment',
      'content': 'Nested response',
    });
    state = providers.read(wikiDebateProvider('rev-a'));
    expect(state.comments, hasLength(4));
    expect(state.comments.last.parentId, 'root-comment');
  });

  test(
    'a failed debate load remains an error, not a fake empty thread',
    () async {
      final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
      engine.failures['comment.list'] = 'relay unavailable';
      final ProviderContainer providers = container(engine);
      final Future<void> initial = loaded(
        providers,
        wikiDebateProvider('rev-a'),
      );
      providers.read(wikiDebateProvider('rev-a'));
      await initial;

      final WikiDebateState state = providers.read(wikiDebateProvider('rev-a'));
      expect(state.loading, isFalse);
      expect(state.comments, isEmpty);
      expect(state.error, contains('relay unavailable'));
    },
  );

  test(
    'blame preserves content, origins, and partial-history disclosure',
    () async {
      final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
      engine.blame['rev-a'] = <String, Object?>{
        'revisionId': 'rev-a',
        'complete': false,
        'lines': <Map<String, Object?>>[
          <String, Object?>{
            'number': 1,
            'content': 'first',
            'authorPubkey': 'alice',
            'revisionId': 'rev-old',
          },
          <String, Object?>{
            'number': 2,
            'content': 'locally unresolved',
            'authorPubkey': '',
            'revisionId': '',
          },
        ],
      };
      final ProviderContainer providers = container(engine);
      final Future<void> initial = loaded(
        providers,
        wikiBlameProvider('rev-a'),
      );
      providers.read(wikiBlameProvider('rev-a'));
      await initial;

      final WikiBlameState state = providers.read(wikiBlameProvider('rev-a'));
      expect(state.complete, isFalse);
      expect(state.lines, hasLength(2));
      expect(state.lines.first.content, 'first');
      expect(state.lines.first.authorPubkey, 'alice');
      expect(state.lines.first.revisionId, 'rev-old');
      expect(state.lines.last.number, 2);
      expect(state.lines.last.content, 'locally unresolved');
    },
  );

  test(
    'viewer verdicts reload per immutable revision without leaking',
    () async {
      final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
      engine.endorsements['rev-a'] = <String, Object?>{
        'revisionId': 'rev-a',
        'labelerPubkey': 'viewer',
        'verdict': 'endorse',
        'reason': 'specific passage',
        'createdAt': 1770000010,
        'startLine': 2,
        'endLine': 4,
      };
      engine.endorsements['rev-b'] = <String, Object?>{
        'revisionId': 'rev-b',
        'labelerPubkey': 'viewer',
        'verdict': 'debunk',
        'reason': 'legacy remote verdict still renders',
        'createdAt': 1770000020,
        'startLine': 0,
        'endLine': 0,
      };
      final ProviderContainer providers = container(engine);
      final Future<void> aLoaded = loaded(
        providers,
        wikiViewerEndorsementProvider('rev-a'),
      );
      final Future<void> bLoaded = loaded(
        providers,
        wikiViewerEndorsementProvider('rev-b'),
      );
      providers.read(wikiViewerEndorsementProvider('rev-a'));
      providers.read(wikiViewerEndorsementProvider('rev-b'));
      await Future.wait(<Future<void>>[aLoaded, bLoaded]);

      final WikiViewerEndorsement a = providers
          .read(wikiViewerEndorsementProvider('rev-a'))
          .endorsement!;
      final WikiViewerEndorsement b = providers
          .read(wikiViewerEndorsementProvider('rev-b'))
          .endorsement!;
      expect(a.revisionId, 'rev-a');
      expect(a.verdict, 'endorse');
      expect((a.startLine, a.endLine), (2, 4));
      expect(b.revisionId, 'rev-b');
      expect(b.verdict, 'debunk');
      expect(b.isWholeRevision, isTrue);

      engine.endorsements['rev-a'] = <String, Object?>{
        ...engine.endorsements['rev-a']!,
        'startLine': 0,
        'endLine': 0,
        'reason': 'reloaded whole verdict',
      };
      await providers
          .read(wikiViewerEndorsementProvider('rev-a').notifier)
          .refresh();
      final WikiViewerEndorsement reloaded = providers
          .read(wikiViewerEndorsementProvider('rev-a'))
          .endorsement!;
      expect(reloaded.isWholeRevision, isTrue);
      expect(reloaded.reason, 'reloaded whole verdict');
      expect(
        providers
            .read(wikiViewerEndorsementProvider('rev-b'))
            .endorsement!
            .revisionId,
        'rev-b',
      );
    },
  );

  test(
    'whole and exact-range endorsements use distinct wire payloads',
    () async {
      final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
      final ProviderContainer providers = container(engine);
      final Future<void> initial = loaded(
        providers,
        wikiViewerEndorsementProvider('rev-a'),
      );
      providers.read(wikiViewerEndorsementProvider('rev-a'));
      await initial;
      final WikiViewerEndorsementController controller = providers.read(
        wikiViewerEndorsementProvider('rev-a').notifier,
      );

      await controller.endorse();
      await controller.endorse(startLine: 3, endLine: 7);

      final List<EngineRequest> writes = engine.requests
          .where((EngineRequest request) => request.operation == 'endorse')
          .toList(growable: false);
      expect(writes, hasLength(2));
      expect(writes.first.payload, <String, Object?>{
        'revisionId': 'rev-a',
        'verdict': 'endorse',
        'reason': '',
      });
      expect(writes.first.payload.containsKey('startLine'), isFalse);
      expect(writes.first.payload.containsKey('endLine'), isFalse);
      expect(writes.last.payload, <String, Object?>{
        'revisionId': 'rev-a',
        'verdict': 'endorse',
        'reason': '',
        'startLine': 3,
        'endLine': 7,
      });
      expect(
        engine.requests.any(
          (EngineRequest request) =>
              request.operation == 'acceptVersion' ||
              request.operation == 'save',
        ),
        isFalse,
      );
      final WikiViewerEndorsement own = providers
          .read(wikiViewerEndorsementProvider('rev-a'))
          .endorsement!;
      expect((own.startLine, own.endLine), (3, 7));
    },
  );

  test(
    'selection line ranges are inclusive and exclude a trailing newline',
    () {
      const String content = 'zero\none\ntwo\nthree';
      expect(wikiSelectionLineRange(content, 0, 4), (1, 1));
      expect(wikiSelectionLineRange(content, 5, 9), (2, 2));
      expect(wikiSelectionLineRange(content, 5, 10), (2, 3));
      expect(wikiSelectionLineRange(content, 0, content.length), (1, 4));
      expect(wikiSelectionLineRange(content, 0, 0), isNull);
    },
  );
}
