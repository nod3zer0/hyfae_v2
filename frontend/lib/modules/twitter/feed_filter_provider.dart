import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../shared/models/post.dart';

/// Feed filter state and saved presets (ui-rework ticket 05).
///
/// The dials are a **feed filter**, never a rating (map decision Q4):
/// they rank the fetched feed client-side. The backend's `post.feed`
/// takes only tag/authors and always returns recency order — there is no
/// sort parameter to talk to — but each post's wire shape carries
/// avgQuality/avgAgreement/numRaters/repostCount (post.go
/// attachEngagement), so ranking happens over those, on-device.
///
/// Axes (each 0..1, default 0.5 = neutral):
/// - quality: avgQuality of the post's ratings
/// - agreement: |avgAgreement| — consensus strength, not direction
/// - trust: the viewer's mean trust in the post's author (per-tag)
/// - recency: how fresh the post is
class FeedFilter {
  const FeedFilter({
    this.quality = 0.5,
    this.agreement = 0.5,
    this.trust = 0.5,
    this.recency = 0.5,
  });

  final double quality;
  final double agreement;
  final double trust;
  final double recency;

  static const FeedFilter neutral = FeedFilter(
    quality: 0.5,
    agreement: 0.5,
    trust: 0.5,
    recency: 0.5,
  );

  FeedFilter copyWith({
    double? quality,
    double? agreement,
    double? trust,
    double? recency,
  }) {
    return FeedFilter(
      quality: quality ?? this.quality,
      agreement: agreement ?? this.agreement,
      trust: trust ?? this.trust,
      recency: recency ?? this.recency,
    );
  }

  bool get isNeutral =>
      quality == 0.5 && agreement == 0.5 && trust == 0.5 && recency == 0.5;

  Map<String, Object?> toJson() => <String, Object?>{
        'quality': quality,
        'agreement': agreement,
        'trust': trust,
        'recency': recency,
      };

  factory FeedFilter.fromJson(Map<String, Object?> m) => FeedFilter(
        quality: (m['quality'] as num?)?.toDouble() ?? 0.5,
        agreement: (m['agreement'] as num?)?.toDouble() ?? 0.5,
        trust: (m['trust'] as num?)?.toDouble() ?? 0.5,
        recency: (m['recency'] as num?)?.toDouble() ?? 0.5,
      );

  /// Ranks posts for the current dial positions. Higher score = higher
  /// in the feed. Weights are the deviations from neutral (a dial at 0.5
  /// contributes nothing); a post with no ratings scores 0 on that axis
  /// rather than a fake 0.5.
  double score(Post post, DateTime now) {
    double s = 0;
    if (quality != 0.5) {
      s += (quality - 0.5) * _quality(post);
    }
    if (agreement != 0.5) {
      s += (agreement - 0.5) * _agreement(post);
    }
    if (trust != 0.5) {
      s += (trust - 0.5) * _trust(post);
    }
    if (recency != 0.5) {
      s += (recency - 0.5) * _recency(post, now);
    }
    return s;
  }

  // avgQuality is 0..1 (wotScore/5 on the frontend model); unrated is
  // null — score it as 0, not as a middling 0.5.
  double _quality(Post post) =>
      post.wotScore == null ? 0 : (post.wotScore! / 5.0);

  // Consensus strength, not direction: |avgAgreement|. Unrated (null)
  // scores 0 — no consensus exists to weight.
  double _agreement(Post post) =>
      post.avgAgreement == null ? 0 : post.avgAgreement!.abs();

  // Trust axis (trust-surfacing ticket 01): the viewer's trust in the
  // author, as the feed now carries it per tag — the mean of the
  // post's authorTrustPerTag values (each on the 0..1 wire scale).
  // Unrated authors score 0, not a middling 0.5, matching the other
  // axes' absence-over-zero stance.
  double _trust(Post post) {
    final Map<String, double> t = post.authorTrustPerTag;
    if (t.isEmpty) return 0;
    return t.values.fold<double>(0, (double a, double b) => a + b) /
        t.length;
  }

  // Recency as a 0..1 decay over a week: a post from "now" is 1, a
  // week-old post approaches 0.
  double _recency(Post post, DateTime now) {
    final Duration age = now.difference(post.timestamp);
    const Duration horizon = Duration(days: 7);
    if (age.isNegative) return 1;
    return (1 - age.inMilliseconds / horizon.inMilliseconds).clamp(0, 1);
  }
}

class FeedFilterState {
  const FeedFilterState({
    this.filter = FeedFilter.neutral,
    this.presets = const <String, FeedFilter>{},
  });

  final FeedFilter filter;
  final Map<String, FeedFilter> presets;

  FeedFilterState copyWith({
    FeedFilter? filter,
    Map<String, FeedFilter>? presets,
  }) {
    return FeedFilterState(
      filter: filter ?? this.filter,
      presets: presets ?? this.presets,
    );
  }
}

/// The active filter and saved presets, persisted in SharedPreferences
/// (same personal-preference stance as pinned tags: device-local, not
/// network state).
final feedFilterProvider =
    NotifierProvider<FeedFilterController, FeedFilterState>(
  FeedFilterController.new,
);

class FeedFilterController extends Notifier<FeedFilterState> {
  static const String _storageKey = 'feed_filter_presets';

  @override
  FeedFilterState build() {
    unawaited(_load());
    return const FeedFilterState();
  }

  Future<void> _load() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final String? raw = prefs.getString(_storageKey);
      if (raw == null || raw.isEmpty) return;
      final Map<String, dynamic> decoded =
          jsonDecode(raw) as Map<String, dynamic>;
      final Map<String, FeedFilter> presets = <String, FeedFilter>{};
      decoded.forEach((name, value) {
        if (value is Map) {
          presets[name] =
              FeedFilter.fromJson(value.cast<String, Object?>());
        }
      });
      // State is only written after the await (build calls this).
      state = state.copyWith(presets: presets);
    } on Exception catch (e) {
      debugPrint('feed-filter load failed: $e');
    }
  }

  Future<void> _persist() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    final Map<String, Object> encoded = <String, Object>{};
    state.presets.forEach((name, f) => encoded[name] = f.toJson());
    await prefs.setString(_storageKey, jsonEncode(encoded));
  }

  void setFilter(FeedFilter filter) {
    state = state.copyWith(filter: filter);
  }

  void reset() {
    state = state.copyWith(filter: FeedFilter.neutral);
  }

  /// Saves the current dial positions under [name], overwriting any
  /// preset of the same name.
  Future<void> savePreset(String name) async {
    final String trimmed = name.trim();
    if (trimmed.isEmpty) return;
    final Map<String, FeedFilter> previous = state.presets;
    state = state.copyWith(
        presets: <String, FeedFilter>{...state.presets, trimmed: state.filter});
    try {
      await _persist();
    } on Exception catch (e) {
      state = state.copyWith(presets: previous);
      debugPrint('feed-filter persist failed: $e');
    }
  }

  Future<void> deletePreset(String name) async {
    final Map<String, FeedFilter> previous = state.presets;
    final Map<String, FeedFilter> next = <String, FeedFilter>{...state.presets}
      ..remove(name);
    state = state.copyWith(presets: next);
    try {
      await _persist();
    } on Exception catch (e) {
      state = state.copyWith(presets: previous);
      debugPrint('feed-filter persist failed: $e');
    }
  }
}
