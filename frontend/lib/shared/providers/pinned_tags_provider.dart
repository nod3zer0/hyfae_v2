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
      // them). The resync is the landed oracle: a pin the backend took
      // falls through to the plan leg so the subscribe completes
      // atomically; one it did not take reports the miss with state
      // already holding the backend's truth.
      debugPrint('active-interest pin failed: $e');
      await _resyncFromBackend();
      if (!state.contains(tag)) return false;
    }
    // The subscribe action's third effect (the sweep's settled grilling
    // Q2): the relay-fetch plan. Subscribing creates it fetch-everything —
    // the plan a tag subscription has always implied — while an existing
    // plan, a notify-only one in particular, is preserved rather than
    // reset by the re-subscribe. A plan op that reports false means the
    // backend's ledger holds no plan for the tag (the report is the
    // ledger's own truth, resync-verified) — the whole subscribe rolls
    // back: an inventory row whose plan the backend never took would be
    // the UI promising coverage it has not asked for. The rollback write
    // itself may burn its ladder: the catch resyncs rather than leaving
    // a reverted-to state the backend never took.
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
        await _resyncFromBackend();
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
      // Same timeout-vs-failure ambiguity as pinTag's: the resync is
      // the landed oracle, and a burn falls through to the per-tag
      // plan loop below — the plan ledger's truthful per-tag reports
      // make that loop the honest completion (a plan the backend took
      // stays; one it refused rolls the whole subscribe back).
      debugPrint('active-interest pinAll failed: $e');
      await _resyncFromBackend();
      // Fall through to the per-tag plan loop only when the whole-list
      // write landed for every fresh tag (one op, all-or-nothing);
      // anything less reports the miss — with no orphans possible, the
      // loop's filter below would plan nothing.
      if (!fresh.every(state.contains)) return false;
    }
    for (final String tag in fresh) {
      // The burn path's resync leaves state holding the backend's own
      // list: tags it never took get no plan (an inventory row the
      // backend does not hold must not gain a plan row — the orphan
      // that resurrects a tag in the union view). The success path's
      // state holds every fresh tag, so the check passes for all.
      if (!state.contains(tag)) continue;
      final bool planned = await ref
          .read(noticeSubscriptionsProvider.notifier)
          .ensureTagPlan(tag);
      if (!planned) {
        _revision += 1;
        state = previous;
        try {
          await _writeBackend(previous);
        } on Exception catch (e) {
          // The rollback write may burn its ladder; a landed one took
          // `previous`, a burned one left the backend's own state —
          // either way the resync realigns state with the backend.
          debugPrint('active-interest pinAll rollback failed: $e');
          await _resyncFromBackend();
        }
        // The plans written BEFORE the failure must go too: the
        // subscription home lists pins UNION notice subscriptions, so a
        // left-behind plan resurrects the tag after the rollback — the
        // user's report: a multi-pick saved one tag. Truthful removes
        // in reverse order: a landed retraction drops the row, a burned
        // one reports the row it still holds, and the final resync
        // leaves state holding whatever the backend actually kept.
        for (final String plannedTag in plansWritten.reversed) {
          await ref
              .read(noticeSubscriptionsProvider.notifier)
              .remove(subject: noticeSubjectTag, value: plannedTag);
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
      // The resync is the landed oracle: an unpin the backend took
      // falls through to the plan-release leg so the unsubscribe
      // completes atomically; one it did not take reports the miss
      // with state holding the backend's truth (the pin survives).
      debugPrint('active-interest unpin failed: $e');
      await _resyncFromBackend();
      if (state.contains(tag)) return false;
    }
    // Unsubscribing releases the relay-fetch plan with the inventory and
    // Home effects — the want projection's retraction rides the same
    // change. A release that reports false means the backend's ledger
    // still holds the plan (the report is the ledger's own truth,
    // resync-verified) — the unsubscribe rolls back so its three
    // effects never half-disappear. The rollback write itself may burn
    // its ladder: the catch resyncs rather than leaving a reverted-to
    // state the backend never took.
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
        await _resyncFromBackend();
      }
      return false;
    }
    return true;
  }
}
