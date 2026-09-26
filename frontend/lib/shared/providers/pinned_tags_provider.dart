import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// Pinned feed-tab tags. A personal-view preference, not network state: the
/// v3 design has nothing that would sync them between devices, so they live
/// in device-local storage (SharedPreferences). If syncing is ever wanted,
/// it becomes a signed preference event of its own — not core.config, which
/// ticket 29 retired.
final pinnedTagsProvider = NotifierProvider<PinnedTagsController, List<String>>(
  PinnedTagsController.new,
);

class PinnedTagsController extends Notifier<List<String>> {
  static const String _storageKey = 'pinned_feed_tags';

  @override
  List<String> build() {
    unawaited(_load());
    return const <String>[];
  }

  Future<void> _load() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      // State is only written after the await (build calls this).
      state = prefs.getStringList(_storageKey) ?? const <String>[];
    } on Exception catch (e) {
      // A failed read leaves the tabs at All + Friends; pinning again
      // rewrites the stored list.
      debugPrint('pinned-tags load failed: $e');
    }
  }

  Future<void> _persist() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    await prefs.setStringList(_storageKey, state);
  }

  /// Pin/unpin update the UI optimistically but revert on a failed write,
  /// so storage and the tab strip never silently diverge. A successful
  /// pin/unpin also triggers a retention run with the new tag list —
  /// a scope change is one of the eviction pass's triggers, and the
  /// tag list lives here, frontend-side (the backend keeps no
  /// registry of it; its own startup pass runs with no tags).
  Future<void> pinTag(String tag) async {
    if (state.contains(tag)) return;
    final List<String> previous = state;
    state = <String>[...state, tag];
    try {
      await _persist();
      unawaited(_runRetention());
    } on Exception catch (e) {
      state = previous;
      debugPrint('pinned-tags persist failed: $e');
    }
  }

  Future<void> unpinTag(String tag) async {
    final List<String> previous = state;
    state = state.where((t) => t != tag).toList();
    try {
      await _persist();
      unawaited(_runRetention());
    } on Exception catch (e) {
      state = previous;
      debugPrint('pinned-tags persist failed: $e');
    }
  }

  /// One retention.run with the current tag list. Fire-and-forget by
  /// design: eviction is backend hygiene, not something the tab strip
  /// should wait on, and a failed run only means the trim happens at
  /// the next trigger.
  Future<void> _runRetention() async {
    try {
      await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.retentionModule,
        operation: BackendEndpoints.retentionRun,
        payload: <String, Object?>{'subscribedTags': state},
      );
    } on Exception catch (e) {
      debugPrint('retention run after tag change failed: $e');
    }
  }
}
