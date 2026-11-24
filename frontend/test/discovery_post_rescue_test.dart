import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_post_screen.dart';

import 'localized_app_harness.dart';

Map<String, Object?> _note(String id, String? parentId) => <String, Object?>{
      'ID': id,
      'Content': 'The $id post.',
      'Kind': parentId == null ? 1 : 1111,
      'Timestamp': '2026-01-01T00:00:00Z',
      'Tags': <Object>[
        if (parentId != null) <String>['e', parentId, '', 'root'],
        if (parentId != null) <String>['e', parentId, '', 'reply'],
      ],
      if (parentId != null)
        'ReplyTo': <String, Object?>{'ID': parentId, 'Root': parentId},
      'Author': <String, Object?>{
        'Node': <String, Object?>{
          'Pubkey':
              'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708',
          'Name': 'author name',
        },
      },
    };

void main() {
  setUp(() => WidgetController.hitTestWarningShouldBeFatal = true);
  tearDown(() => WidgetController.hitTestWarningShouldBeFatal = false);

  // The discovery half (user report: commenting on a stranger's post
  // failed "look up post: not found"): a note the standing pump cached
  // is visible in the feed but not durably held, so post.get misses it.
  // The dead-reference rescue runs once — one fetchById stores the note
  // past the gate — and the ordinary load re-runs over the held thread.
  testWidgets('a pump-cached discovery post rescues itself on open', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(600, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final failures = <String, Map<String, Object?>>{
      'post.get': <String, Object?>{
        'message': 'post: look up post "disco-1": not found',
        'reason': 'not-found',
      },
    };
    final responses = <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'signed-in',
        'npub': 'npub1signedin',
      },
      'comment.list': <String, Object?>{
        'comments': <Object>[_note('reply-1', 'disco-1')],
      },
      'post.tombstone': <String, Object?>{'found': false},
      'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
    };
    final fetched = <String>[];
    final engine = await pumpLocalizedApp(
      tester,
      const TwitterPostScreen(postId: 'disco-1'),
      responses: responses,
      failures: failures,
      onSend: (request) {
        if (request.module == 'post' && request.operation == 'fetchById') {
          final payload = request.payload is String
              ? jsonDecode(request.payload as String)
                  as Map<String, dynamic>
              : (request.payload as Map).cast<String, dynamic>();
          fetched.add(payload['id']?.toString() ?? '');
          // The rescue's own answer: the note, stored by the engine — the
          // read failure goes away with it (the mock reads failures first).
          failures.remove('post.get');
          responses['post.get'] = <String, Object?>{
            'note': _note('disco-1', null),
          };
          responses['post.fetchById'] = <String, Object?>{
            'found': true,
            'kept': true,
            'note': _note('disco-1', null),
          };
        }
      },
    );
    await tester.pumpAndSettle();

    expect(fetched, <String>['disco-1'], reason: 'the rescue fires once');
    expect(find.textContaining('The disco-1 post.'), findsOneWidget);
    expect(find.textContaining('The reply-1 post.'), findsOneWidget);
  });

  // A failed rescue lands in the ordinary error state, not a loop: the
  // once-per-id guard is what keeps a genuinely dead reference from
  // hammering the network.
  testWidgets('a failed rescue lands in the error state, not a loop', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(600, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final failures = <String, Map<String, Object?>>{
      'post.get': <String, Object?>{
        'message': 'post: look up post "gone-1": not found',
        'reason': 'not-found',
      },
      'post.fetchById': <String, Object?>{
        'message': 'post: fetch by id: the network had nothing',
      },
    };
    var fetches = 0;
    final engine = await pumpLocalizedApp(
      tester,
      const TwitterPostScreen(postId: 'gone-1'),
      responses: const <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'signed-in',
          'npub': 'npub1signedin',
        },
        'post.tombstone': <String, Object?>{'found': false},
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      },
      failures: failures,
      onSend: (request) {
        if (request.module == 'post' && request.operation == 'fetchById') {
          fetches += 1;
        }
      },
    );
    await tester.pumpAndSettle();

    expect(fetches, 1, reason: 'the rescue never re-fires for the same id');
  });
}
