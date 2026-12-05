// Feed tailoring: the interest profile (device-local, ordering-only),
// the tuning prompts (questions, never silent adjustments), and the
// pure interleave that places activity cards and one prompt into the
// feed page. The guardrails these pin: pins ARE the one subscription
// list, "show less" decays a weight instead of hiding anything, and
// the synthetic cards interleave at a bounded cadence without ever
// masquerading as posts.
import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_interleave.dart';
import 'package:frontend/modules/feed/feed_tuning_provider.dart';
import 'package:frontend/modules/feed/interest_profile_provider.dart';
import 'package:frontend/modules/feed/trending_tags_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

Post _post(String id) {
  return Post(
    id: id,
    author: Profile(pubkey: 'pk$id', nickname: 'author$id'),
    content: 'content $id',
    timestamp: DateTime.now(),
  );
}

TrendingTagView _tag(String tag, int count) =>
    TrendingTagView(tag: tag, count: count);

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  group('interleaveFeedItems', () {
    test('activity cards land after every 6 posts, prompt after 3', () {
      final List<Post> posts = List<Post>.generate(12, (int i) => _post('p$i'));
      final List<FeedEntry> items = interleaveFeedItems(
        posts: posts,
        trending: <TrendingTagView>[_tag('alpha', 5), _tag('beta', 3)],
        subscribed: const <String>{},
        blocked: const <String>{},
        prompt: const FeedTuningPrompt(
          kind: FeedTuningKind.subscribe,
          tag: 'alpha',
        ),
      );

      // 12 posts + 2 activity rows (after posts 6 and 12) + 1 prompt.
      expect(items.length, 15);
      // The prompt is early (after the third post) so the question is
      // skimmable, never buried under the page.
      expect(items[3], isA<FeedTuningEntry>());
      // Cadence: after every 6 posts the next eligible row. The prompt
      // shifts the list indices, not the cadence — the first activity
      // row still follows the sixth POST, at list index 7.
      expect(items[7], isA<FeedActivityEntry>());
      expect((items[7] as FeedActivityEntry).active.tag, 'alpha');
      expect(items[14], isA<FeedActivityEntry>());
      expect((items[14] as FeedActivityEntry).active.tag, 'beta');
      // Everything else is a post, in order.
      final List<String> ids = items
          .whereType<FeedPostEntry>()
          .map((FeedPostEntry e) => e.post.id)
          .toList();
      expect(ids, List<String>.generate(12, (int i) => 'p$i'));
    });

    test('subscribed, blocked, and single-post tags never interleave', () {
      final List<FeedEntry> items = interleaveFeedItems(
        posts: List<Post>.generate(12, (int i) => _post('p$i')),
        trending: <TrendingTagView>[
          _tag('pinned', 9),
          _tag('blocked', 9),
          _tag('quiet', 1),
          _tag('eligible', 2),
        ],
        subscribed: const <String>{'pinned'},
        blocked: const <String>{'blocked'},
        prompt: null,
      );

      // Only "eligible" survives: a followed tag's card is noise, a
      // blocked one is unwanted by verdict, and one recent post is a
      // post, not a signal.
      final List<String> injected = items
          .whereType<FeedActivityEntry>()
          .map((FeedActivityEntry e) => e.active.tag)
          .toList();
      expect(injected, <String>['eligible']);
    });

    test('empty trending and no prompt render plain posts only', () {
      final List<FeedEntry> items = interleaveFeedItems(
        posts: <Post>[_post('a'), _post('b')],
        trending: const <TrendingTagView>[],
        subscribed: const <String>{},
        blocked: const <String>{},
      );
      expect(items.length, 2);
      expect(items.every((FeedEntry e) => e is FeedPostEntry), isTrue);
    });

    test('the hidden banner rides the cadence slot once per page', () {
      final List<Post> posts = <Post>[
        for (int i = 0; i < 8; i++) _post('p$i'),
      ];
      // No trending, no prompt — the ONLY extra row available is the
      // hidden banner.
      final List<FeedEntry> page = interleaveFeedItems(
        posts: posts,
        trending: const <TrendingTagView>[],
        subscribed: const <String>{},
        blocked: const <String>{},
        hiddenCount: 3,
      );
      final List<int> bannerSlots = <int>[];
      for (int i = 0; i < page.length; i++) {
        if (page[i] is FeedHiddenEntry) bannerSlots.add(i);
      }
      expect(bannerSlots, <int>[6],
          reason: 'the banner lands after the 6th post, once');
      expect(
        (bannerSlots.single >= 1 ? page[bannerSlots.first] : null)
            is FeedHiddenEntry,
        isTrue,
      );
    });

    test('zero hidden renders no banner (silence is the rule)', () {
      final List<Post> posts = <Post>[
        for (int i = 0; i < 8; i++) _post('p$i'),
      ];
      final List<FeedEntry> page = interleaveFeedItems(
        posts: posts,
        trending: const <TrendingTagView>[],
        subscribed: const <String>{},
        blocked: const <String>{},
      );
      expect(
        page.whereType<FeedHiddenEntry>(),
        isEmpty,
        reason: 'no hidden posts — no banner, ever',
      );
    });

    test('a tag card wins the cadence slot over the hidden banner', () {
      final List<Post> posts = <Post>[
        for (int i = 0; i < 8; i++) _post('p$i'),
      ];
      final List<FeedEntry> page = interleaveFeedItems(
        posts: posts,
        trending: <TrendingTagView>[
          const TrendingTagView(tag: 'mycology', count: 5),
        ],
        subscribed: const <String>{},
        blocked: const <String>{},
        hiddenCount: 3,
      );
      // The tag card takes the slot; the banner waits (silently — one
      // slot per page, no competition loser parked at the end).
      expect(page.whereType<FeedActivityEntry>(), isNotEmpty);
      expect(page.whereType<FeedHiddenEntry>(), isEmpty);
    });

    test('a short page still gets its one question at the end', () {
      final List<FeedEntry> items = interleaveFeedItems(
        posts: <Post>[_post('a')],
        trending: const <TrendingTagView>[],
        subscribed: const <String>{},
        blocked: const <String>{},
        prompt: const FeedTuningPrompt(kind: FeedTuningKind.less, tag: 'x'),
      );
      // Cold feeds ask too: the prompt rides a one-post page rather
      // than waiting for a page long enough to bury it in.
      expect(items.last, isA<FeedTuningEntry>());
    });
  });

  group('InterestProfileController', () {
    test('visits, ratings and pins build weights that persist', () async {
      // The mock engine rides along for pinTag's retention side fire.
      final first = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(MockHyfaeEngine())],
      );
      addTearDown(first.dispose);

      // Initialize so build() registers the pin listener.
      first.read(interestProfileProvider);
      await first.read(pinnedTagsProvider.notifier).pinTag('mycology');
      first.read(interestProfileProvider.notifier).notedVisit('fermentation');
      first.read(interestProfileProvider.notifier).notedRated(<String>[
        'fermentation',
      ]);

      // The explicit pin lands at its base weight (the listener sees
      // every pin path); a visit plus a rating accumulates their two
      // bumps on an unpinned tag.
      expect(
        first.read(interestProfileProvider)['mycology'],
        closeTo(0.6, 1e-9),
      );
      expect(
        first.read(interestProfileProvider)['fermentation'],
        closeTo(0.15, 1e-9),
      );

      // A relaunch re-reads SharedPreferences.
      final second = ProviderContainer();
      addTearDown(second.dispose);
      final loaded = Completer<void>();
      second.listen<Map<String, double>>(interestProfileProvider, (
        Map<String, double>? prev,
        Map<String, double> next,
      ) {
        if (next.isNotEmpty && !loaded.isCompleted) loaded.complete();
      });
      await loaded.future.timeout(const Duration(seconds: 2));
      expect(second.read(interestProfileProvider)['mycology'], 0.6);
    });

    test('answeredLess halves and drops to nothing below noise', () async {
      final container = ProviderContainer();
      addTearDown(container.dispose);
      container.read(interestProfileProvider);

      container.read(interestProfileProvider.notifier).notedVisit('tag');
      container.read(interestProfileProvider.notifier).answeredLess('tag');
      // 0.1 halved is below the 0.1 noise floor — decayed away entirely.
      expect(
        container.read(interestProfileProvider).containsKey('tag'),
        isFalse,
      );
    });

    test('markPickerDone persists and flips the done provider', () async {
      final first = ProviderContainer();
      addTearDown(first.dispose);
      expect(first.read(interestPickerDoneProvider), isFalse);

      await first.read(interestProfileProvider.notifier).markPickerDone();
      expect(first.read(interestPickerDoneProvider), isTrue);

      final second = ProviderContainer();
      addTearDown(second.dispose);
      final loaded = Completer<void>();
      second.listen<Map<String, double>>(interestProfileProvider, (
        Map<String, double>? prev,
        Map<String, double> next,
      ) {
        if (!loaded.isCompleted) loaded.complete();
      });
      await loaded.future.timeout(const Duration(seconds: 2));
      expect(second.read(interestPickerDoneProvider), isTrue);
    });
  });

  group('FeedTuningController', () {
    test('maybePrompt suggests the most-visited unsubscribed tag', () {
      final container = ProviderContainer();
      addTearDown(container.dispose);
      final FeedTuningController tuning = container.read(
        feedTuningProvider.notifier,
      );

      for (int i = 0; i < FeedTuningController.subscribeVisits; i++) {
        tuning.notedVisit('repeated');
      }
      tuning.notedVisit('once');

      final FeedTuningPrompt? prompt = tuning.maybePrompt(const <String>{
        'already-followed',
      });
      expect(prompt, isNotNull);
      expect(prompt!.kind, FeedTuningKind.subscribe);
      expect(prompt.tag, 'repeated');
      // Below the visit threshold and already-subscribed tags never
      // qualify — "you keep coming back here" must be true.
      expect(tuning.maybePrompt(const <String>{'repeated'}), isNull);
    });

    test('low-rated tags graduate to the less prompt', () {
      final container = ProviderContainer();
      addTearDown(container.dispose);
      final FeedTuningController tuning = container.read(
        feedTuningProvider.notifier,
      );

      tuning.notedLowRated(<String>['spamtag']);
      final FeedTuningPrompt? first = tuning.maybePrompt(const <String>{});
      // One bad post is a post, not a pattern.
      expect(first, isNull);

      tuning.notedLowRated(<String>['spamtag']);
      final FeedTuningPrompt? prompt = tuning.maybePrompt(const <String>{});
      expect(prompt, isNotNull);
      expect(prompt!.kind, FeedTuningKind.less);
      expect(prompt.tag, 'spamtag');
    });

    test(
      'answering acts through the real mechanisms and never repeats',
      () async {
        // pinTag triggers the retention run, which reads the engine —
        // a mock keeps that side effect from failing the test with an
        // unhandled provider error.
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(MockHyfaeEngine())],
        );
        addTearDown(container.dispose);
        container.read(interestProfileProvider);

        final FeedTuningController tuning = container.read(
          feedTuningProvider.notifier,
        );
        for (int i = 0; i < FeedTuningController.subscribeVisits; i++) {
          tuning.notedVisit('adoptme');
        }
        final FeedTuningPrompt prompt = FeedTuningPrompt(
          kind: FeedTuningKind.subscribe,
          tag: 'adoptme',
        );

        // The affirmative subscribe answer PINS — the one editable list,
        // never a second parallel interest mechanism.
        await tuning.answer(prompt, true);
        expect(container.read(pinnedTagsProvider), contains('adoptme'));

        // Either answer records the tag+kind so it never repeats.
        final FeedTuningPrompt? again = tuning.maybePrompt(const <String>{
          'anything-else',
        });
        expect(again?.memoryKey == prompt.memoryKey, isFalse);

        // The less answer decays the weight — ordering only, never
        // visibility.
        final FeedTuningPrompt less = FeedTuningPrompt(
          kind: FeedTuningKind.less,
          tag: 'decayme',
        );
        container.read(interestProfileProvider.notifier).notedVisit('decayme');
        final double before = container.read(
          interestProfileProvider,
        )['decayme']!;
        await tuning.answer(less, true);
        expect(
          container.read(interestProfileProvider)['decayme'] ?? 0,
          lessThan(before),
        );
      },
    );

    test('markShown starts the cooldown that gates the next prompt', () {
      final container = ProviderContainer();
      addTearDown(container.dispose);
      final FeedTuningController tuning = container.read(
        feedTuningProvider.notifier,
      );

      for (int i = 0; i < FeedTuningController.subscribeVisits; i++) {
        tuning.notedVisit('cooldown');
      }
      expect(tuning.maybePrompt(const <String>{}), isNotNull);

      // A rendered prompt silences the next one for the cooldown
      // window: occasional by design, a feed that interrogates its
      // reader every page is a nag.
      tuning.markShown();
      expect(tuning.maybePrompt(const <String>{}), isNull);
    });
  });
}
