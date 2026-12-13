import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/modules/feed/feed_filter_provider.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const _mentionedPubkey =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';

void main() {
  test('root trust curation preserves each parent before its children', () {
    final ordered = orderThreadRepliesForTrust(<Post>[
      _orderedReplyForTest('high-trust parent', 'root'),
      _orderedReplyForTest('child of high-trust parent', 'high-trust parent'),
      _orderedReplyForTest('second high-trust parent', null),
      _orderedReplyForTest('low-trust parent', 'root'),
      _orderedReplyForTest('child of low-trust parent', 'low-trust parent'),
    ], 'root');
    // The backend's trust-descending root order is preserved; each child
    // stays behind its own parent, including a null-parent root comment.
    expect(ordered.map((post) => post.id).toList(), <String>[
      'high-trust parent',
      'child of high-trust parent',
      'second high-trust parent',
      'low-trust parent',
      'child of low-trust parent',
    ]);
  });

  setUp(() => WidgetController.hitTestWarningShouldBeFatal = true);
  tearDown(() => WidgetController.hitTestWarningShouldBeFatal = false);

  testWidgets(
    'the thread reuses the feed trust filter and shows hidden replies',
    (WidgetTester tester) async {
      await tester.binding.setSurfaceSize(const Size(600, 1000));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const PostScreen(postId: 'root'),
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'signed-in',
            'npub': 'npub1signedin',
          },
          'post.get': <String, Object?>{'note': _note('root', null)},
          'comment.list': <String, Object?>{
            'comments': <Object>[_note('visible-reply', 'root')],
            'hidden': 2,
          },
          'post.tombstone': <String, Object?>{'found': false},
          'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
        },
        onSend: (request) {
          if (request.module == 'comment' && request.operation == 'list') {
            requests.add(request);
          }
        },
      );
      await tester.pumpAndSettle();
      expect(requests.last.payload['sort'], 'recency');
      expect(
        find.text('2 replies are hidden by your moderation filters'),
        findsOneWidget,
      );

      final container = ProviderScope.containerOf(
        tester.element(find.byType(PostScreen)),
      );
      container
          .read(feedFilterProvider.notifier)
          .setFilter(const FeedFilter(trust: 0.9));
      await tester.pumpAndSettle();
      expect(requests.last.payload['sort'], 'trust');

      container
          .read(feedFilterProvider.notifier)
          .setFilter(const FeedFilter(trust: 0.1));
      await tester.pumpAndSettle();
      expect(requests.last.payload['sort'], 'trustAsc');

      container.read(feedFilterProvider.notifier).reset();
      await tester.pumpAndSettle();
      expect(requests.last.payload['sort'], 'recency');
      expect(find.byTooltip('Filter feed'), findsOneWidget);
    },
  );

  testWidgets('a thread keeps its held replies through ask, readiness and retry', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(600, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final responses = <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'signed-in',
        'npub': 'npub1signedin',
      },
      'post.get': <String, Object?>{'note': _note('root', null)},
      'comment.list': <String, Object?>{
        'comments': <Object>[_note('reply-1', 'root')],
      },
      'post.tombstone': <String, Object?>{'found': false},
      'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
    };
    final failures = <String, Map<String, Object?>>{};
    final asks = <EngineRequest>[];
    final engine = await pumpLocalizedApp(
      tester,
      const PostScreen(postId: 'root'),
      responses: responses,
      failures: failures,
      onSend: (request) {
        if (request.module == 'comment' && request.operation == 'list') {
          if (request.payload['askNetwork'] != true) return;
          final index = asks.length;
          asks.add(request);
          responses['comment.list'] = <String, Object?>{
            'comments': <Object>[_note('reply-1', 'root')],
            'pending': true,
            'askIssued': index != 2,
            'queryId': index == 2
                ? 'thread-query-2'
                : 'thread-query-${index + 1}',
          };
        }
      },
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Load newer replies', skipOffstage: false),
      findsOneWidget,
    );
    expect(find.text('A held reply.'), findsOneWidget);

    await tester.ensureVisible(
      find.text('Load newer replies', skipOffstage: false),
    );
    await tester.pump();
    await tester.tap(find.text('Load newer replies', skipOffstage: false));
    await tester.pumpAndSettle();
    await tester.tap(find.text('No'));
    await tester.pumpAndSettle();
    expect(asks, isEmpty);

    await tester.tap(find.text('Load newer replies', skipOffstage: false));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Yes'));
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(asks, hasLength(1));
    expect(asks.single.payload['rootId'], 'root');
    expect(find.text('Asking for newer replies'), findsOneWidget);
    expect(find.text('A held reply.'), findsOneWidget);

    final waitingButton = tester.widget<TextButton>(
      find.byKey(const ValueKey<String>('thread-load-more')),
    );
    expect(waitingButton.onPressed, isNull);

    // Exact-query stored-content evidence, not completion of the local call.
    engine.emit(
      const EngineEvent(
        type: 'notification',
        module: 'network',
        operation: 'content.requestReady',
        payload: <String, Object?>{
          'payload': <String, Object?>{
            'kind': 'replies',
            'target': 'root',
            'queryId': 'thread-query-1',
          },
        },
      ),
    );
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('New matching replies arrived'), findsOneWidget);
    expect(find.text('A held reply.'), findsOneWidget);

    await tester.ensureVisible(
      find.text('Load newer replies', skipOffstage: false),
    );
    await tester.pump();
    await tester.tap(find.text('Load newer replies', skipOffstage: false));
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(asks, hasLength(2));
    await tester.pump(const Duration(seconds: 30));
    await tester.pump();
    expect(
      find.text('Nothing new arrived from the network yet; try again later'),
      findsOneWidget,
    );
    expect(find.text('A held reply.'), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(asks, hasLength(3));
    expect(asks.last.payload['rootId'], 'root');
    expect(
      find.text(
        'The earlier network request is still running; no new request was sent',
      ),
      findsOneWidget,
    );
    expect(find.text('A held reply.'), findsOneWidget);

    // A settled UI timer must not restart for the reused query.
    await tester.pump(const Duration(seconds: 30));
    await tester.pump();
    expect(
      find.text(
        'The earlier network request is still running; no new request was sent',
      ),
      findsOneWidget,
    );

    // The backend has now cleared the old pending request, so this attempt
    // receives a fresh query and a new bounded display window.
    await tester.tap(find.text('Load newer replies', skipOffstage: false));
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(asks, hasLength(4));
    expect(find.text('Asking for newer replies'), findsOneWidget);
    await tester.pump(const Duration(seconds: 30));
    await tester.pump();
    expect(
      find.text('Nothing new arrived from the network yet; try again later'),
      findsOneWidget,
    );

    // A later command rejection cannot erase the already-held thread.
    responses['comment.list'] = <String, Object?>{};
    failures['comment.list'] = <String, Object?>{'error': 'forced failure'};
    await tester.tap(find.text('Try again'));
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(seconds: 1));
    }
    expect(
      asks,
      hasLength(5),
      reason: 'the fifth command reaches the forced failure',
    );
    expect(find.text('A held reply.'), findsOneWidget);
    expect(
      find.text('Network request could not be started. Try again.'),
      findsOneWidget,
    );
  });

  testWidgets('a starving context poll stands down and lets the error speak', (
    WidgetTester tester,
  ) async {
    // The poll's own surface needs the timer the default test binding
    // skips (debugArmContextPoll), and explicit pumps instead of a
    // settle: a periodic timer never settles. The starved read is the
    // root's own (post.get): its failure is what the error panel
    // renders — a failing comment.list under a loaded root renders
    // the root without its replies, no error panel at all.
    final List<EngineRequest> rootSends = <EngineRequest>[];
    final responses = <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{'pubkey': 'signed-in'},
      'comment.list': <String, Object?>{'comments': <Object>[]},
      'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      'post.tombstone': <String, Object?>{'found': false},
    };
    final failures = <String, Map<String, Object?>>{
      'post.get': <String, Object?>{'message': 'forced failure'},
    };
    await pumpLocalizedApp(
      tester,
      const PostScreen(postId: 'root', debugArmContextPoll: true),
      responses: responses,
      failures: failures,
      onSend: (EngineRequest request) {
        if (request.module == 'post' && request.operation == 'get') {
          rootSends.add(request);
        }
      },
    );
    await tester.binding.setSurfaceSize(const Size(600, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    // The initState pass (1) plus one poll pass per 3s tick while
    // nothing is in flight. The budget is 5 failures; the first pass
    // is the reader-visible initState one (not counted, not a poll
    // pass), so the poll adds passes 2..6 — after the 6th failure
    // (5 counted) the poll stands down.
    await tester.pump(const Duration(seconds: 2));
    expect(
      find.textContaining('forced failure'),
      findsOneWidget,
      reason: 'the failing read surfaces its sentence',
    );
    // 16s of starvation: ticks at 3s intervals, passes stack no more
    // than one per tick (in-flight guard), failures count up.
    for (var i = 0; i < 16; i++) {
      await tester.pump(const Duration(seconds: 1));
    }
    final int sendsAtStandstill = rootSends.length;
    expect(
      sendsAtStandstill,
      greaterThanOrEqualTo(3),
      reason: 'the poll re-read while the root read was failing',
    );
    expect(
      find.textContaining('forced failure'),
      findsOneWidget,
      reason: 'a poll pass must not wipe the previous error',
    );
    // Once the budget is spent the poll stands down: more time, no
    // more sends, the sentence still on screen with its Retry.
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(seconds: 1));
    }
    expect(
      rootSends.length,
      sendsAtStandstill,
      reason: 'the budgeted poll stopped re-asking',
    );
    expect(find.textContaining('forced failure'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);

    // The reader's Retry re-enters with a clean budget and a working
    // read: the thread renders.
    failures.remove('post.get');
    responses['post.get'] = <String, Object?>{'note': _note('root', null)};
    responses['comment.list'] = <String, Object?>{
      'comments': <Object>[_note('reply-1', 'root')],
    };
    await tester.tap(find.text('Retry'));
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 300));
    }
    expect(
      find.text('The root post.'),
      findsOneWidget,
      reason: 'the retried root read answers',
    );
    expect(find.text('A held reply.'), findsOneWidget);
  });

  testWidgets('a reply requires a compass and carries commenter verdicts', (
    WidgetTester tester,
  ) async {
    final Map<String, Object?> nested = _note('nested', 'disagrees');
    nested['Content'] = 'A nested reply.';
    nested['ReplyTo'] = <String, Object?>{'ID': 'disagrees', 'Root': 'root'};
    final replies = <Object>[
      _note('agrees', 'root'),
      _note('disagrees', 'root'),
      _note('neutral', 'root'),
      nested,
    ];
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const PostScreen(postId: 'root'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{'pubkey': 'signed-in'},
        'follow.list': <String, Object?>{
          'pubkeys': <String>[_mentionedPubkey],
        },
        'post.get': <String, Object?>{'note': _note('root', null)},
        'comment.list': <String, Object?>{
          'comments': replies,
          'agreements': <String, Object?>{
            'agrees': 0.8,
            'disagrees': -0.8,
            'neutral': 0.0,
            'nested': 0.5,
          },
          'agreementMeans': <String, Object?>{'root': 0.0, 'disagrees': 0.5},
        },
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
        'search.query': <String, Object?>{
          'people': <Object>[
            <String, Object?>{
              'pubkey': _mentionedPubkey,
              'name': 'Alice',
              'avatarUrl': '',
            },
          ],
          'posts': <Object>[],
          'tags': <Object>[],
          'articles': <Object>[],
        },
      },
      onSend: (request) {
        if (request.module == 'comment' && request.operation == 'create') {
          requests.add(request);
        }
      },
    );
    await tester.binding.setSurfaceSize(const Size(600, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await tester.pumpAndSettle();
    expect(find.text('agrees with parent'), findsNWidgets(2));
    expect(find.text('disagrees with parent'), findsOneWidget);
    expect(find.text('neutral about parent'), findsOneWidget);
    expect(find.text('mean reply agreement: 0.00'), findsOneWidget);
    expect(find.text('mean reply agreement: 0.50'), findsOneWidget);

    await tester.tap(find.byTooltip('Mention someone'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const ValueKey<String>('person-mention-search')),
      'Alice',
    );
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(ListTile, 'Alice'));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(Chip, 'Alice'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'A required evaluation.');
    await tester.pump();
    await tester.drag(find.byType(CompassGrid), const Offset(40, 0));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Reply'));
    await tester.pumpAndSettle();

    expect(requests, hasLength(1));
    expect(requests.single.payload['rootId'], 'root');
    expect(requests.single.payload['parentId'], 'root');
    expect(requests.single.payload['mentionPubkeys'], <String>[
      _mentionedPubkey,
    ]);
    expect(find.widgetWithText(Chip, 'Alice'), findsNothing);
    expect(requests.single.payload['agreement'], greaterThan(0.0));
    expect(requests.single.payload['quality'], isNotNull);
    expect(
      requests.where((request) => request.module == 'rating'),
      isEmpty,
      reason:
          'comment.create preserves the required rating before signing the comment',
    );
  });
}

Post _orderedReplyForTest(String id, String? parentId) => Post(
  id: id,
  author: const Profile(pubkey: 'author', nickname: 'author'),
  content: id,
  timestamp: DateTime.utc(2026),
  parentId: parentId,
);

Map<String, Object?> _note(String id, String? parentId) => <String, Object?>{
  'ID': id,
  'Content': id == 'root' ? 'The root post.' : 'A held reply.',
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
