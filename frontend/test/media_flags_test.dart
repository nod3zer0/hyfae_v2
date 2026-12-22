import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/modules/feed/widgets/tag_repair_sheet.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/providers/media_labels_provider.dart';
import 'package:frontend/shared/providers/cw_preferences_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

const String _hashA =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _hashB =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

const MediaAttachment _attachmentA = MediaAttachment(sha256: _hashA);
const MediaAttachment _attachmentB = MediaAttachment(sha256: _hashB);

Future<void> _chooseSpamAndSubmit(WidgetTester tester) async {
  await tester.ensureVisible(find.text('Spam'));
  await tester.tap(find.text('Spam'));
  await tester.pump();
  // The person target requires the prose (pins-and-saves ticket 03):
  // flagging the author is that path, so the harness always writes a
  // reason before submitting.
  await tester.ensureVisible(find.byType(TextField).last);
  await tester.enterText(find.byType(TextField).last, 'they spam my feed');
  await tester.pump();
  await tester.ensureVisible(find.text('Submit report'));
  await tester.tap(find.text('Submit report'));
  await tester.pumpAndSettle();
}

Future<void> _tapTarget(WidgetTester tester, String label) async {
  await tester.ensureVisible(find.widgetWithText(CheckboxListTile, label));
  await tester.tap(find.widgetWithText(CheckboxListTile, label));
  await tester.pump();
}

MediaFlagsView _flags({required bool trusted, String value = 'cw-gore'}) {
  final label = MediaLabelView(
    sha256: _hashA,
    namespace: 'annotation',
    value: value,
    reason: 'graphic',
    labelerPubkey: trusted ? 'viewer' : 'stranger',
    flaggerTrust: trusted ? 1 : 0,
  );
  return MediaFlagsView(
    trusted: trusted ? <MediaLabelView>[label] : const <MediaLabelView>[],
    untrusted: trusted ? const <MediaLabelView>[] : <MediaLabelView>[label],
    cw: CwPreferences(
      actions: value.startsWith('cw-')
          ? <String, String>{value.substring('cw-'.length): 'blur'}
          : const <String, String>{},
    ),
  );
}

void main() {
  for (final testCase in <(String, List<String>, List<String>)>[
    ('author only', <String>['Post', 'Author'], <String>['flagPerson']),
    ('post only', <String>[], <String>['flag']),
    ('media only', <String>['Post', 'Media'], <String>['flagMedia']),
    ('author and post', <String>['Author'], <String>['flagPerson', 'flag']),
    (
      'author and media',
      <String>['Post', 'Author', 'Media'],
      <String>['flagPerson', 'flagMedia'],
    ),
    ('post and media', <String>['Media'], <String>['flag', 'flagMedia']),
    (
      'all three targets',
      <String>['Author', 'Media'],
      <String>['flagPerson', 'flag', 'flagMedia'],
    ),
  ]) {
    testWidgets('target selection ${testCase.$1} sends its checked commands', (
      WidgetTester tester,
    ) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        Scaffold(
          body: ModerationSheet(
            postId: 'post-1',
            authorNickname: 'author',
            postAuthorPubkey: 'author-pubkey',
            media: const <MediaAttachment>[_attachmentA],
          ),
        ),
        onSend: requests.add,
      );

      for (final target in testCase.$2) {
        await _tapTarget(tester, target);
      }
      if (testCase.$1 == 'all three targets') {
        // One shared reason is sent to all selected targets, so only the
        // intersection of their vocabularies remains selectable.
        expect(find.text('Harassment'), findsNothing);
        expect(find.text('NSFW'), findsNothing);
        expect(find.text('Off-topic'), findsNothing);
        expect(find.text('Well-sourced'), findsNothing);
      }

      await _chooseSpamAndSubmit(tester);

      final reports = requests
          .where(
            (request) =>
                request.module == 'moderation' &&
                request.operation.startsWith('flag'),
          )
          .toList(growable: false);
      expect(
        reports.map((request) => request.operation),
        unorderedEquals(testCase.$3),
      );
      for (final request in reports) {
        expect(request.payload['namespace'], 'ugc');
        expect(request.payload['value'], 'spam');
        switch (request.operation) {
          case 'flagPerson':
            expect(request.payload['pubkey'], 'author-pubkey');
          case 'flag':
            expect(request.payload['postId'], 'post-1');
          case 'flagMedia':
            expect(request.payload['sha256'], _hashA);
        }
      }
    });
  }

  testWidgets('multi-media reports require and send the picked attachment', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ModerationSheet(
          postId: 'post-1',
          authorNickname: 'author',
          postAuthorPubkey: 'author-pubkey',
          media: const <MediaAttachment>[_attachmentA, _attachmentB],
        ),
      ),
      onSend: requests.add,
    );

    await _tapTarget(tester, 'Post');
    await _tapTarget(tester, 'Media');
    await _chooseSpamAndSubmit(tester);
    expect(
      find.text('Choose at least one attachment to report.'),
      findsOneWidget,
    );
    expect(
      requests.where((request) => request.operation == 'flagMedia'),
      isEmpty,
    );
    // The validation snack-bar covers the bottom submit button in this
    // compact test host; let its standard lifetime elapse before retrying.
    await tester.pump(const Duration(seconds: 4));
    await tester.pumpAndSettle();

    await _tapTarget(tester, 'Attachment 2');
    await tester.ensureVisible(find.text('Submit report'));
    await tester.tap(find.text('Submit report'));
    await tester.pumpAndSettle();

    final mediaReports = requests
        .where((request) => request.operation == 'flagMedia')
        .toList(growable: false);
    expect(mediaReports, hasLength(1));
    expect(mediaReports.single.payload['sha256'], _hashB);
  });

  testWidgets('accepting a media suggestion publishes an ordinary post label', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: TagRepairSheet(postId: 'post-1', currentTags: <String>['rust']),
      ),
      overrides: <Override>[
        mediaTagSuggestionsProvider('post-1').overrideWith(
          (_) async => const <MediaTagSuggestionView>[
            MediaTagSuggestionView(tag: 'go', tally: 0.67, flagCount: 2),
          ],
        ),
      ],
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    expect(find.text('From trusted attachment flags:'), findsOneWidget);
    await tester.tap(find.bySemanticsLabel('Accept community suggestion #go'));
    await tester.pump();
    expect(find.widgetWithText(Chip, '#go'), findsOneWidget);
    await tester.ensureVisible(find.text('Submit Repair'));
    await tester.tap(find.text('Submit Repair'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    // The accepted suggestion rides the community-tag write path
    // (moderation.tagPost), not the raw flag op: the handler narrows
    // {postId, tag} to annotation:tag/<name> itself, so the wire
    // carries no namespace/value pair.
    final writes = requests
        .where(
          (request) =>
              request.operation == 'tagPost' || request.operation == 'dispute',
        )
        .toList(growable: false);
    expect(writes, hasLength(1));
    expect(writes.single.module, 'moderation');
    expect(writes.single.operation, 'tagPost');
    expect(writes.single.payload, <String, Object?>{
      'postId': 'post-1',
      'tag': 'go',
    });
  });

  testWidgets('manual tag repair keeps its existing dispute operation', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: TagRepairSheet(postId: 'post-1', currentTags: <String>['rust']),
      ),
      overrides: <Override>[
        mediaTagSuggestionsProvider('post-1')
            .overrideWith((_) async => const <MediaTagSuggestionView>[]),
      ],
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    expect(find.text('From trusted attachment flags:'), findsNothing);
    await tester.tap(find.text('Add tag'));
    await tester.pump();
    await tester.enterText(find.byType(TextField), 'rust');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    await tester.ensureVisible(find.text('Submit Repair'));
    await tester.tap(find.text('Submit Repair'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    final writes = requests
        .where(
          (request) =>
              request.operation == 'flag' || request.operation == 'dispute',
        )
        .toList(growable: false);
    expect(writes, hasLength(1));
    expect(writes.single.module, 'rating');
    expect(writes.single.operation, 'dispute');
    expect(writes.single.payload, <String, Object?>{
      'postId': 'post-1',
      'tag': 'rust',
    });
  });

  testWidgets('a trusted warning blurs and reveals only its own attachment', (
    WidgetTester tester,
  ) async {
    final post = Post(
      id: 'post-media',
      author: Profile(pubkey: 'author-pubkey', nickname: 'author'),
      content: 'two attachments',
      timestamp: DateTime.utc(2026),
      media: <MediaAttachment>[_attachmentA, _attachmentB],
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(body: PostCard(post: post)),
      overrides: <Override>[
        mediaFlagsProvider(_hashA)
            .overrideWith((_) async => _flags(trusted: true)),
        mediaFlagsProvider(_hashB)
            .overrideWith((_) async => MediaFlagsView.empty),
      ],
    );
    await tester.pumpAndSettle();

    expect(find.byType(ImageFiltered), findsOneWidget);
    expect(find.textContaining('Show attachment'), findsOneWidget);

    await tester.tap(find.textContaining('Show attachment'));
    await tester.pumpAndSettle();
    expect(find.byType(ImageFiltered), findsNothing);
  });

  testWidgets('an untrusted media warning has no render effect', (
    WidgetTester tester,
  ) async {
    final post = Post(
      id: 'post-untrusted-media',
      author: Profile(pubkey: 'author-pubkey', nickname: 'author'),
      content: 'one attachment',
      timestamp: DateTime.utc(2026),
      media: <MediaAttachment>[_attachmentA],
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(body: PostCard(post: post)),
      overrides: <Override>[
        mediaFlagsProvider(_hashA)
            .overrideWith((_) async => _flags(trusted: false)),
      ],
    );
    await tester.pumpAndSettle();

    expect(find.byType(ImageFiltered), findsNothing);
    expect(find.textContaining('Show attachment'), findsNothing);
  });

  testWidgets('a severe accusation fetches only on explicit ephemeral review', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    final post = Post(
      id: 'post-severe-media',
      author: Profile(pubkey: 'author-pubkey', nickname: 'author'),
      content: 'review the accusation',
      timestamp: DateTime.utc(2026),
      media: <MediaAttachment>[_attachmentA],
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(body: PostCard(post: post)),
      overrides: <Override>[
        mediaFlagsProvider(_hashA)
            .overrideWith((_) async => _flags(trusted: true, value: 'csam')),
      ],
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    expect(
      find.text('Review reported media without saving it'),
      findsOneWidget,
    );
    expect(
      requests.where(
        (request) => request.module == 'media' && request.operation == 'get',
      ),
      isEmpty,
      reason: 'the tile must not retrieve bytes before the reader asks',
    );

    await tester.tap(find.text('Review reported media without saving it'));
    await tester.pumpAndSettle();
    final fetch = requests.singleWhere(
      (request) => request.module == 'media' && request.operation == 'get',
    );
    expect(fetch.payload['ephemeral'], isTrue);
  });
}
