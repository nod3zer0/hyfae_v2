// Fact-checks ticket 09's community-note half: the NoteVerdict wire
// (ticket 06's wrapper — the note plus this viewer's tally and tier),
// the community.vote payload the detail sheet's verdict buttons send,
// and the tier chip + vote row the card renders from them.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/community/community_note_provider.dart';
import 'package:frontend/modules/community/widgets/community_note_card.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

final String _noteAuthor = 'd' * 64;

/// One community.list row, wrapped as community.NoteVerdict (ticket
/// 06): the note's own fields nested under "note", the viewer's tally
/// and tier beside it.
Map<String, Object?> _verdictJson({
  String tier = 'prominent',
  double tally = 1.5,
}) =>
    <String, Object?>{
      'note': <String, Object?>{
        'postId': 'post-1',
        'authorPubkey': _noteAuthor,
        'content': 'this claim misreads the study',
        'createdAt': 1770000000,
      },
      'tally': tally,
      'tier': tier,
    };

void main() {
  test('fromWire unwraps the NoteVerdict row: note fields nested, verdict beside',
      () {
    final CommunityNoteView note =
        CommunityNoteView.fromWire(_verdictJson());
    expect(note.postId, 'post-1');
    expect(note.authorPubkey, _noteAuthor);
    expect(note.content, 'this claim misreads the study');
    expect(note.tally, 1.5);
    expect(note.tier, 'prominent');
  });

  test('fromWire still accepts the bare note shape (tier empty)', () {
    // A list path that carries no verdict — the note rows render, no
    // tier chip does.
    final CommunityNoteView note = CommunityNoteView.fromWire(
      <String, Object?>{
        'postId': 'post-1',
        'authorPubkey': _noteAuthor,
        'content': 'this claim misreads the study',
        'createdAt': 1770000000,
      },
    );
    expect(note.tier, isEmpty);
    expect(note.tally, 0);
  });

  test('vote sends the kind:8823 note payload and refreshes', () async {
    EngineRequest? sent;
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'community.list': <String, Object?>{
          'notes': <Object?>[_verdictJson()],
        },
      },
      onSend: (EngineRequest request) {
        if (request.operation == 'vote') sent = request;
      },
    );
    final ProviderContainer container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);

    final loaded = Completer<void>();
    container.listen<CommunityNotesState>(communityNotesProvider('post-1'),
        (CommunityNotesState? prev, CommunityNotesState next) {
      if (!loaded.isCompleted && !next.loading) loaded.complete();
    });
    container.read(communityNotesProvider('post-1'));
    await loaded.future.timeout(const Duration(seconds: 2));

    final CommunityNoteView note =
        container.read(communityNotesProvider('post-1')).notes.single;
    await container
        .read(communityNotesProvider('post-1').notifier)
        .vote(note, false);

    expect(sent, isNotNull, reason: 'community.vote was never sent');
    expect(sent!.module, BackendEndpoints.communityModule);
    expect(sent!.payload['postId'], 'post-1');
    expect(sent!.payload['target'], 'note');
    expect(sent!.payload['checkAuthor'], _noteAuthor);
    expect(sent!.payload['agree'], isFalse);
  });

  testWidgets('the card renders the tier and the sheet records a vote',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(children: <Widget>[
          const CommunityNoteCard(
            postId: 'post-1',
            postContent: 'a checked post',
            postAuthorNickname: 'nick',
          ),
        ]),
      ),
      responses: <String, Map<String, Object?>>{
        'community.list': <String, Object?>{
          'notes': <Object?>[_verdictJson(tier: 'prominent')],
        },
      },
    );
    await tester.pumpAndSettle();

    // The note row carries this viewer's tier chip.
    expect(find.text('well supported'), findsOneWidget);

    // Tapping the row opens the detail sheet with the vote question.
    await tester.tap(find.text('this claim misreads the study'));
    await tester.pumpAndSettle();
    expect(find.text('Is this a valid check of this post?'), findsOneWidget);

    // The verdict: recorded state replaces the buttons.
    await tester.tap(find.text('Valid'));
    await tester.pumpAndSettle();
    expect(
        find.text('Your verdict was recorded — valid check'), findsOneWidget);
    expect(find.text('Invalid'), findsNothing);
  });
}
