// The dispute resolve path (ADR 0039): the post's author judges a
// pending tag-dispute claim — the resolve buttons render only for the
// author on pending rows, and the send posts rating.resolveDispute with
// the claimed identity.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/twitter_post_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _note(String id, String? parentId) =>
    <String, Object?>{
      'ID': id,
      'Content': 'The root post about mycology.',
      'Kind': parentId == null ? 1 : 1111,
      'Timestamp': '2026-01-01T00:00:00Z',
      'Tags': <Object>[],
      if (parentId != null)
        'ReplyTo': <String, Object?>{'ID': parentId, 'Root': parentId},
      'Author': <String, Object?>{
        'Node': <String, Object?>{
          'Pubkey': _authorPubkey,
          'Name': 'post author',
        },
      },
    };

void main() {
  setUp(() => WidgetController.hitTestWarningShouldBeFatal = true);
  tearDown(() => WidgetController.hitTestWarningShouldBeFatal = false);

  testWidgets('resolve buttons render for the post author on pending rows', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const TwitterPostScreen(postId: 'root'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': _authorPubkey,
          'npub': 'npub1author',
        },
        'post.get': <String, Object?>{'note': _note('root', null)},
        'comment.list': <String, Object?>{
          'comments': <Object>[_note('reply-1', 'root')],
        },
        'post.tombstone': <String, Object?>{'found': false},
        'rating.disputesFor': <String, Object?>{
          'disputes': <Object>[
            <String, Object?>{
              'postId': 'root',
              'tag': 'mycology',
              'disputerPubkey': 'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
              'status': 'pending',
            },
          ],
        },
        'rating.resolveDispute': <String, Object?>{'success': true},
      },
      onSend: sent.add,
    );
    await tester.pumpAndSettle();

    expect(find.byType(TextFormField), findsNothing);
    // The dispute tag chip must render (the repair row exists).
    expect(find.text('#mycology'), findsOneWidget);
    expect(find.text('Valid repair'), findsOneWidget);
    expect(find.text('Wrong repair'), findsOneWidget);

    // Tap "Wrong repair" (the ADR-0039 penalty path). The repair rows
    // sit inside the thread's scroll view; ensure the button is on screen.
    await tester.ensureVisible(find.text('Wrong repair'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Wrong repair'));
    await tester.pumpAndSettle();

    final resolveReq = sent.firstWhere(
      (EngineRequest r) =>
          r.module == 'rating' && r.operation == 'resolveDispute',
    );
    final payload = resolveReq.payload as Map<String, Object?>;
    expect(payload['postId'], 'root');
    expect(payload['tag'], 'mycology');
    expect(
      payload['disputerPubkey'],
      'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
    );
    expect(payload['valid'], isFalse);
  });

  testWidgets('resolve buttons do not render for a non-author viewer', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const TwitterPostScreen(postId: 'root'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
          'npub': 'npub1notauthor',
        },
        'post.get': <String, Object?>{'note': _note('root', null)},
        'comment.list': <String, Object?>{
          'comments': <Object>[_note('reply-1', 'root')],
        },
        'post.tombstone': <String, Object?>{'found': false},
        'rating.disputesFor': <String, Object?>{
          'disputes': <Object>[
            <String, Object?>{
              'postId': 'root',
              'tag': 'mycology',
              'disputerPubkey': 'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
              'status': 'pending',
            },
          ],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('Valid repair'), findsNothing);
    expect(find.text('Wrong repair'), findsNothing);
  });
}
