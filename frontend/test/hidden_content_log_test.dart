import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/hidden_content_log_screen.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/modules/feed/widgets/hidden_feed_affordance.dart';
import 'package:frontend/shared/utils/npub.dart';
import 'package:frontend/shared/widgets/relative_timestamp.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

const String _bob =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const String _carol =
    'b4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _hiddenLog() => <String, Object?>{
  'mutedAuthors': <Object?>[
    <String, Object?>{
      'pubkey': _bob,
      'mutedAt': 1700000000,
      'undoAction': 'unmute',
    },
    <String, Object?>{
      'pubkey': _carol,
      'mutedAt': 1700000001,
      'undoAction': 'unmute',
    },
  ],
  'blockedTags': <Object?>[
    <String, Object?>{
      'tag': 'spam',
      'blockedAt': 1700000002,
      'tombstones': 2,
      'undoAction': 'unblockTag',
    },
  ],
  'applied': <Object?>[
    <String, Object?>{
      'postId': 'p-applied',
      'namespace': 'ugc',
      'value': 'cw-spilers',
      'flagCount': 2,
      'tally': 0.7,
      'disagreeCount': 0,
    },
  ],
  'suppressions': <Object?>[
    <String, Object?>{
      'postId': 'p-suppressed',
      'namespace': 'ugc',
      'value': 'cw-food',
      'suppressedAt': 1700000003,
      'undoAction': 'unsetLabelSuppression',
    },
  ],
};

Map<String, dynamic> _decodedPayload(EngineRequest request) {
  final Object payload = request.payload;
  return payload is String
      ? jsonDecode(payload) as Map<String, dynamic>
      : (payload as Map).cast<String, dynamic>();
}

Future<void> _settle(WidgetTester tester) async {
  for (int i = 0; i < 12; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{
    'app_locale_preference': 'en',
  });

  testWidgets(
    'the log renders complete verdicts and refreshes after existing undos',
    (WidgetTester tester) async {
      final Map<String, Object?> hiddenLog = _hiddenLog();
      final Map<String, Object?> mutes = <String, Object?>{
        'pubkeys': <Object?>[_bob, _carol],
      };
      final Map<String, Object?> tagCounts = <String, Object?>{
        'tags': <Object?>[],
        'blocked': <Object?>['spam'],
      };
      final List<EngineRequest> requests = <EngineRequest>[];

      await pumpLocalizedApp(
        tester,
        const HiddenContentLogScreen(),
        responses: <String, Map<String, Object?>>{
          'moderation.hiddenLog': hiddenLog,
          'moderation.mutes': mutes,
          'post.tagCounts': tagCounts,
        },
        onSend: (EngineRequest request) {
          requests.add(request);
          final String op = '${request.module}.${request.operation}';
          if (op == 'moderation.unmute') {
            final String pubkey = _decodedPayload(request)['pubkey'] as String;
            (hiddenLog['mutedAuthors']! as List<Object?>).removeWhere(
              (Object? row) => (row! as Map)['pubkey'] == pubkey,
            );
            (mutes['pubkeys']! as List<Object?>).remove(pubkey);
          } else if (op == 'post.unblockTag') {
            final String tag = _decodedPayload(request)['tag'] as String;
            (hiddenLog['blockedTags']! as List<Object?>).removeWhere(
              (Object? row) => (row! as Map)['tag'] == tag,
            );
            (tagCounts['blocked']! as List<Object?>).remove(tag);
          }
        },
      );
      await _settle(tester);

      // The applied verdicts LEAD (the owner's reorder): the cw row is
      // the first section after the intro, before Muted authors. With
      // the applied rows now carrying three actions each the log grew,
      // so the lower sections scroll into view before their asserts.
      final Finder scrollable = find.byType(Scrollable).first;
      expect(find.text('Hidden by flagged verdicts'), findsOneWidget);
      expect(find.textContaining('cw-spilers'), findsOneWidget);
      expect(find.text('Show anyway'), findsOneWidget);
      expect(find.text('Restore'), findsOneWidget);
      expect(find.text('Details'), findsOneWidget);

      // The applied rows' three actions each grew the log; the lower
      // sections scroll into view before their asserts.
      await tester.scrollUntilVisible(
        find.text('#spam'),
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await _settle(tester);
      expect(find.text('Muted authors'), findsOneWidget);
      expect(find.text('Blocked tags'), findsOneWidget);
      expect(find.text(shortPubkey(_bob)), findsOneWidget);
      expect(find.text(shortPubkey(_carol)), findsOneWidget);
      expect(find.text('#spam'), findsOneWidget);
      expect(
        find.text('2 post tombstones are kept out by your block.'),
        findsOneWidget,
      );

      await tester.tap(find.text('Unmute').first);
      await _settle(tester);
      final List<EngineRequest> unmutes = requests
          .where(
            (EngineRequest request) =>
                request.module == 'moderation' && request.operation == 'unmute',
          )
          .toList();
      expect(unmutes, hasLength(1));
      expect(_decodedPayload(unmutes.single), <String, dynamic>{
        'pubkey': _bob,
      });
      expect(find.text(shortPubkey(_bob)), findsNothing);
      expect(find.text(shortPubkey(_carol)), findsOneWidget);

      await tester.tap(find.text('Unblock'));
      await _settle(tester);
      final List<EngineRequest> unblocks = requests
          .where(
            (EngineRequest request) =>
                request.module == 'post' && request.operation == 'unblockTag',
          )
          .toList();
      expect(unblocks, hasLength(1));
      expect(_decodedPayload(unblocks.single), <String, dynamic>{
        'tag': 'spam',
      });
      expect(find.text('No tags are blocked.'), findsOneWidget);
      expect(
        requests.where(
          (EngineRequest request) =>
              request.module == 'moderation' &&
              request.operation == 'hiddenLog',
        ),
        hasLength(3),
        reason:
            'initial read plus one refresh for each successful existing undo',
      );
    },
  );

  testWidgets('a tag-feed hidden summary expands and opens its reversible log', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(390, 844));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const FeedScreen(initialTag: 'fungi'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'local',
          'nickname': 'me',
        },
        'follow.list': <String, Object?>{'pubkeys': <Object?>[]},
        'post.feed': <String, Object?>{
          'posts': <Object?>[],
          'hidden': <String, Object?>{
            'total': 4,
            'muted': 2,
            'tags': <Object?>[
              <String, Object?>{'tag': 'spam', 'count': 2},
            ],
          },
        },
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[],
          'blocked': <Object?>[],
        },
        'post.trendingTags': <String, Object?>{'tags': <Object?>[]},
        'wiki.trending': <String, Object?>{'articles': <Object?>[]},
        'moderation.hiddenLog': _hiddenLog(),
      },
    );
    await _settle(tester);
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -2000));
    await _settle(tester);

    expect(find.byType(HiddenFeedAffordance), findsOneWidget);
    expect(find.text('4 posts hidden'), findsOneWidget);
    await tester.tap(find.text('4 posts hidden'));
    await tester.pump();
    expect(find.text('Muted authors: 2 held posts'), findsOneWidget);
    expect(find.text('#spam: 2 post tombstones'), findsOneWidget);
    expect(
      find.text(
        'Local evidence only. Content rejected before storage cannot be counted as a held post.',
      ),
      findsOneWidget,
    );

    await tester.ensureVisible(find.text('Review hidden content'));
    await tester.pump();
    await tester.tap(find.text('Review hidden content'));
    await _settle(tester);
    expect(find.byType(HiddenContentLogScreen), findsOneWidget);
    expect(
      tester
          .widget<HiddenContentLogScreen>(find.byType(HiddenContentLogScreen))
          .initialSection,
      HiddenContentLogSection.mutedAuthors,
    );
  });

  testWidgets(
    'the blocked-tag tombstone keeps both fetch paths and deep-links the log',
    (WidgetTester tester) async {
      final List<EngineRequest> requests = <EngineRequest>[];
      // The thread screen is scrollable; give the test enough height that the
      // fetch affordance and composer are both reachable without scrolling.
      tester.view.physicalSize = const Size(800, 1600);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await pumpLocalizedApp(
        tester,
        const PostScreen(postId: 'missing-post'),
        responses: <String, Map<String, Object?>>{
          'comment.list': <String, Object?>{'comments': <Object?>[]},
          'rating.disputesFor': <String, Object?>{'disputes': <Object?>[]},
          'post.tombstone': <String, Object?>{
            'found': true,
            'stillBlocked': true,
            'tag': 'spam',
          },
          'post.tagCounts': <String, Object?>{
            'tags': <Object?>[],
            'blocked': <Object?>['spam'],
          },
          'moderation.hiddenLog': _hiddenLog(),
        },
        failures: <String, Map<String, Object?>>{
          'post.get': <String, Object?>{'message': 'not found'},
          // The auto-rescue's fetchById also fails (the note is not on any
          // reachable relay in this fixture): without a mapped failure the
          // mock answers 'ack' (found != true), the rescue "succeeds" into
          // a plain re-fetch, and the tombstone read never runs.
          'post.fetchById': <String, Object?>{'message': 'not found'},
        },
        onSend: requests.add,
      );
      await _settle(tester);

      expect(
        find.text('This post is under the blocked tag #spam'),
        findsOneWidget,
      );
      await tester.tap(find.text('Fetch it anyway'));
      await _settle(tester);
      // Two fetches by now: the auto-rescue's own attempt (post_screen's
      // dead-reference rescue fires fetchById before the tombstone read)
      // and this explicit tap. The tap added exactly one.
      expect(
        requests.where(
          (EngineRequest request) =>
              request.module == 'post' && request.operation == 'fetchById',
        ),
        hasLength(2),
      );

      await tester.ensureVisible(find.text('Review hidden content'));
      await tester.pump();
      await tester.tap(find.text('Review hidden content'));
      await _settle(tester);
      final HiddenContentLogScreen log = tester.widget<HiddenContentLogScreen>(
        find.byType(HiddenContentLogScreen),
      );
      expect(log.initialSection, HiddenContentLogSection.blockedTags);
      await tester.pageBack();
      await _settle(tester);

      await tester.tap(find.text('Unblock #spam and fetch'));
      await _settle(tester);
      final List<EngineRequest> unblocks = requests
          .where(
            (EngineRequest request) =>
                request.module == 'post' && request.operation == 'unblockTag',
          )
          .toList();
      expect(unblocks, hasLength(1));
      expect(_decodedPayload(unblocks.single), <String, dynamic>{
        'tag': 'spam',
      });
      // Three by now: the auto-rescue's attempt, the "Fetch it anyway"
      // tap, and the "Unblock #spam and fetch" leg (unblock first, then
      // one fetch of its own).
      expect(
        requests.where(
          (EngineRequest request) =>
              request.module == 'post' && request.operation == 'fetchById',
        ),
        hasLength(3),
      );
    },
  );

  testWidgets('the settings row opens the hidden-content log', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const SettingsScreen(),
      responses: <String, Map<String, Object?>>{
        'moderation.getEffects': <String, Object?>{'enabled': true},
        'identity.whoami': <String, Object?>{
          'pubkey': '',
          'nickname': 'tester',
        },
        'moderation.hiddenLog': <String, Object?>{
          'mutedAuthors': <Object?>[],
          'blockedTags': <Object?>[],
        },
      },
    );
    await _settle(tester);

    // The moderation page owns the door now (f1806a44: the settings
    // section shrank to one tile that opens the dedicated screen —
    // cw_blur_settings_test already follows the door); open it, then
    // scroll to the hidden-log row (the page is a lazy ListView, so
    // the row does not exist until it is scrolled into view).
    await tester.tap(find.text('Moderation'));
    await _settle(tester);
    await tester.scrollUntilVisible(
      find.text('Muted authors and blocked tags, with one-tap undo'),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await _settle(tester);
    await tester.tap(
      find.text('Muted authors and blocked tags, with one-tap undo'),
    );
    await _settle(tester);
    expect(find.byType(HiddenContentLogScreen), findsOneWidget);
    expect(find.text('No authors are muted.'), findsOneWidget);
    expect(find.text('No tags are blocked.'), findsOneWidget);
  });
}
