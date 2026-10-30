import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/post_wiki_context_provider.dart';
import 'package:frontend/modules/wiki/models/wiki_block.dart';
import 'package:frontend/modules/wiki/wiki_edit_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

/// Post-improve-flow ticket 04: a fork published from a post's Improve
/// sheet attaches back as the viewer's own context - a named toggle
/// beside the propose one, default on, replace-aware in its wording,
/// and a failed attach is a named partial success, never an error that
/// implies the publish was lost.
const String mePubkey = 'mememememe-mememememe-mememememe';

WikiRevision _source() => WikiRevision(
  id: 'rev-src',
  dTag: 'atlas',
  title: 'Atlas',
  content: 'the article body',
  authorPubkey: 'carol-pubkey-hex-0123456789',
  tags: const <String>['myco'],
  createdAt: DateTime.fromMillisecondsSinceEpoch(0),
);

Future<void> _pumpEditor(
  WidgetTester tester,
  Widget screen, {
  List<WikiBlock> blocks = const <WikiBlock>[],
  Map<String, Map<String, Object?>> responses =
      const <String, Map<String, Object?>>{},
  void Function(EngineRequest request)? onSend,
}) async {
  tester.view.physicalSize = const Size(900, 1600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);

  await pumpLocalizedApp(
    tester,
    screen,
    appTheme: true,
    responses: <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': mePubkey,
        'npub': 'npub1mememememe',
      },
      ...responses,
    },
    onSend: onSend,
    overrides: <Override>[
      postWikiContextProvider('post-1').overrideWith((_) async => blocks),
    ],
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

void main() {
  testWidgets(
    'a fork from a post offers the attach-back toggle beside propose',
    (tester) async {
      await _pumpEditor(
        tester,
        WikiEditScreen(
          article: const WikiArticleRef(
            authorPubkey: 'carol-pubkey-hex-0123456789',
            dTag: 'atlas',
          ),
          forkOfRevision: _source(),
          boundPostId: 'post-1',
          boundPostSnippet: 'the post text',
          initialTitle: 'Atlas',
          initialContent: 'the article body',
        ),
      );

      expect(
        find.text('Also propose this as an update to the original author'),
        findsOneWidget,
      );
      expect(find.text('Attach as my context on the post'), findsOneWidget);
    },
  );

  testWidgets('a fork without a bound post has no attach toggle', (
    tester,
  ) async {
    await _pumpEditor(
      tester,
      WikiEditScreen(
        article: const WikiArticleRef(
          authorPubkey: 'carol-pubkey-hex-0123456789',
          dTag: 'atlas',
        ),
        forkOfRevision: _source(),
        initialTitle: 'Atlas',
        initialContent: 'the article body',
      ),
    );

    expect(find.text('Attach as my context on the post'), findsNothing);
  });

  testWidgets(
    'publishing a post-bound fork attaches the new revision back to the post',
    (tester) async {
      final List<EngineRequest> requests = <EngineRequest>[];
      await _pumpEditor(
        tester,
        WikiEditScreen(
          article: const WikiArticleRef(
            authorPubkey: 'carol-pubkey-hex-0123456789',
            dTag: 'atlas',
          ),
          forkOfRevision: _source(),
          boundPostId: 'post-1',
          boundPostSnippet: 'the post text',
          initialTitle: 'Atlas',
          initialContent: 'the article body',
        ),
        responses: <String, Map<String, Object?>>{
          'wiki.fork': <String, Object?>{
            'revision': <String, Object?>{
              'id': 'rev-new',
              'dTag': 'atlas',
              'title': 'Atlas, corrected',
              'content': 'the improved body',
              'authorPubkey': mePubkey,
              'createdAt': 1770000002,
            },
          },
          'wiki.proposeMerge': <String, Object?>{},
        },
        onSend: requests.add,
      );

      await tester.tap(find.text('Publish & propose to author'));
      // Bounded pumps, not pumpAndSettle: a successful submit navigates to
      // the article screen, whose unanswered ops spin forever (the
      // harness's lying-spinner rule).
      for (int i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }

      final List<EngineRequest> attaches = requests
          .where((r) => r.operation == 'attachContext')
          .toList();
      expect(
        attaches,
        hasLength(1),
        reason:
            'the fork published from a post attaches back as the viewer'
            's context',
      );
      expect(attaches.single.payload['postId'], 'post-1');
      expect(attaches.single.payload['revisionId'], 'rev-new');
      expect(
        requests.any((r) => r.operation == 'proposeMerge'),
        isTrue,
        reason: 'the propose toggle stayed exactly as authored - default on',
      );
    },
  );

  testWidgets(
    'the replace sentence appears when my attachment already exists',
    (tester) async {
      await _pumpEditor(
        tester,
        const WikiEditScreen(
          boundPostId: 'post-1',
          boundPostSnippet: 'the post text',
          isNewArticle: true,
          initialTitle: 'Draft from post',
          initialContent: '> the post text\n\n',
        ),
        blocks: <WikiBlock>[
          const WikiBlock(
            id: 'rev-mine',
            author: mePubkey,
            content: 'my context',
            wotScore: 5,
            title: 'My context',
            dTag: 'mine',
            attacher: mePubkey,
          ),
        ],
      );

      expect(
        find.text('This replaces the article you attached before.'),
        findsOneWidget,
      );
    },
  );
}
