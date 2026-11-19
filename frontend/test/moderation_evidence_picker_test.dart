import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/widgets/moderation_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

/// The evidence picker's flow (pins-and-saves ticket 03): the person
/// path's required reason blocks an empty submit, the picker lists the
/// author's held posts and comments, and submitting fans out one post
/// flag per selected item beside the person flag - each with the same
/// value and reason prose - then pins every selected item.
void main() {
  const String authorPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Map<String, Map<String, Object?>> baseResponses() {
    return <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      'follow.list': <String, Object?>{'success': true, 'pubkeys': <String>[]},
      'moderation.mutes': <String, Object?>{
        'success': true,
        'pubkeys': <String>[],
      },
      'moderation.personFlags': <String, Object?>{
        'success': true,
        'trusted': <Object>[],
        'untrusted': <Object>[],
      },
      'post.personContent': <String, Object?>{
        'success': true,
        'posts': <Object>[
          <String, Object?>{
            'ID': 'held1',
            'Content': 'first held post',
            'Kind': 1,
          },
        ],
        'comments': <Object>[
          <String, Object?>{
            'ID': 'held2',
            'Content': 'a held comment',
            'Kind': 1111,
          },
        ],
      },
    };
  }

  Future<Set<EngineRequest>> pumpSheet(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    final Set<EngineRequest> sent = <EngineRequest>{};
    await pumpLocalizedApp(
      tester,
      // The sheet is a bottom-sheet body: bare, it has no Material
      // ancestor for its ListTiles and chips - provide one.
      Scaffold(
        body: Material(
          child: ModerationSheet(
            subjectPubkey: authorPubkey,
            authorNickname: 'author',
          ),
        ),
      ),
      responses: responses,
      onSend: sent.add,
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));
    return sent;
  }

  testWidgets('the person path requires a reason before submit', (
    WidgetTester tester,
  ) async {
    final Set<EngineRequest> sent = await pumpSheet(
      tester,
      responses: baseResponses(),
    );

    // Pick a reason value, then submit with the reason field empty:
    // the required-reason rule blocks the submission with the
    // validation snack - no wire request leaves.
    await tester.tap(find.text('Spam'));
    await tester.pumpAndSettle(const Duration(milliseconds: 300));
    await tester.tap(find.text('Submit report'));
    await tester.pumpAndSettle(const Duration(seconds: 1));
    expect(
      sent.where((EngineRequest r) => r.operation == 'flagPerson'),
      isEmpty,
      reason: 'an empty reason blocks the person-path submit',
    );
  });

  testWidgets(
    'submitting with evidence fans out flags and pins per selected item',
    (WidgetTester tester) async {
      final Set<EngineRequest> sent = await pumpSheet(
        tester,
        responses: baseResponses(),
      );

      await tester.tap(find.text('Spam'));
      await tester.pumpAndSettle(const Duration(milliseconds: 300));

      // Open the picker and select both held rows.
      await tester.tap(find.text('Select what it concerns'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('first held post'), findsOneWidget);
      expect(find.textContaining('a held comment'), findsOneWidget);
      await tester.tap(find.text('first held post'));
      await tester.tap(find.textContaining('a held comment'));
      await tester.pumpAndSettle(const Duration(milliseconds: 300));
      await tester.tap(find.text('Select (2)'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      // The reason, then submit. The sheet holds two text fields: the
      // custom value input, then the reason (wired to
      // _reasonController) — the last one.
      await tester.enterText(
        find.byType(TextField).last,
        'the prose that says why',
      );
      await tester.tap(find.text('Submit report'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      final flagPerson = sent
          .where((EngineRequest r) => r.operation == 'flagPerson')
          .toList();
      expect(flagPerson, hasLength(1));
      expect(flagPerson.single.payload['pubkey'], authorPubkey);
      expect(flagPerson.single.payload['reason'], 'the prose that says why');

      // One post flag per selected item, same value and reason.
      final postFlags = sent
          .where(
            (EngineRequest r) =>
                r.module == 'moderation' && r.operation == 'flag',
          )
          .toList();
      expect(postFlags, hasLength(2));
      expect(
        postFlags.map((EngineRequest r) => r.payload['postId']).toSet(),
        <String>{'held1', 'held2'},
      );
      for (final EngineRequest r in postFlags) {
        expect(r.payload['value'], 'spam');
        expect(r.payload['reason'], 'the prose that says why');
      }

      // Every selected item is pinned as evidence for this flag value.
      final pins = sent
          .where(
            (EngineRequest r) => r.module == 'post' && r.operation == 'pinNote',
          )
          .toList();
      expect(pins, hasLength(2));
      expect(
        pins.map((EngineRequest r) => r.payload['noteId']).toSet(),
        <String>{'held1', 'held2'},
      );
      for (final EngineRequest r in pins) {
        expect(r.payload['scope'], 'evidence');
        expect(r.payload['value'], 'spam');
      }
    },
  );
}
