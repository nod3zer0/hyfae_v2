import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/shared/utils/npub.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String PK =
    'c4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

// The standing options triad (owner direction: "vouch options block —
// vouch/exclude/block"): the profile's options row gains the verdict
// third beside the two roles. Block routes through the same
// person-scoped verdict sheet the post options use — the confirm
// dialog inside is the destructive-verdict guard — and unblock lives
// on the same row from the same provider the feeds watch.
void main() {
  testWidgets('options row renders vouch, exclude, and block actions', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ProfileScreen(authorPubkey: PK),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerPolicy.get': <String, Object?>{
          'excluded': <Object?>[],
        },
        'moderation.vouches.get': <String, Object?>{
          'pubkeys': <Object?>[],
        },
        'post.blockedAuthors': <String, Object?>{
          'pubkeys': <Object?>[],
        },
        'moderation.mutes': <String, Object?>{
          'pubkeys': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('Vouch'), findsOneWidget);
    expect(find.text('Exclude'), findsOneWidget);
    expect(find.text('Block'), findsOneWidget);
  });

  testWidgets('block opens the person-scoped verdict sheet with confirm', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ProfileScreen(authorPubkey: PK),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerPolicy.get': <String, Object?>{
          'excluded': <Object?>[],
        },
        'moderation.vouches.get': <String, Object?>{
          'pubkeys': <Object?>[],
        },
        'post.blockedAuthors': <String, Object?>{
          'pubkeys': <Object?>[],
        },
        'moderation.mutes': <String, Object?>{
          'pubkeys': <Object?>[],
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('Block'));
    await tester.pumpAndSettle();

    // The sheet opens with the person scope as its one row (an empty
    // postTags list keeps the tag scopes out — a profile block has no
    // post to hang topics off). The scope row names the author the way
    // the sheet labels it: the short npub form.
    expect(find.byType(ListTile), findsWidgets);
    expect(
      find.text('Block ${shortPubkey(PK)}'),
      findsOneWidget,
    );

    await tester.tap(find.byType(ListTile).last);
    await tester.pumpAndSettle();

    // The destructive-verdict confirm dialog is the guard.
    expect(find.text('Take this block?'), findsOneWidget);
  });

  testWidgets('unblock flows through the existing op without the sheet', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ProfileScreen(authorPubkey: PK),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerPolicy.get': <String, Object?>{
          'excluded': <Object?>[],
        },
        'moderation.vouches.get': <String, Object?>{
          'pubkeys': <Object?>[],
        },
        'post.blockedAuthors': <String, Object?>{
          'pubkeys': <Object?>[
            PK,
          ],
        },
        'moderation.mutes': <String, Object?>{
          'pubkeys': <Object?>[],
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    expect(find.text('Unblock'), findsOneWidget);
    await tester.tap(find.text('Unblock'));
    await tester.pumpAndSettle();

    final unblocks = requests
        .where(
          (EngineRequest r) =>
              r.module == 'post' && r.operation == 'unblockAuthor',
        )
        .toList();
    expect(unblocks, hasLength(1));
  });
}
