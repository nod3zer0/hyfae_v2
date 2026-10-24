import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../shared/providers/pinned_tags_provider.dart';
import 'interest_profile_provider.dart';

/// What the in-feed tuning prompt is asking (feed tailoring).
enum FeedTuningKind {
  /// "You keep visiting #X — add it to Home?" The affirmative answer
  /// PINS the tag: one editable subscription list, never a second
  /// parallel interest mechanism (the Subscription rule).
  subscribe,

  /// "Show less #Y?" The affirmative answer decays the interest
  /// weight — ordering only, never visibility (the filter-not-gate
  /// rule; the tag-block verdict is the only mechanism that removes,
  /// and it lives in the backend store).
  less,
}

/// One tuning prompt the feed may render inline.
class FeedTuningPrompt {
  const FeedTuningPrompt({required this.kind, required this.tag});

  final FeedTuningKind kind;
  final String tag;

  String get memoryKey => '${kind.name}:$tag';
}

/// The persisted signals behind the prompts: per-tag visit counts,
/// per-tag low-quality-rating counts, and the set of prompts already
/// answered (tag+kind never repeats).
class FeedTuningData {
  const FeedTuningData({
    this.visits = const <String, int>{},
    this.lowRated = const <String, int>{},
    this.answered = const <String>{},
  });

  final Map<String, int> visits;
  final Map<String, int> lowRated;
  final Set<String> answered;
}

/// The in-feed tuning prompts' bookkeeping (feed tailoring). Device-
/// local like every preference here; the prompts are QUESTIONS, never
/// silent adjustments — every effect an answer has is visible in the
/// answer's own buttons ("Add to Home" pins, "Show less" sinks
/// ordering) and the one-list rule holds: subscribing pins.
final feedTuningProvider =
    NotifierProvider<FeedTuningController, FeedTuningData>(
      FeedTuningController.new,
    );

class FeedTuningController extends Notifier<FeedTuningData> {
  static const String _storageKey = 'feed_tuning_data';
  static const String _lastShownKey = 'feed_tuning_last_shown';

  /// Visits before the subscribe prompt may fire ("you keep coming
  /// back here" must be true).
  static const int subscribeVisits = 3;

  /// Low ratings before the less prompt may fire (one bad post is a
  /// post, two is a pattern).
  static const int lessLowRatings = 2;

  /// How long after one rendered prompt the next may render: the
  /// prompts are occasional by design — a feed that interrogates its
  /// reader every page is a nag, not a tuning surface.
  static const Duration promptCooldown = Duration(hours: 24);

  int _mutations = 0;

  /// When a prompt last rendered. Deliberately NOT provider state: a
  /// state write here would fire the feed rebuild that consumes the
  /// prompt, making it vanish the moment it appears. A plain field
  /// the screen's build reads (and marks, once, per prompt) keeps the
  /// render loop flat.
  DateTime? _lastShownAt;

  @visibleForTesting
  Future<void>? pendingLoad;

  @override
  FeedTuningData build() {
    pendingLoad = _load();
    return const FeedTuningData();
  }

  Future<void> _load() async {
    final int mutationsAtStart = _mutations;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      if (mutationsAtStart != _mutations) return;
      _lastShownAt = _readLastShown(prefs);
      final String? raw = prefs.getString(_storageKey);
      if (raw == null || raw.isEmpty) return;
      final Map<String, Object?> decoded = (jsonDecode(raw) as Map)
          .cast<String, Object?>();
      state = FeedTuningData(
        visits: _intMap(decoded['visits']),
        lowRated: _intMap(decoded['lowRated']),
        answered:
            (decoded['answered'] as List?)
                ?.map((dynamic e) => e.toString())
                .toSet() ??
            const <String>{},
      );
    } on Exception catch (e) {
      debugPrint('feed-tuning load failed: $e');
    }
  }

  static DateTime? _readLastShown(SharedPreferences prefs) {
    final int? ms = prefs.getInt(_lastShownKey);
    if (ms == null) return null;
    return DateTime.fromMillisecondsSinceEpoch(ms);
  }

  static Map<String, int> _intMap(Object? raw) {
    if (raw is! Map) return const <String, int>{};
    final Map<String, int> out = <String, int>{};
    raw.forEach((dynamic tag, dynamic n) {
      final int? count = (n as num?)?.toInt();
      if (count != null && count > 0) {
        out[tag.toString()] = count;
      }
    });
    return out;
  }

  Future<void> _persist() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(
        _storageKey,
        jsonEncode(<String, Object?>{
          'visits': state.visits,
          'lowRated': state.lowRated,
          'answered': state.answered.toList(),
        }),
      );
    } on Exception catch (e) {
      debugPrint('feed-tuning persist failed: $e');
    }
  }

  /// Records a tag-slice visit (the same funnel the interest profile
  /// bumps through — the screen calls both).
  void notedVisit(String tag) {
    if (tag.isEmpty) return;
    _mutations++;
    final Map<String, int> visits = Map<String, int>.of(state.visits);
    visits[tag] = (visits[tag] ?? 0) + 1;
    state = FeedTuningData(
      visits: visits,
      lowRated: state.lowRated,
      answered: state.answered,
    );
    unawaited(_persist());
  }

  /// Records a low-quality rating on a post carrying these tags: the
  /// "less of this?" candidate signal.
  void notedLowRated(List<String> tags) {
    final List<String> clean = tags
        .where((String t) => t.isNotEmpty)
        .toList(growable: false);
    if (clean.isEmpty) return;
    _mutations++;
    final Map<String, int> lowRated = Map<String, int>.of(state.lowRated);
    for (final String tag in clean) {
      lowRated[tag] = (lowRated[tag] ?? 0) + 1;
    }
    state = FeedTuningData(
      visits: state.visits,
      lowRated: lowRated,
      answered: state.answered,
    );
    unawaited(_persist());
  }

  /// The prompt the feed may render right now, or null. Deterministic
  /// (visit-count order, then tag name) so the same data always
  /// yields the same prompt — a feed that reshuffles its nagging on
  /// every rebuild reads as broken, not helpful. [subscribed] is the
  /// union of pins and aggregate members — Home's own fetch set.
  FeedTuningPrompt? maybePrompt(Set<String> subscribed) {
    if (_lastShownAt != null &&
        DateTime.now().difference(_lastShownAt!) < promptCooldown) {
      return null;
    }
    // The subscribe suggestion: most-visited tag the user has NOT
    // subscribed to.
    final List<MapEntry<String, int>> candidates =
        state.visits.entries
            .where(
              (MapEntry<String, int> e) =>
                  !subscribed.contains(e.key) && e.value >= subscribeVisits,
            )
            .toList()
          ..sort((a, b) {
            final int byCount = b.value.compareTo(a.value);
            if (byCount != 0) return byCount;
            return a.key.compareTo(b.key);
          });
    for (final MapEntry<String, int> candidate in candidates) {
      final FeedTuningPrompt prompt = FeedTuningPrompt(
        kind: FeedTuningKind.subscribe,
        tag: candidate.key,
      );
      if (!state.answered.contains(prompt.memoryKey)) {
        return prompt;
      }
    }

    // The less suggestion: most-low-rated tag.
    final List<MapEntry<String, int>> low =
        state.lowRated.entries
            .where((MapEntry<String, int> e) => e.value >= lessLowRatings)
            .toList()
          ..sort((a, b) {
            final int byCount = b.value.compareTo(a.value);
            if (byCount != 0) return byCount;
            return a.key.compareTo(b.key);
          });
    for (final MapEntry<String, int> candidate in low) {
      final FeedTuningPrompt prompt = FeedTuningPrompt(
        kind: FeedTuningKind.less,
        tag: candidate.key,
      );
      if (!state.answered.contains(prompt.memoryKey)) {
        return prompt;
      }
    }
    return null;
  }

  /// Records that a prompt rendered, starting the cooldown. Called by
  /// the screen once per rendered prompt — never from a build that
  /// would then consume its own effect (see [_lastShownAt]). Persisted
  /// best-effort; a missed write only risks an early repeat.
  void markShown() {
    _lastShownAt = DateTime.now();
    unawaited(
      SharedPreferences.getInstance().then(
        (SharedPreferences prefs) =>
            prefs.setInt(_lastShownKey, _lastShownAt!.millisecondsSinceEpoch),
      ),
    );
  }

  /// Answers a prompt. The affirmative actions do the real work (pin
  /// for subscribe — the one-list rule; weight decay for less —
  /// ordering only); either answer records the tag+kind so it never
  /// repeats.
  Future<void> answer(FeedTuningPrompt prompt, bool positive) async {
    if (positive) {
      switch (prompt.kind) {
        case FeedTuningKind.subscribe:
          await ref.read(pinnedTagsProvider.notifier).pinTag(prompt.tag);
        case FeedTuningKind.less:
          ref.read(interestProfileProvider.notifier).answeredLess(prompt.tag);
      }
    }
    _mutations++;
    state = FeedTuningData(
      visits: state.visits,
      lowRated: state.lowRated,
      answered: <String>{...state.answered, prompt.memoryKey},
    );
    await _persist();
  }
}
