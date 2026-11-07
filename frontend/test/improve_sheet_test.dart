import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/post_wiki_context_provider.dart';
import 'package:frontend/modules/wiki/models/wiki_block.dart';
import 'package:frontend/shared/widgets/improve_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

/// Post-improve-flow ticket 03: the Improve sheet is the one place a
/// post's escalation lives - the community's contexts with their
/// verdicts and votes, the viewer's own single slot, and a fork per
/// row on the pinned revision.
const String mePubkey = 'mememememe-mememememe-mememememe';

WikiBlock _block({
  String id = 'rev-atlas',
  String author = 'carol-pubkey-hex-0123456789',
  String content = 'the article body',
  double wotScore = 4,
  String title = 'Atlas',
  List<String> tags = const <String>[],
  String? dTag = 'atlas',
  String? attacher = 'frank-pubkey-hex-012345678',
  String? tier,
  bool? myVote,
  bool attachedByViewer = false,
}) {
  return WikiBlock(
    id: id,
    author: author,
    content: content,
    wotScore: wotScore,
    title: title,
    tags: tags,
    dTag: dTag,
    attacher: attacher,
    tier: tier,
    myVote: myVote,
    attachedByViewer: attachedByViewer,
  );
}

Finder _textButtonWithText(String label) => find.ancestor(
  of: find.text(label),
  matching: find.byWidgetPredicate((widget) => widget is TextButton),
);

void _expectDetachFeedbackInSheet() {
  expect(
    find.descendant(
      of: find.byType(SingleChildScrollView),
      matching: find.byKey(const ValueKey('detach-context-feedback')),
    ),
    findsOneWidget,
    reason: 'the outcome belongs above the modal barrier, not below it',
  );
}

Future<void> _pumpSheet(
  WidgetTester tester, {
  List<WikiBlock> blocks = const <WikiBlock>[],
  Map<String, Map<String, Object?>> responses =
      const <String, Map<String, Object?>>{},
  void Function(EngineRequest request)? onSend,
}) async {
  // The sheet is capped at 0.8 of the viewport and scrolls inside;
  // a tall viewport keeps every row built for the finders.
  tester.view.physicalSize = const Size(900, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);

  await pumpLocalizedApp(
    tester,
    Builder(
      builder: (BuildContext context) => Scaffold(
        body: Center(
          child: FilledButton(
            onPressed: () => ImproveSheet.show(
              context,
              postId: 'post-1',
              targetNickname: 'alice',
              targetContent: 'the post text',
            ),
            child: const Text('open'),
          ),
        ),
      ),
    ),
    appTheme: true,
    responses: <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': mePubkey,
        'npub': 'npub1mememememe',
      },
      ...responses,
    },
    overrides: <Override>[
      postWikiContextProvider('post-1').overrideWith((_) async => blocks),
    ],
    onSend: onSend,
  );
  await tester.pump();
  await tester.pump();
  await tester.tap(find.text('open'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

void main() {
  testWidgets('an empty sheet renders both sections empty, honestly', (
    tester,
  ) async {
    await _pumpSheet(tester);

    expect(find.text('Improve this post'), findsOneWidget);
    expect(
      find.text('No one has attached context to this post yet.'),
      findsOneWidget,
    );
    expect(
      find.text('You have not attached an article to this post yet.'),
      findsOneWidget,
    );
    // Nothing to fork and nothing to replace in an empty sheet: neither
    // affordance pretends otherwise.
    expect(find.text('Improve'), findsNothing);
    expect(
      find.text('This replaces the article you attached before.'),
      findsNothing,
    );
  });

  testWidgets('a voted row shows its tier and my recorded verdict', (
    tester,
  ) async {
    await _pumpSheet(
      tester,
      blocks: <WikiBlock>[_block(tier: 'plain', myVote: true)],
    );

    expect(find.text('Atlas'), findsOneWidget);
    expect(
      find.text('noted'),
      findsOneWidget,
      reason: 'the plain tier badge of a voted row',
    );
    expect(
      find.text('Your verdict was recorded — valid check'),
      findsOneWidget,
    );
    // A second verdict is one more vote, never a disabled mystery: the
    // buttons stay armed next to the recorded state.
    expect(
      tester
          .widget<TextButton>(find.widgetWithText(TextButton, 'Valid'))
          .onPressed,
      isNotNull,
    );
  });

  testWidgets('a reference-only row disables fork with its sentence', (
    tester,
  ) async {
    await _pumpSheet(
      tester,
      blocks: <WikiBlock>[
        _block(id: 'rev-ghost', title: '', content: '', dTag: 'ghost'),
      ],
    );

    expect(find.text('untitled revision'), findsOneWidget);
    expect(
      find.text(
        'This revision is not on your node yet, so it cannot be improved here.',
      ),
      findsOneWidget,
    );
    // find.byType matches the EXACT runtime type, so TextButton.icon's
    // private _TextButtonWithIcon subclass is invisible to it (measured,
    // not assumed); the predicate's `is` check is the subtype-aware form.
    expect(
      tester
          .widget<TextButton>(
            find.ancestor(
              of: find.text('Improve'),
              matching: find.byWidgetPredicate((w) => w is TextButton),
            ),
          )
          .onPressed,
      isNull,
    );
  });

  testWidgets('the replace sentence appears exactly when my slot is occupied', (
    tester,
  ) async {
    await _pumpSheet(
      tester,
      blocks: <WikiBlock>[
        _block(attacher: mePubkey, title: 'My context', dTag: 'mine'),
        _block(title: 'Atlas'),
      ],
    );

    // My attachment renders under Yours; the community section keeps
    // only the other attachers' rows.
    expect(
      find.text('This replaces the article you attached before.'),
      findsOneWidget,
    );
    expect(find.text('My context'), findsOneWidget);
    expect(find.text('Atlas'), findsOneWidget);
    expect(
      find.text('No one has attached context to this post yet.'),
      findsNothing,
    );
  });

  testWidgets('no attachment of mine means no replace sentence', (
    tester,
  ) async {
    await _pumpSheet(tester, blocks: <WikiBlock>[_block()]);

    expect(
      find.text('This replaces the article you attached before.'),
      findsNothing,
    );
    expect(
      find.text('You have not attached an article to this post yet.'),
      findsOneWidget,
    );
  });

  testWidgets('the attach-mine search scopes to my articles', (tester) async {
    await _pumpSheet(
      tester,
      responses: <String, Map<String, Object?>>{
        'wiki.search': <String, Object?>{
          'revisions': <Object>[
            <String, Object?>{
              'id': 'rev-mine',
              'dTag': 'mine',
              'title': 'My article',
              'content': 'mine',
              'authorPubkey': mePubkey,
              'createdAt': 1000,
            },
            <String, Object?>{
              'id': 'rev-carol',
              'dTag': 'carols',
              'title': 'Carols article',
              'content': 'carols',
              'authorPubkey': 'carol-pubkey-hex-0123456789',
              'createdAt': 1001,
            },
          ],
        },
      },
    );

    await tester.enterText(find.byType(TextField), 'myco');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('My article'), findsOneWidget);
    expect(
      find.text('Carols article'),
      findsNothing,
      reason:
          'attaching somebody else'
          's article is the community rows'
          ' job',
    );
  });

  testWidgets('own removal confirms and identifies only the post', (
    tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await _pumpSheet(
      tester,
      blocks: <WikiBlock>[_block(attacher: mePubkey, title: 'My context')],
      responses: <String, Map<String, Object?>>{
        'post.detachContext': <String, Object?>{
          'detached': true,
          'published': true,
        },
      },
      onSend: (request) {
        if (request.operation == 'detachContext') requests.add(request);
      },
    );

    await tester.tap(_textButtonWithText('Remove my attachment'));
    await tester.pumpAndSettle();
    expect(find.text('Remove my attachment?'), findsOneWidget);
    expect(
      find.textContaining('The post, the article, and other people'),
      findsOneWidget,
    );
    expect(requests, isEmpty, reason: 'opening confirmation must not publish');

    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(requests, isEmpty);

    await tester.tap(_textButtonWithText('Remove my attachment'));
    await tester.pumpAndSettle();
    await tester.tap(
      find.descendant(
        of: find.byType(AlertDialog),
        matching: _textButtonWithText('Remove my attachment'),
      ),
    );
    await tester.pumpAndSettle();

    expect(requests, hasLength(1));
    expect(requests.single.type, EngineOperationType.command);
    expect(requests.single.module, 'post');
    expect(requests.single.operation, 'detachContext');
    expect(
      requests.single.payload,
      <String, Object?>{'postId': 'post-1'},
      reason:
          'the deletion signer, never a card attacher, identifies the owner',
    );
    expect(
      find.text(
        'Your attachment was removed and its deletion request was published.',
      ),
      findsOneWidget,
    );
    _expectDetachFeedbackInSheet();
  });

  testWidgets(
    'collapsed ownership enables removal and reports unpublished deletion',
    (tester) async {
      await _pumpSheet(
        tester,
        blocks: <WikiBlock>[
          _block(attacher: 'more-trusted-bob', attachedByViewer: true),
        ],
        responses: <String, Map<String, Object?>>{
          'post.detachContext': <String, Object?>{
            'detached': true,
            'published': false,
          },
        },
      );

      expect(
        find.text('This replaces the article you attached before.'),
        findsOneWidget,
      );
      expect(_textButtonWithText('Remove my attachment'), findsOneWidget);
      await tester.tap(_textButtonWithText('Remove my attachment'));
      await tester.pumpAndSettle();
      await tester.tap(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: _textButtonWithText('Remove my attachment'),
        ),
      );
      await tester.pumpAndSettle();

      expect(
        find.text(
          'Your attachment was removed on this device, but the deletion request was not published.',
        ),
        findsOneWidget,
      );
      _expectDetachFeedbackInSheet();
    },
  );

  testWidgets('another attendee alone never exposes own removal', (
    tester,
  ) async {
    await _pumpSheet(tester, blocks: <WikiBlock>[_block()]);

    expect(find.text('Remove my attachment'), findsNothing);
  });
}
