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
import 'package:frontend/modules/twitter/tags_screen.dart';
import 'package:frontend/modules/twitter/twitter_post_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/notice_subscriptions_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

Map<String, Object?> _notice(String kind, String value, bool notifyOnly) =>
    <String, Object?>{'kind': kind, 'value': value, 'notifyOnly': notifyOnly};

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
          _notice('exact-tag-notice', 'mycology', true),
          _notice('thread', 'root-1', false),
          _notice('person-notice', 'alice', true),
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
      expect(
        rows.where((NoticeSubscriptionRow r) => r.notifyOnly),
        hasLength(2),
      );
    });

    test('setPlan sends the op, normalizes #, and takes the answer', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine();
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .setPlan(subject: noticeSubjectTag, value: '#myco', notifyOnly: true);
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'myco', true),
      ]);
      expect(
        container.read(noticeSubscriptionsProvider).value!.single.scope,
        'exact-tag-notice:myco',
      );
      expect(
        container.read(noticeSubscriptionsProvider).value!.single.notifyOnly,
        isTrue,
      );
    });

    test('a failed setPlan reverts the optimistic row', () async {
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
          .setPlan(subject: noticeSubjectTag, value: 'myco', notifyOnly: true);
      expect(ok, isFalse);
      expect(engine.noticeSubscriptions, isEmpty);
      expect(container.read(noticeSubscriptionsProvider).value, isEmpty);
    });

    test('remove sends the op and drops the row', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology', false),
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

    test('ensureTagPlan preserves an existing notify-only plan', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology', true),
        ],
      );
      final ProviderContainer container = newContainer(engine);
      addTearDown(container.dispose);
      container.read(noticeSubscriptionsProvider);
      await Future<void>.delayed(Duration.zero);

      // Re-subscribing must not reset a plan the subscriber chose.
      final bool ok = await container
          .read(noticeSubscriptionsProvider.notifier)
          .ensureTagPlan('mycology', notifyOnly: false);
      expect(ok, isTrue);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'mycology', true),
      ]);
    });
  });

  group('the pin flow composes the relay-fetch plan', () {
    test('pinning creates the fetch-everything plan end-to-end', () async {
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
        _notice('exact-tag-notice', 'myco', false),
      ]);
    });

    test('unpinning releases the plan with the inventory', () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(
        activeInterests: <String>['myco'],
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'myco', true),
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

    test('a failed plan rolls the whole subscribe back', () async {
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

  group('TagsScreen', () {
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
        const TagsScreen(),
        responses: responses,
        onSend: onSend,
        appTheme: true,
        noticeSubscriptions: noticeSubscriptions,
      );
      return engine;
    }

    testWidgets('subscribed rows carry their relay-fetch plan chip', (
      tester,
    ) async {
      final List<EngineRequest> sent = <EngineRequest>[];
      final MockHyfaeEngine engine = await pumpHome(
        tester,
        activeInterests: <String>['mycology'],
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'mycology', true),
        ],
        onSend: sent.add,
      );
      await tester.pumpAndSettle();

      // The subscribed tag leads and shows its notify-only plan.
      expect(find.text('#mycology'), findsOneWidget);
      expect(find.text('Notify only'), findsOneWidget);
      expect(find.text('Fetch all'), findsNothing);

      // Tapping the chip toggles the plan end-to-end: the op names the
      // subject, the value, and the flipped state.
      await tester.tap(find.text('Notify only'));
      await tester.pumpAndSettle();
      expect(
        sent.where(
          (EngineRequest r) =>
              r.module == 'retention' && r.operation == 'subscription.set',
        ),
        hasLength(1),
      );
      final EngineRequest set = sent.lastWhere(
        (EngineRequest r) => r.operation == 'subscription.set',
      );
      expect(set.payload['subject'], 'tag');
      expect(set.payload['value'], 'mycology');
      expect(set.payload['notifyOnly'], isFalse);
      expect(engine.noticeSubscriptions, <Map<String, Object?>>[
        _notice('exact-tag-notice', 'mycology', false),
      ]);
      // The chip now reads the state the backend took, and the snackbar
      // says what the plan does - not just that something toggled.
      expect(find.text('Fetch all'), findsOneWidget);
      expect(
        find.text('Relay plan: new posts will be fetched as they arrive.'),
        findsOneWidget,
      );
    });

    testWidgets('a notice-only tag renders in the same inventory', (
      tester,
    ) async {
      await pumpHome(
        tester,
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('exact-tag-notice', 'identification', false),
        ],
      );
      await tester.pumpAndSettle();
      // The tag holds no posts the census knows, yet it leads the
      // subscribed section: it IS a subscription.
      expect(find.text('#identification'), findsOneWidget);
      expect(find.text('Fetch all'), findsOneWidget);
      // Its bookmark reads subscribed - a notice subscription IS a
      // subscription; tapping it releases the notice leg (the Home leg
      // never existed, and the snackbar says so rather than claiming a
      // Home removal).
      final Finder identificationRow = find.ancestor(
        of: find.text('#identification'),
        matching: find.byType(ListTile),
      );
      expect(
        find.descendant(
          of: identificationRow,
          matching: find.byIcon(Icons.bookmark),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(
          of: identificationRow,
          matching: find.byIcon(Icons.bookmark_border),
        ),
        findsNothing,
      );
    });

    testWidgets('watched threads list with resolved and not-held labels', (
      tester,
    ) async {
      await pumpHome(
        tester,
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('thread', 'root-1', true),
          _notice('thread', 'root-missing', false),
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
          _notice('exact-tag-notice', 'mycology', true),
        ],
      );
      await tester.pumpAndSettle();
      expect(find.text('Jen oznámení'), findsOneWidget);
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
        const TwitterPostScreen(postId: 'root'),
        responses: responses,
        onSend: sent.add,
        appTheme: true,
        noticeSubscriptions: noticeSubscriptions,
      );
      await tester.pumpAndSettle();
      return sent;
    }

    testWidgets('watching sends the thread subject with notify-only', (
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
      expect(sets.single.payload['subject'], 'thread');
      expect(sets.single.payload['value'], 'root');
      expect(sets.single.payload['notifyOnly'], isTrue);
      expect(find.text('Watching this thread'), findsOneWidget);
      expect(find.text('Notify only'), findsOneWidget);
      expect(
        find.text(
          'Watching: you will hear about new replies; '
          'content is fetched when you open them.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('the plan chip flips and the row releases the watch', (
      tester,
    ) async {
      final List<EngineRequest> sent = await pumpThread(
        tester,
        noticeSubscriptions: <Map<String, Object?>>[
          _notice('thread', 'root', true),
        ],
      );
      expect(find.text('Watching this thread'), findsOneWidget);

      await tester.tap(find.text('Notify only'));
      await tester.pumpAndSettle();
      final EngineRequest flip = sent.lastWhere(
        (EngineRequest r) => r.operation == 'subscription.set',
      );
      expect(flip.payload['notifyOnly'], isFalse);
      expect(find.text('Fetch all'), findsOneWidget);

      // Tapping the row itself (not the chip) unwatches: the release op
      // names the thread subject, and the affordance returns to Watch.
      await tester.tap(find.text('Watching this thread'));
      await tester.pumpAndSettle();
      expect(
        sent.where((EngineRequest r) => r.operation == 'subscription.remove'),
        hasLength(1),
      );
      final EngineRequest removed = sent.lastWhere(
        (EngineRequest r) => r.operation == 'subscription.remove',
      );
      expect(removed.payload['subject'], 'thread');
      expect(removed.payload['value'], 'root');
      expect(find.text('Watch this thread'), findsOneWidget);
    });
  });
}
