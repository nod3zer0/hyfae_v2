// Notice-subscription surfaces (notification-forwarding ticket 09): the
// provider over the retention.subscription ops, the pin flow's composed
// relay-fetch plan, the subscription home's plan chips and watched-thread
// rows, and the thread screen's one watch state. The mock engine upholds
// the backend's subscription semantics, so the assertions exercise the
// contract (subject vocabulary, # normalization, upsert/remove) and not a
// canned payload.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/tag_subscriptions_sheet.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/notice_subscriptions_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

Map<String, Object?> _notice(String kind, String value) =>
    <String, Object?>{'kind': kind, 'value': value};

Map<String, Object?> _tagCount(String tag, int count) => <String, Object?>{
  'tag': tag,
  'count': count,
};

Map<String, Object?> _note(String id, String content) => <String, Object?>{
  'ID': id,
  'Content': content,
  'Kind': 1,
  'Timestamp': '2026-01-01T00:00:00Z',
  'Tags': <Object>[],
  'Author': <String, Object?>{
    'Node': <String, Object?>{
      'Pubkey':
          'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708',
      'Name': 'author name',
    },
  },
};

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  ProviderContainer newContainer(MockHyfaeEngine engine) => ProviderContainer(
    overrides: <Override>[engineProvider.overrideWithValue(engine)],
  );

  group('NoticeSubscriptionsController', () {
    test('subscription.list rows parse into the typed state', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology'),
          _notice('thread', 'root-1'),
          _notice('person-notice', 'alice'),
        ],
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      final List<NoticeSubscriptionRow> rows = await container.read(
        noticeSubscriptionsProvider.future,
      );
      expect(rows.map((NoticeSubscriptionRow r) => r.scope), <String>[
        'exact-tag-notice:mycology',
        'thread:root-1',
        'person-notice:alice',
      ]);
    });

    test('setPlan sends the op, normalizes #, and takes the answer', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine();
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .setPlan(subject: noticeSubjectTag, value: '#myco');
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'myco'),
      ]);
      expect(
        container.read(noticeSubscriptionsProvider).value!.single.scope,
        'exact-tag-notice:myco',
      );
    });

    test('a failed setPlan leaves the ledger as the backend holds it', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'retention.subscription.set': <String, Object?>{'message': 'refused'},
        },
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .setPlan(subject: noticeSubjectTag, value: 'myco');
      expect(ok, isFalse);
      expect(engine.noticeSubscriptions, isEmpty);
      expect(container.read(noticeSubscriptionsProvider).value, isEmpty);
    });

    test('a setPlan that landed while its ladder burned reports true', () async {
      // The timeout-kill shape: the engine took the idempotent set and
      // the answer never arrived, so the ladder reports failure — but
      // the ledger's resync sees the row. The report is the backend's
      // truth (the old false would send callers into rollback for a
      // write that landed).
      final MockHyfaeEngine engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'retention.subscription.set': <String, Object?>{'message': 'burned'},
        },
        landThenFail: <String>{'retention.subscription.set'},
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .setPlan(subject: noticeSubjectTag, value: 'myco');
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'myco'),
      ]);
      expect(
        container
            .read(noticeSubscriptionsProvider)
            .value
            ?.map((NoticeSubscriptionRow row) => row.value),
        <String>['myco'],
      );
    });

    test('a remove that landed while its ladder burned reports true', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology'),
        ],
        failures: <String, Map<String, Object?>>{
          'retention.subscription.remove': <String, Object?>{
            'message': 'burned',
          },
        },
        landThenFail: <String>{'retention.subscription.remove'},
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .remove(subject: noticeSubjectTag, value: 'mycology');
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, isEmpty);
      expect(container.read(noticeSubscriptionsProvider).value, isEmpty);
    });

    test('remove sends the op and drops the row', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology'),
        ],
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .remove(subject: noticeSubjectTag, value: 'mycology');
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, isEmpty);
      expect(container.read(noticeSubscriptionsProvider).value, isEmpty);
    });

    test('ensureTagPlan preserves an existing subscription', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology'),
        ],
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      // Re-subscribing must not reset a plan the subscriber chose.
      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .ensureTagPlan('mycology');
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'mycology'),
      ]);
    });
  });

  group('the pin flow composes the resolved-content subscription', () {
    test('pinning creates the resolved-content subscription end-to-end', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine();
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(pinnedTagsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(pinnedTagsProvider.notifier)
          .pinTag('myco');
      expect(ok, isTrue);
      expect(engine.activeInterests, <String>['myco']);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'myco'),
      ]);
    });

    test('unpinning releases the subscription with the inventory', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        activeInterests: <String>['myco'],
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'myco'),
        ],
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(pinnedTagsProvider);
      // The pin state loads through two async reads; unpin must run
      // against the loaded list, not the empty build placeholder.
      final Completer<void> loaded = Completer<void>();
      container.listen<List<String>>(pinnedTagsProvider, (
        List<String>? previous,
        List<String> next,
      ) {
        if (next.isNotEmpty && !loaded.isCompleted) loaded.complete();
      }, fireImmediately: false);
      await loaded.future.timeout(const Duration(seconds: 2));

      final bool ok = await container
          .read(pinnedTagsProvider.notifier)
          .unpinTag('myco');
      expect(ok, isTrue);
      expect(engine.activeInterests, isEmpty);
      expect(engine.noticeSubscriptions, isEmpty);
    });

    test('a failed subscription rolls the whole subscribe back', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        failures: <String, Map<String, Object?>>{
          'retention.subscription.set': <String, Object?>{'message': 'refused'},
        },
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(pinnedTagsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(pinnedTagsProvider.notifier)
          .pinTag('myco');
      expect(ok, isFalse);
      // Neither leg may half-exist: the inventory row without the plan
      // would promise coverage the backend never took.
      expect(engine.activeInterests, isEmpty);
      expect(engine.noticeSubscriptions, isEmpty);
      expect(container.read(pinnedTagsProvider), isEmpty);
    });
  });

  group('TagSubscriptionsSheet (the subscription home, the tags merge)', () {
    Future<MockHyfaeEngine> pumpHome(
      WidgetTester tester, {
      required List<Map<String, Object?>> noticeSubscriptions,
      List<String> activeInterests = const <String>[],
      void Function(EngineRequest request)? onSend,
      Map<String, Map<String, Object?>>? responseOverrides,
      String locale = 'en',
    }) async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': locale,
      });
      final Map<String, Map<String, Object?>> responses =
          <String, Map<String, Object?>>{
            'post.tagCounts': <String, Object?>{
              'tags': <Object>[
                _tagCount('mycology', 30),
                _tagCount('fermentation', 12),
                _tagCount('identification', 4),
              ],
            },
            'post.tagNewest': <String, Object?>{'newest': <String, int>{}},
            'post.get': <String, Object?>{
              'post': <String, Object?>{
                'note': _note('root-1', 'First line of the thread\nmore text'),
              },
            },
            ...?responseOverrides,
          };
      final MockHyfaeEngine engine = await pumpLocalizedApp(
        tester,
        Scaffold(
          body: TagSubscriptionsSheet(
            onOpenTag: (_) {},
            onOpenAggregate: (_) {},
          ),
        ),
        responses: responses,
        onSend: onSend,
        appTheme: true,
        noticeSubscriptions: noticeSubscriptions,
      );
      return engine;
    }

    testWidgets('subscribed rows show resolved-content state', (
      tester,
    ) async {
      final List<EngineRequest> sent = <EngineRequest>[];
      await pumpHome(
        tester,
        activeInterests: <String>['mycology'],
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology'),
        ],
        onSend: sent.add,
      );
      await tester.pumpAndSettle();

      // The subscribed tag leads the Subscribed section (the per-row
      // "Subscribed" label went with the sections change; the header
      // names the state).
      expect(find.text('#mycology'), findsOneWidget);
      expect(find.text('Subscribed'), findsOneWidget);

      // There is no plan chip or toggle left to tap.
      expect(
        sent.where(
          (EngineRequest r) =>
              r.module == 'retention' && r.operation == 'subscription.set',
        ),
        isEmpty,
      );
    });

    testWidgets('a notice-only tag renders in the same inventory', (
      tester,
    ) async {
      await pumpHome(
        tester,
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'identification'),
        ],
      );
      await tester.pumpAndSettle();
      // The tag holds no posts the census knows, yet it leads the
      // subscribed section: it IS a subscription.
      // The per-row "Subscribed" label went with the sections change
      // (tags_screen.dart: the header names the state, the row keeps
      // only the differentiating line). The notice-only tag's state is
      // visible structurally: its row sits under the one Subscribed
      // header, before the rest section.
      expect(find.text('#identification'), findsOneWidget);
      expect(find.text('Subscribed'), findsOneWidget);
      final Finder identificationRow = find.ancestor(
        of: find.text('#identification'),
        matching: find.byType(ListTile),
      );
      expect(
        find.descendant(
          of: identificationRow,
          matching: find.text('4 held'),
        ),
        findsOneWidget,
      );
      // The row's settings menu is where the subscription releases:
      // the sheet's per-row furniture (unpin lives there; a notice-only
      // row's plan leg releases through its own entry).
      expect(
        find.descendant(
          of: identificationRow,
          matching: find.byIcon(Icons.more_vert),
        ),
        findsOneWidget,
      );
    });

    testWidgets('watched threads list with resolved and not-held labels', (
      tester,
    ) async {
      await pumpHome(
        tester,
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('thread-content', 'root-1'),
          _notice('thread-content', 'root-missing'),
        ],
      );
      await tester.pumpAndSettle();
      expect(find.text('Watched threads'), findsOneWidget);
      // The held root resolves to its first line; the missing one stays
      // honest instead of printing event-id hex.
      expect(find.text('First line of the thread'), findsOneWidget);
      expect(find.text('Thread root not held yet'), findsOneWidget);
    });

    testWidgets('plan copy renders in Czech under the cs locale', (
      tester,
    ) async {
      await pumpHome(
        tester,
        locale: 'cs',
        activeInterests: <String>['mycology'],
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology'),
        ],
      );
      await tester.pumpAndSettle();
      // The section header (tagsSubscribedSection), not the removed
      // per-row label.
      expect(find.text('Odebírané'), findsOneWidget);
      expect(find.text('Sledovaná vlákna'), findsNothing);
    });
  });

  group('the thread screen watches its thread', () {
    Future<List<EngineRequest>> pumpThread(
      WidgetTester tester, {
      List<Map<String, Object?>> noticeSubscriptions =
          const <Map<String, Object?>>[],
    }) async {
      final List<EngineRequest> sent = <EngineRequest>[];
      final Map<String, Map<String, Object?>> responses =
          <String, Map<String, Object?>>{
            'identity.whoami': <String, Object?>{
              'pubkey': 'signed-in',
              'npub': 'npub1signedin',
            },
            'post.get': <String, Object?>{
              'note': _note('root', 'The root post.'),
            },
            'comment.list': <String, Object?>{'comments': <Object>[]},
            'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
            'post.tombstone': <String, Object?>{'found': false},
          };
      SharedPreferences.setMockInitialValues(<String, Object>{});
      await pumpLocalizedApp(
        tester,
        const PostScreen(postId: 'root'),
        responses: responses,
        onSend: sent.add,
        appTheme: true,
        noticeSubscriptions: noticeSubscriptions,
      );
      await tester.pumpAndSettle();
      return sent;
    }

    testWidgets('watching sends the durable thread-content subject', (
      tester,
    ) async {
      final List<EngineRequest> sent = await pumpThread(tester);
      expect(find.text('Watch this thread'), findsOneWidget);

      await tester.tap(find.text('Watch this thread'));
      await tester.pumpAndSettle();
      final Iterable<EngineRequest> sets = sent.where(
        (EngineRequest r) => r.operation == 'subscription.set',
      );
      expect(sets, hasLength(1));
      expect(sets.single.payload['subject'], 'thread-content');
      expect(sets.single.payload['value'], 'root');
      expect(find.text('Watching this thread'), findsOneWidget);
    });

    testWidgets('the row releases the durable watch', (
      tester,
    ) async {
      final List<EngineRequest> sent = await pumpThread(
        tester,
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('thread-content', 'root'),
        ],
      );
      expect(find.text('Watching this thread'), findsOneWidget);

      // Tapping the row itself unwatches: the release op names the
      // durable subject, and the affordance returns to Watch.
      await tester.tap(find.text('Watching this thread'));
      await tester.pumpAndSettle();
      expect(
        sent.where((EngineRequest r) => r.operation == 'subscription.remove'),
        hasLength(1),
      );
      final EngineRequest removed = sent.lastWhere(
        (EngineRequest r) => r.operation == 'subscription.remove',
      );
      expect(removed.payload['subject'], 'thread-content');
      expect(removed.payload['value'], 'root');
      expect(find.text('Watch this thread'), findsOneWidget);
    });
  });
}
