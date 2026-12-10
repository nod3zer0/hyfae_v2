import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import 'notice_subscriptions_provider.dart';

/// Backend-owned exact-tag active interests, used for both feed tabs and
/// retention prioritization. SharedPreferences is consulted only once to
/// migrate the former frontend-only list; it is not a second source of truth.
final pinnedTagsProvider = NotifierProvider<PinnedTagsController, List<String>>(
  PinnedTagsController.new,
);

class PinnedTagsController extends Notifier<List<String>> {
  static const String _legacyStorageKey = 'pinned_feed_tags';
  int _revision = 0;

  @override
  List<String> build() {
    unawaited(_load());
    return const <String>[];
  }

  Future<List<String>> _readBackend() async {
    final Map<String, Object?> response = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionInterestGet,
          retries: 2, // boot-burst contention: reads re-issue idempotently
        );
    final List<Object?> rows =
        (response['rows'] as List<Object?>? ?? const <Object?>[]);
    return rows
        .whereType<Map<Object?, Object?>>()
        .where(
          (Map<Object?, Object?> row) =>
              row['kind'] == 'exact-tag' && row['subscribed'] == true,
        )
        .map((Map<Object?, Object?> row) => row['value']?.toString() ?? '')
        .where((String tag) => tag.isNotEmpty)
        .toList(growable: false);
  }

  Future<void> _writeBackend(List<String> tags) async {
    await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.retentionModule,
          operation: BackendEndpoints.retentionInterestSet,
          payload: <String, Object?>{'tags': tags},
          // The whole-list set is idempotent: a retry after the boot
          // burst's connection hold lands the same state, so a failed
          // write cannot strand the picker mid-multi-pin.
          retries: 2,
        );
  }

  Future<void> _load() async {
    final int startedAtRevision = _revision;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final List<String>? legacy = prefs.getStringList(_legacyStorageKey);
      List<String> tags = await _readBackend();
      if (_revision != startedAtRevision) return;
      if (legacy != null && legacy.isNotEmpty && tags.isEmpty) {
        tags = List<String>.unmodifiable(legacy);
        await _writeBackend(tags);
      }
      if (_revision != startedAtRevision) return;
      await prefs.remove(_legacyStorageKey);
      state = tags;
    } on Exception catch (e) {
      // A failed read leaves the current state visible; the next pin/unpin or
      // provider restart retries backend migration rather than inventing data.
      debugPrint('backend active-interest load failed: $e');
    }
  }

  Future<bool> pinTag(String tag) async {
    if (state.contains(tag)) return true;
    final List<String> previous = state;
    _revision += 1;
    final List<String> next = <String>[...state, tag];
    state = next;
    try {
      await _writeBackend(next);
    } on Exception catch (e) {
      // The write timed out, not necessarily failed: the op is
      // idempotent (the whole-list set), and a burned ladder says
      // nothing about whether the backend TOOK the write. Reverting to
      // the pre-call snapshot would silently undo a pin the backend
      // accepted (the user's "subscriptions cleared after ~20s": the
      // picker's optimistic rows vanished while the backend kept
      // them). Resync from the backend instead — its state is the
      // truth either way.
      debugPrint('active-interest pin failed: $e');
      await _resyncFromBackend();
      return state.contains(tag);
    }
    // The subscribe action's third effect (the sweep's settled grilling
    // Q2): the relay-fetch plan. Subscribing creates it fetch-everything —
    // the plan a tag subscription has always implied — while an existing
    // plan, a notify-only one in particular, is preserved rather than
    // reset by the re-subscribe. A plan op that fails rolls the whole
    // subscribe back: an inventory row whose plan the backend never took
    // would be the UI promising coverage it has not asked for.
    final bool planned = await ref
        .read(noticeSubscriptionsProvider.notifier)
        .ensureTagPlan(tag);
    if (!planned) {
      _revision += 1;
      state = previous;
      try {
        await _writeBackend(previous);
      } on Exception catch (e) {
        debugPrint('active-interest pin rollback failed: $e');
      }
      return false;
    }
    return true;
  }

  /// Re-reads the backend's active-interest list into state (and the
  /// notice-subscription controller's ledger along with it). The
  /// timeout-rollbacks' replacement: a burned ladder says nothing about
  /// whether the backend took the write — the idempotent whole-list set
  /// may have landed — so the honest rollback is the backend's own
  /// state, not the caller's stale snapshot. Best-effort: a failed
  /// resync leaves the optimistic state standing (the next pin/unpin or
  /// provider restart re-reads).
  Future<void> _resyncFromBackend() async {
    try {
      final List<String> tags = await _readBackend();
      _revision += 1;
      state = tags;
      // The subscription home's rows follow the pins: a pin the
      // backend kept needs its plan re-checked, one it dropped must not
      // keep a stale plan row visible.
      ref.invalidate(noticeSubscriptionsProvider);
    } on Exception catch (e) {
      debugPrint('active-interest resync failed: $e');
    }
  }

  /// The interest picker's multi-select: one optimistic state update,
  /// ONE backend write for the whole set, then one tag-plan round per
  /// new tag. The per-tag loop this replaces awaited a full engine
  /// round trip per selection — on a boot-window burst that was one
  /// 4s-timeout risk per tag, and the picker needed Continue pressed
  /// once per tag as each write failed its way through the burst.
  /// Failed plans roll back to the pre-call state as a whole, the same
  /// atomicity pinTag keeps for the single-tag case.
  Future<bool> pinAll(Iterable<String> tags) async {
    final List<String> fresh = tags
        .where((String tag) => tag.isNotEmpty && !state.contains(tag))
        .toList(growable: false);
    if (fresh.isEmpty) return true;
    final List<String> previous = state;
    // The plans this call has written so far, in order — the rollback
    // below retracts exactly these, never the tags a previous call
    // planned (the single-tag pinTag has no list to retract: one tag,
    // one write, no partial state).
    final List<String> plansWritten = <String>[];
    _revision += 1;
    final List<String> next = <String>[...state, ...fresh];
    state = next;
    try {
      await _writeBackend(next);
    } on Exception catch (e) {
      // Same timeout-vs-failure ambiguity as pinTag's: resync from the
      // backend instead of reverting to the stale snapshot.
      debugPrint('active-interest pinAll failed: $e');
      await _resyncFromBackend();
      return false;
    }
    for (final String tag in fresh) {
      final bool planned = await ref
          .read(noticeSubscriptionsProvider.notifier)
          .ensureTagPlan(tag);
      if (!planned) {
        _revision += 1;
        state = previous;
        try {
          await _writeBackend(previous);
        } on Exception catch (e) {
          debugPrint('active-interest pinAll rollback failed: $e');
        }
        // The plans written BEFORE the failure must go too: the
        // subscription home lists pins UNION notice subscriptions, so a
        // left-behind plan resurrects the tag after the rollback — the
        // user's report: a multi-pick saved one tag. Best-effort in
        // reverse order; a failed retraction leaves the orphaned plan
        // visible in the sheet where unpinning retracts it honestly.
        for (final String plannedTag in plansWritten.reversed) {
          try {
            await ref
                .read(noticeSubscriptionsProvider.notifier)
                .remove(subject: noticeSubjectTag, value: plannedTag);
          } on Exception catch (e) {
            debugPrint('active-interest pinAll plan retraction failed: $e');
          }
        }
        await _resyncFromBackend();
        return false;
      }
      plansWritten.add(tag);
    }
    return true;
  }

  Future<bool> unpinTag(String tag) async {
    if (!state.contains(tag)) return true;
    final List<String> previous = state;
    _revision += 1;
    final List<String> next = state
        .where((String current) => current != tag)
        .toList();
    state = next;
    try {
      await _writeBackend(next);
    } on Exception catch (e) {
      // The same timeout-vs-failure ambiguity: the unpin may have
      // landed; reverting would resurrect a tag the backend dropped.
      debugPrint('active-interest unpin failed: $e');
      await _resyncFromBackend();
      return !state.contains(tag);
    }
    // Unsubscribing releases the relay-fetch plan with the inventory and
    // Home effects — the want projection's retraction rides the same
    // change. A failed release rolls the unsubscribe back so the three
    // effects never half-disappear.
    final bool released = await ref
        .read(noticeSubscriptionsProvider.notifier)
        .remove(subject: noticeSubjectTag, value: tag);
    if (!released) {
      _revision += 1;
      state = previous;
      try {
        await _writeBackend(previous);
      } on Exception catch (e) {
        debugPrint('active-interest unpin rollback failed: $e');
      }
      return false;
    }
    return true;
  }
}
