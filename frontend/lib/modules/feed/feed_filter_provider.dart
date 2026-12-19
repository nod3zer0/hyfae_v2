import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Feed filter state and saved presets (ui-rework ticket 05; the
/// dials re-meant by main-functions ticket 04).
///
/// The dials are a **feed filter**, never a rating (map decision Q4).
/// Since ticket 04 they are composition params for the backend's
/// feed builder, not client-side sort weights: the tag feed provider
/// maps them onto post.feed's rank block (quality -> the soft floor
/// on avgQuality, agreement -> the agree/disagree split, trust ->
/// the benefit-of-the-doubt share for unrated in-graph authors,
/// recency -> the window size) and re-requests on every change —
/// live composition cannot be honored by resorting a fixed batch.
///
/// Axes (each 0..1, default 0.5 = neutral):
/// - quality: the soft floor the composed tag feed holds posts to
/// - agreement: the split between agreeing and disagreeing posts
/// - trust: the BoD share for unrated in-graph authors
/// - recency: the window size the builder draws candidates from
class FeedFilter {
  const FeedFilter({
    this.quality = 0.5,
    this.agreement = 0.5,
    this.trust = 0.5,
    this.recency = 0.5,
    this.reach = 0.5,
    this.mediaOnly = false,
  });

  final double quality;
  final double agreement;
  final double trust;
  final double recency;
  final double reach;
  final bool mediaOnly;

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
    double? reach,
    bool? mediaOnly,
  }) {
    return FeedFilter(
      quality: quality ?? this.quality,
      agreement: agreement ?? this.agreement,
      trust: trust ?? this.trust,
      recency: recency ?? this.recency,
      reach: reach ?? this.reach,
      mediaOnly: mediaOnly ?? this.mediaOnly,
    );
  }

  bool get dialsNeutral =>
      quality == 0.5 && agreement == 0.5 && trust == 0.5 && recency == 0.5;

  bool get isNeutral => dialsNeutral && reach == 0.5 && !mediaOnly;

  Map<String, Object?> toJson() => <String, Object?>{
    'quality': quality,
    'agreement': agreement,
    'trust': trust,
    'recency': recency,
    'reach': reach,
    'mediaOnly': mediaOnly,
  };

  factory FeedFilter.fromJson(Map<String, Object?> m) => FeedFilter(
    quality: (m['quality'] as num?)?.toDouble() ?? 0.5,
    agreement: (m['agreement'] as num?)?.toDouble() ?? 0.5,
    trust: (m['trust'] as num?)?.toDouble() ?? 0.5,
    recency: (m['recency'] as num?)?.toDouble() ?? 0.5,
    reach: (m['reach'] as num?)?.toDouble() ?? 0.5,
    mediaOnly: m['mediaOnly'] == true,
  );

  /// The composition params the tag feed provider rides on post.feed's
  /// rank block (ticket 04's answer 4: the dials re-meant). Quality ->
  /// the soft floor, agreement -> the agree/disagree split, trust ->
  /// the BoD share, recency -> the window. The neutral position maps
  /// to the backend's defaults (floor 0.4, BoD 0.3, even split,
  /// window 30) — "neutral" is the default composition, not
  /// "unranked": the tag feed is composed at every dial position.
  Map<String, Object?> toRankParams({DateTime? now}) {
    final params = dialsNeutral
        ? <String, Object?>{
            // Neutral is the default composition, not unranked.
            'qualityFloor': 0.4,
            'bodShare': 0.3,
            'agreeSplit': 0.5,
            'window': 30,
          }
        : <String, Object?>{
            'qualityFloor': quality,
            'bodShare': trust,
            'agreeSplit': agreement,
            'window': (recency * 60).round(),
          };
    params.addAll(localityShares(reach));
    params['exploreSeed'] = (now ?? DateTime.now())
        .toUtc()
        .toIso8601String()
        .substring(0, 10);
    return params;
  }
}

Map<String, double> localityShares(double reach) {
  final r = reach.clamp(0.0, 1.0).toDouble();
  if (r == 0) {
    return const {'nearShare': 0.85, 'widerShare': 0.05, 'exploreShare': 0.10};
  }
  if (r == 0.5) {
    return const {'nearShare': 0.60, 'widerShare': 0.25, 'exploreShare': 0.15};
  }
  if (r == 1) {
    return const {'nearShare': 0.15, 'widerShare': 0.85, 'exploreShare': 0};
  }
  if (r <= 0.5) {
    final t = r * 2;
    return {
      'nearShare': 0.85 - 0.25 * t,
      'widerShare': 0.05 + 0.20 * t,
      'exploreShare': 0.10 + 0.05 * t,
    };
  }
  final t = (r - 0.5) * 2;
  return {
    'nearShare': 0.60 - 0.45 * t,
    'widerShare': 0.25 + 0.60 * t,
    'exploreShare': 0.15 - 0.15 * t,
  };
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
          presets[name] = FeedFilter.fromJson(value.cast<String, Object?>());
        }
      });
      // State is only written after the await (build calls this).
      state = state.copyWith(presets: presets);
    } on Object catch (e) {
      // on Object, not on Exception: a tier without the platform channel
      // (flutter test, a fresh web profile) must degrade to the neutral
      // state, never crash the provider a feed request just mounted.
      debugPrint('feed-filter load failed: $e');
    }
  }

  Future<void> _persist() async {
    final SharedPreferences prefs;
    try {
      prefs = await SharedPreferences.getInstance();
    } on Object {
      return; // same degradation as _load
    }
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
      presets: <String, FeedFilter>{...state.presets, trimmed: state.filter},
    );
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
