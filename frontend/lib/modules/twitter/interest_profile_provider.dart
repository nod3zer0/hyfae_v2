import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../shared/providers/pinned_tags_provider.dart';

/// The device-local interest profile (feed tailoring): a weight per
/// tag the reader has shown they care about, fed by explicit pins
/// (the strongest signal — a subscription is a statement), tag-slice
/// visits, ratings given, and the tuning prompts' answers.
///
/// Stance (the pinned-tags precedent): NOTHING on the wire except the
/// rank params a feed request already carries — there is no server to
/// profile anyone, and the node's own engine ranks its own held
/// content for its own user. The profile is an ORDERING signal only:
/// the backend reorders within its composition pools and must never
/// thin what is visible (the echo-chamber guardrail the whole design
/// stands on).
///
/// Weights are 0..1 with pins at the [pinWeight] base and every bump
/// capped; a "show less" answer halves (never zeroes — decay, not a
/// block; the tag-block verdict is the only mechanism that removes a
/// tag, and it lives in the backend store).
final interestProfileProvider =
    NotifierProvider<InterestProfileController, Map<String, double>>(
  InterestProfileController.new,
);

/// Whether the first-run interest picker has been answered — a
/// rebuild-reactive read (markPickerDone bumps the state so watchers
/// re-evaluate; a plain field read would miss a dismissal that pins
/// nothing).
final interestPickerDoneProvider = Provider<bool>(
  (ref) {
    ref.watch(interestProfileProvider);
    return ref.read(interestProfileProvider.notifier).pickerDone;
  },
);

class InterestProfileController extends Notifier<Map<String, double>> {
  static const String _storageKey = 'interest_profile_weights';
  static const String _pickerDoneKey = 'interest_picker_done';

  /// The weight an explicit pin sets — subscriptions are statements,
  /// the strongest single signal, but still below the ceiling so
  /// repeated visits on an unpinned tag can matter as much.
  static const double pinWeight = 0.6;

  int _mutations = 0;

  /// The read kicked off by the most recent [build]; only a test
  /// awaits it.
  @visibleForTesting
  Future<void>? pendingLoad;

  bool _pickerDone = false;

  @override
  Map<String, double> build() {
    // The explicit half of the profile rides the pin list itself:
    // listening (rather than hooking every pin call site — browser,
    // subscriptions sheet, activity card, picker, tuning prompt)
    // captures them all, keeps this module from being imported by
    // shared/, and survives future pin paths for free. Added tags get
    // the pin base weight; removed tags keep whatever implicit weight
    // visits built (the unpin's own rule above).
    ref.listen(pinnedTagsProvider, (List<String>? previous, List<String> next) {
      final Set<String> before = previous?.toSet() ?? const <String>{};
      for (final String tag in next) {
        if (!before.contains(tag)) {
          final double current = state[tag] ?? 0;
          if (current < pinWeight) {
            state = <String, double>{...state, tag: pinWeight};
          }
        }
      }
      if (state.isNotEmpty) {
        unawaited(_persist());
      }
    });
    pendingLoad = _load();
    return const <String, double>{};
  }

  Future<void> _load() async {
    final int mutationsAtStart = _mutations;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      if (mutationsAtStart != _mutations) return;
      final Map<String, double> stored = <String, double>{};
      final String? raw = prefs.getString(_storageKey);
      if (raw != null && raw.isNotEmpty) {
        try {
          final Map<String, Object?> decoded =
              (jsonDecode(raw) as Map).cast<String, Object?>();
          decoded.forEach((tag, weight) {
            final double? w = (weight as num?)?.toDouble();
            if (tag.isNotEmpty && w != null && w > 0) {
              stored[tag] = w;
            }
          });
        } on FormatException {
          // A corrupt profile starts empty — the signals rebuild it.
        }
      }
      _pickerDone = prefs.getBool(_pickerDoneKey) ?? false;
      // Merge, in-memory wins: a pin can arrive WHILE this read is in
      // flight (the listener registers in build, before this await
      // resolves), and an unconditional assignment would clobber the
      // fresh weight with last session's file — the pin listener's own
      // write would be silently lost.
      state = <String, double>{...stored, ...state};
    } on Exception catch (e) {
      debugPrint('interest-profile load failed: $e');
    }
  }

  Future<void> _persist() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(_storageKey, jsonEncode(state));
    } on Exception catch (e) {
      // The in-memory weights stand; only restart memory is lost.
      debugPrint('interest-profile persist failed: $e');
    }
  }

  void _bump(String tag, double amount) {
    if (tag.isEmpty) return;
    final double next = ((state[tag] ?? 0) + amount).clamp(0, 1.0);
    state = <String, double>{...state, tag: next};
    _mutations++;
    unawaited(_persist());
  }

  /// Records a tag-slice visit: the lightest recurring signal.
  void notedVisit(String tag) => _bump(tag, 0.1);

  /// Records a rating given to a post carrying these tags: engaging
  /// with content is a stronger signal than merely viewing it.
  void notedRated(List<String> tags) {
    for (final String tag in tags) {
      _bump(tag, 0.05);
    }
  }

  /// A tuning prompt's "more of this" answer.
  void answeredMore(String tag) => _bump(tag, 0.2);

  /// A tuning prompt's "show less" answer: halve the weight, dropping
  /// the entry entirely once it decays to noise. Decay, never a
  /// block — content stays visible in every slice; only its Home
  /// ordering sinks.
  void answeredLess(String tag) {
    final double current = state[tag] ?? 0;
    final double next = current / 2;
    _mutations++;
    if (next < 0.1) {
      final Map<String, double> copy = Map<String, double>.of(state)
        ..remove(tag);
      state = copy;
    } else {
      state = <String, double>{...state, tag: next};
    }
    unawaited(_persist());
  }

  /// Marks the first-run interest picker as answered. The state bump
  /// is the rebuild trigger — dismissing the picker without selecting
  /// anything changes no weight, and the empty state still must stop
  /// offering it.
  Future<void> markPickerDone() async {
    _pickerDone = true;
    _mutations++;
    state = Map<String, double>.of(state);
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setBool(_pickerDoneKey, true);
    } on Exception catch (e) {
      debugPrint('interest-profile picker flag persist failed: $e');
    }
  }

  /// Whether the first-run picker has been answered.
  bool get pickerDone => _pickerDone;

  /// The rank block's tagWeights map: every tracked weight as
  /// `tag -> 0..1`. Tags the map does not carry are unranked, not
  /// disliked (the backend treats them as exact no-ops).
  Map<String, double> weightsMap() => Map<String, double>.of(state);

  /// The n highest-weight tags, weight-descending — the picker's
  /// "already interested in" preselection.
  List<String> topInterests(int n) {
    final List<MapEntry<String, double>> entries = state.entries.toList()
      ..sort((a, b) => b.value.compareTo(a.value));
    return entries.take(n).map((e) => e.key).toList(growable: false);
  }
}
