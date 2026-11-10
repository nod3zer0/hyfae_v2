import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/modules/wiki/widgets/wiki_debate_view.dart';
import 'package:frontend/modules/wiki/widgets/wiki_line_authors_view.dart';
import 'package:frontend/modules/wiki/widgets/wiki_revision_endorsement_actions.dart';
import 'package:frontend/modules/wiki/wiki_diff_screen.dart';
import 'package:frontend/modules/wiki/wiki_collaboration_provider.dart';
import 'package:frontend/modules/wiki/wiki_edit_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/shared/widgets/copyable_error_text.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';
import 'wiki_collaboration_test_engine.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  final WikiRevision revision = WikiRevision.fromWire(
    WikiCollaborationTestEngine.revision('rev-new'),
  );
  final WikiRevision oldRevision = WikiRevision.fromWire(
    WikiCollaborationTestEngine.revision(
      'rev-old',
      content: 'old first\nold second',
      createdAt: 1769999999,
    ),
  );

  Future<WikiCollaborationTestEngine> pump(
    WidgetTester tester,
    Widget child,
    WikiCollaborationTestEngine engine,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(body: child),
      engine: engine,
      appTheme: true,
    );
    await tester.pumpAndSettle();
    return engine;
  }

  testWidgets('debate shows every ReplyTo depth and creates root and reply', (
    WidgetTester tester,
  ) async {
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
    engine.comments['rev-new'] = <Map<String, Object?>>[
      WikiCollaborationTestEngine.note(
        id: 'root',
        parentId: 'rev-new',
        content: 'Root question',
        author: 'alice',
      ),
      WikiCollaborationTestEngine.note(
        id: 'answer',
        parentId: 'root',
        content: 'Ordinary answer, not a split anchor',
        author: 'bob',
      ),
      WikiCollaborationTestEngine.note(
        id: 'nested',
        parentId: 'answer',
        content: 'Second-level follow up',
        author: 'carol',
      ),
    ];
    await pump(tester, const WikiDebateView(revisionId: 'rev-new'), engine);

    expect(find.text('Root question'), findsOneWidget);
    expect(find.text('Ordinary answer, not a split anchor'), findsOneWidget);
    expect(find.text('Second-level follow up'), findsOneWidget);
    expect(find.text('Debate (3)'), findsNothing);
    expect(find.text('Discussion (3)'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'New root comment');
    await tester.pump();
    ScaffoldMessenger.of(
      tester.element(find.byType(Scaffold)),
    ).clearSnackBars();
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Reply'));
    await tester.pumpAndSettle();
    expect(find.text('New root comment'), findsOneWidget);

    await tester.tap(find.widgetWithText(TextButton, 'Reply').first);
    await tester.pump();
    expect(find.textContaining('Replying to comment root'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'New nested reply');
    await tester.pump();
    ScaffoldMessenger.of(
      tester.element(find.byType(Scaffold)),
    ).clearSnackBars();
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Reply'));
    await tester.pumpAndSettle();
    expect(find.text('New nested reply'), findsOneWidget);

    final List<EngineRequest> creates = engine.requests
        .where((EngineRequest request) => request.operation == 'create')
        .toList(growable: false);
    expect(creates[0].payload, <String, Object?>{
      'rootId': 'rev-new',
      'content': 'New root comment',
    });
    expect(creates[1].payload, <String, Object?>{
      'rootId': 'rev-new',
      'parentId': 'root',
      'content': 'New nested reply',
    });
  });

  testWidgets('debate has true empty and retryable error states', (
    WidgetTester tester,
  ) async {
    final WikiCollaborationTestEngine emptyEngine =
        WikiCollaborationTestEngine();
    await pump(
      tester,
      const WikiDebateView(revisionId: 'rev-new'),
      emptyEngine,
    );
    expect(
      find.textContaining('No comments on this revision yet'),
      findsOneWidget,
    );

    // Replacing the root keeps a family provider with the same revision
    // alive. Dispose the old view before overriding its engine.
    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pump();
    final WikiCollaborationTestEngine failedEngine =
        WikiCollaborationTestEngine();
    failedEngine.failures['comment.list'] = 'diagnostic relay detail';
    await pump(
      tester,
      const WikiDebateView(revisionId: 'rev-new'),
      failedEngine,
    );
    expect(find.byType(CopyableErrorText), findsOneWidget);
    expect(find.textContaining('diagnostic relay detail'), findsOneWidget);
    expect(
      find.textContaining('No comments on this revision yet'),
      findsNothing,
    );
  });

  testWidgets(
    'line authors render provenance, partial warning, and real diff',
    (WidgetTester tester) async {
      final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
      engine.blame['rev-new'] = <String, Object?>{
        'revisionId': 'rev-new',
        'complete': false,
        'lines': <Map<String, Object?>>[
          <String, Object?>{
            'number': 1,
            'content': 'first line',
            'authorPubkey': 'alice',
            'revisionId': 'rev-old',
          },
          <String, Object?>{
            'number': 2,
            'content': 'second line',
            'authorPubkey': '',
            'revisionId': '',
          },
        ],
      };
      await pump(
        tester,
        WikiLineAuthorsView(
          revision: revision,
          availableRevisions: <WikiRevision>[revision, oldRevision],
        ),
        engine,
      );

      expect(find.text('first line'), findsOneWidget);
      expect(find.text('second line'), findsOneWidget);
      expect(
        find.text('alice introduced this line in revision rev-old'),
        findsOneWidget,
      );
      expect(find.textContaining('Origin unknown'), findsOneWidget);
      expect(
        find.textContaining('Local history is incomplete'),
        findsOneWidget,
      );

      await tester.tap(find.text('Compare with current'));
      await tester.pumpAndSettle();
      final WikiDiffScreen diff = tester.widget(find.byType(WikiDiffScreen));
      expect(diff.primaryContent, oldRevision.content);
      expect(diff.alternateContent, revision.content);
      expect(diff.primaryLabel, contains('rev-old'));
      expect(diff.alternateLabel, contains('rev-new'));
    },
  );

  testWidgets('own whole and ranged verdicts reload from backend', (
    WidgetTester tester,
  ) async {
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
    engine.endorsements['rev-new'] = <String, Object?>{
      'revisionId': 'rev-new',
      'labelerPubkey': 'viewer',
      'verdict': 'endorse',
      'reason': 'These exact lines',
      'createdAt': 1770000010,
      'startLine': 2,
      'endLine': 4,
    };
    await pump(
      tester,
      WikiRevisionEndorsementActions(revision: revision, onImprove: () {}),
      engine,
    );
    expect(
      find.text('Your recorded verdict on lines 2–4: endorse'),
      findsOneWidget,
    );
    expect(find.text('These exact lines'), findsOneWidget);

    engine.endorsements['rev-new'] = <String, Object?>{
      ...engine.endorsements['rev-new']!,
      'startLine': 0,
      'endLine': 0,
      'reason': '',
    };
    await pump(
      tester,
      WikiRevisionEndorsementActions(revision: revision, onImprove: () {}),
      engine,
    );
    final container = ProviderScope.containerOf(
      tester.element(find.byType(WikiRevisionEndorsementActions)),
    );
    await container
        .read(wikiViewerEndorsementProvider('rev-new').notifier)
        .refresh();
    await tester.pumpAndSettle();
    expect(
      find.text('Your recorded whole-revision verdict: endorse'),
      findsOneWidget,
    );
    expect(
      find.text('Your recorded verdict on lines 2–4: endorse'),
      findsNothing,
    );
    expect(find.byIcon(Icons.thumb_down_outlined), findsNothing);
  });

  testWidgets('legacy remote debunk is readable but has no debunk action', (
    WidgetTester tester,
  ) async {
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
    engine.endorsements['rev-new'] = <String, Object?>{
      'revisionId': 'rev-new',
      'labelerPubkey': 'viewer',
      'verdict': 'debunk',
      'reason': '',
      'createdAt': 1770000010,
      'startLine': 0,
      'endLine': 0,
    };
    await pump(
      tester,
      WikiRevisionEndorsementActions(revision: revision, onImprove: () {}),
      engine,
    );
    expect(
      find.text('Your recorded whole-revision verdict: debunk'),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.thumb_down_outlined), findsNothing);
    expect(
      engine.requests.where((EngineRequest r) => r.operation == 'endorse'),
      isEmpty,
    );
  });

  testWidgets('whole action omits range keys and sends no hidden action', (
    WidgetTester tester,
  ) async {
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
    bool improved = false;
    await pump(
      tester,
      WikiRevisionEndorsementActions(
        revision: revision,
        onImprove: () => improved = true,
      ),
      engine,
    );
    expect(
      engine.requests.where((EngineRequest r) => r.operation == 'endorse'),
      isEmpty,
    );
    await tester.tap(find.text('Endorse this revision'));
    await tester.pumpAndSettle();
    final EngineRequest write = engine.requests.singleWhere(
      (EngineRequest request) => request.operation == 'endorse',
    );
    expect(write.payload, <String, Object?>{
      'revisionId': 'rev-new',
      'verdict': 'endorse',
      'reason': '',
    });
    expect(write.payload.containsKey('startLine'), isFalse);
    expect(write.payload.containsKey('endLine'), isFalse);
    expect(find.text('Revision endorsement submitted'), findsOneWidget);

    await tester.tap(find.text('Improve'));
    expect(improved, isTrue);
    expect(
      engine.requests.where((EngineRequest r) => r.operation == 'endorse'),
      hasLength(1),
    );
  });

  testWidgets('passage confirmation ships exact revision and inclusive lines', (
    WidgetTester tester,
  ) async {
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine();
    await pumpLocalizedApp(
      tester,
      Consumer(
        builder: (BuildContext context, WidgetRef ref, _) => Scaffold(
          body: Center(
            child: FilledButton(
              onPressed: () => showWikiPassageEndorsement(
                context,
                ref,
                revision: revision,
                selectedText: 'second line',
                startLine: 2,
                endLine: 2,
              ),
              child: const Text('Open passage approval'),
            ),
          ),
        ),
      ),
      engine: engine,
      appTheme: true,
    );
    await tester.tap(find.text('Open passage approval'));
    await tester.pumpAndSettle();
    expect(find.text('Endorse this exact passage?'), findsOneWidget);
    expect(find.text('second line'), findsOneWidget);
    expect(find.text('rev-new'), findsOneWidget);
    expect(find.textContaining('Inclusive lines 2–2'), findsOneWidget);

    await tester.tap(find.text('Endorse selected lines'));
    await tester.pumpAndSettle();
    final EngineRequest write = engine.requests.singleWhere(
      (EngineRequest request) => request.operation == 'endorse',
    );
    expect(write.payload, <String, Object?>{
      'revisionId': 'rev-new',
      'verdict': 'endorse',
      'reason': '',
      'startLine': 2,
      'endLine': 2,
    });
    expect(
      engine.requests.any(
        (EngineRequest request) =>
            request.operation == 'acceptVersion' ||
            request.operation == 'resolveCurrent',
      ),
      isFalse,
    );
  });

  testWidgets(
    'article removes attach UI and Improve opens the existing editor',
    (WidgetTester tester) async {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine(
        revisions: <Map<String, Object?>>[
          WikiCollaborationTestEngine.revision('rev-new'),
        ],
      );
      await pumpLocalizedApp(
        tester,
        WikiArticleScreen(
          article: WikiArticleRef(authorPubkey: 'author', dTag: 'mycology-101'),
        ),
        engine: engine,
        appTheme: true,
      );
      await tester.pumpAndSettle();
      expect(find.byIcon(Icons.add_comment_outlined), findsNothing);
      expect(find.text('Attach context or label'), findsNothing);
      expect(find.text('debunk'), findsNothing);

      await tester.ensureVisible(find.text('Improve'));
      await tester.tap(find.text('Improve'));
      await tester.pumpAndSettle();
      expect(find.byType(WikiEditScreen), findsOneWidget);
      final WikiEditScreen editor = tester.widget(find.byType(WikiEditScreen));
      expect(editor.initialContent, revision.content);
    },
  );

  testWidgets('a reloaded version pin selects that exact revision debate', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'wiki_my_version_pins': jsonEncode(<String, String>{
        'author:mycology-101': 'rev-old',
      }),
    });
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine(
      revisions: <Map<String, Object?>>[
        WikiCollaborationTestEngine.revision(
          'rev-old',
          content: 'old first\nold second',
          createdAt: 1769999999,
        ),
        WikiCollaborationTestEngine.revision('rev-new'),
      ],
    );
    engine.comments['rev-old'] = <Map<String, Object?>>[
      WikiCollaborationTestEngine.note(
        id: 'old-root',
        parentId: 'rev-old',
        content: 'Only the old revision debate',
      ),
    ];
    engine.comments['rev-new'] = <Map<String, Object?>>[
      WikiCollaborationTestEngine.note(
        id: 'new-root',
        parentId: 'rev-new',
        content: 'Only the new revision debate',
      ),
    ];
    await pumpLocalizedApp(
      tester,
      WikiArticleScreen(
        article: WikiArticleRef(authorPubkey: 'author', dTag: 'mycology-101'),
      ),
      engine: engine,
      appTheme: true,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Debate'));
    await tester.pumpAndSettle();

    expect(find.text('Only the old revision debate'), findsOneWidget);
    expect(find.text('Only the new revision debate'), findsNothing);
    final Iterable<EngineRequest> lists = engine.requests.where(
      (EngineRequest request) =>
          request.operation == 'list' && request.module == 'comment',
    );
    expect(lists, isNotEmpty);
    expect(
      lists.every(
        (EngineRequest request) => request.payload['rootId'] == 'rev-old',
      ),
      isTrue,
    );
  });

  testWidgets('article load and save failures expose copyable details', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final WikiCollaborationTestEngine engine = WikiCollaborationTestEngine(
      revisions: <Map<String, Object?>>[
        WikiCollaborationTestEngine.revision('rev-new'),
      ],
    );
    engine.failures['wiki.save'] = 'complete save diagnostic';
    await pumpLocalizedApp(
      tester,
      WikiArticleScreen(
        article: WikiArticleRef(authorPubkey: 'author', dTag: 'mycology-101'),
      ),
      engine: engine,
      appTheme: true,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.bookmark_add_outlined));
    await tester.pumpAndSettle();
    expect(find.byType(CopyableErrorText), findsOneWidget);
    expect(find.textContaining('complete save diagnostic'), findsOneWidget);
    expect(find.text('Saved to your library'), findsNothing);
  });
}
