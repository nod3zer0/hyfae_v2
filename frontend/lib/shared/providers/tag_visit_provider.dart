import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// The per-tag visit markers backing the new-content dot
/// (pinned-tags overhaul ticket 11, change A): for each subscribed
/// tag, the held-post count observed the last time the reader opened
/// that tag's slice. The dot's rule: census count now != recorded
/// count then → something changed → show the dot. Recorded in the
/// ticket as the honest cheap approximation of "something new": a
/// deletion also trips the dot, and no new backend op exists for
/// per-tag recency. The dot clears on visit.
///
/// Device-local, the pinned-tags stance: a personal navigation
/// aid, not network state.
final tagVisitProvider =
    NotifierProvider<TagVisitController, Map<String, int>>(
  TagVisitController.new,
);

class TagVisitController extends Notifier<Map<String, int>> {
  static const String _storageKey = 'tag_visit_counts';

  /// How many user visits have happened, checked against when the
  /// pending read started — the same race guard every preference
  /// provider here carries (a read landing after a visit must not
  /// revert the visit).
  int _visits = 0;

  /// The read kicked off by the most recent [build]; only a test
  /// awaits it.
  @visibleForTesting
  Future<void>? pendingLoad;

  @override
  Map<String, int> build() {
    pendingLoad = _load();
    return const <String, int>{};
  }

  Future<void> _load() async {
    final int visitsAtStart = _visits;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      if (visitsAtStart != _visits) return;
      final Map<String, int> stored = <String, int>{};
      prefs
          .getStringList(_storageKey)
          ?.forEach((String row) {
        final int eq = row.indexOf('=');
        if (eq > 0) {
          stored[row.substring(0, eq)] = int.tryParse(row.substring(eq + 1)) ?? 0;
        }
      });
      state = stored;
    } on Exception catch (e) {
      // A failed read leaves no markers — every tag shows the dot
      // until first visit rewrites the store.
      debugPrint('tag-visit load failed: $e');
    }
  }

  /// Records a visit: the tag's slice was opened with this many held
  /// posts. The next census comparison rides the screen's own
  /// invalidation.
  Future<void> visit(String tag, int heldCount) async {
    _visits++;
    state = <String, int>{...state, tag: heldCount};
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setStringList(
        _storageKey,
        <String>[for (final MapEntry<String, int> e in state.entries) '${e.key}=${e.value}'],
      );
    } on Exception catch (e) {
      // The in-memory marker stands; only the restart memory is lost.
      debugPrint('tag-visit persist failed: $e');
    }
  }
}
