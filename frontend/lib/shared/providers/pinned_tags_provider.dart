import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../services/sync_service.dart';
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

  // The join outbox: desired pins whose backend write has not yet been
  // CONFIRMED. A burned ladder inside a join burst no longer drops the
  // pin — the row stays (state keeps it, the sheet shows it) and the
  // outbox retries on a background timer until the backend's own read
  // returns the tag, or the retry budget exhausts. This is the root
  // fix for "subscribed tags go missing": the write's success is now
  // the backend's confirmation, not one request's fate.
  final Set<String> _outbox = <String>{};
  Timer? _outboxTimer;
  int _outboxAttempts = 0;
  static const int _outboxMaxAttempts = 10;
  static const Duration _outboxRetryDelay = Duration(seconds: 3);

  @override
  List<String> build() {
    unawaited(_load());
    ref.onDispose(() => _outboxTimer?.cancel());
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
    unawaited(_syncTags(tags));
  }

  Future<void> _syncTags(List<String> tags) async {
    try {
      await SyncService.applyMutation(
        ref.read(engineProvider),
        stream: 'subscriptions',
        recordId: 'active-interests',
        module: BackendEndpoints.retentionModule,
        operation: BackendEndpoints.retentionInterestSet,
        payload: {'tags': tags},
        localView: {'tags': tags},
      );
    } catch (error) {
      debugPrint('active-interest sync failed: $error');
    }
  }

  Future<void> _load() async {
    final int startedAtRevision = _revision;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final List<String>? legacy = prefs.getStringList(_legacyStorageKey);
      // A burned read ladder (boot burst, backfill storm) throws out of
      // _readBackend and used to leave the picker EMPTY for the whole
      // session — the user's "subscribed tags go missing" while the
      // backend still held every pin. This load has no visible surface
      // to re-trigger it, so the exception retries here: three rounds
      // spaced by 2s (the read's own ladder already rides the 4s
      // timeout), giving the burst time to drain. An honest empty
      // answer (a fresh account) skips the loop entirely.
      List<String> tags;
      var attempt = 0;
      while (true) {
        try {
          tags = await _readBackend();
          break;
        } on Exception catch (e) {
          if (attempt >= 2) {
            debugPrint('backend active-interest load failed: $e');
            return;
          }
          attempt++;
          await Future<void>.delayed(const Duration(seconds: 2));
        }
      }
      if (_revision != startedAtRevision) return;
      if (legacy != null && legacy.isNotEmpty && tags.isEmpty) {
        tags = List<String>.unmodifiable(legacy);
        await _writeBackend(tags);
      }
      if (_revision != startedAtRevision) return;
      await prefs.remove(_legacyStorageKey);
      state = tags;
    } on Exception catch (e) {
      // The legacy-prefs leg or the migration write failed; the next
      // pin/unpin or provider restart retries rather than inventing
      // data.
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
      // them).
      //
      // The outbox is the durability answer: the pin STAYS (state kept
      // it; a resync here would only fight the burst), the tag joins
      // the outbox, and the background flush keeps re-writing the
      // whole-list set until the backend's own read returns it — the
      // write's success is the backend's confirmation, not this
      // request's fate. The plan leg rides the same flush, so the
      // subscribe completes atomically whenever the burst drains.
      debugPrint('active-interest pin deferred to outbox: $e');
      _adoptOutbox(tag);
      return true;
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
  /// notice-subscription controller's ledger along with it). Used by
  /// the plan-rollback paths, where the state must reflect the
  /// backend's post-rollback truth. Best-effort: a failed resync
  /// leaves the optimistic state standing (the next pin/unpin or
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

  /// Adopts a tag into the join outbox and arms the flush timer. The
  /// outbox is desired-vs-confirmed state: the tag is IN the UI's list
  /// (or, for an unpin, deliberately absent) and stays there until the
  /// backend's own read confirms the write landed.
  void _adoptOutbox(String tag) {
    _outbox.add(tag);
    _outboxAttempts = 0;
    _outboxTimer?.cancel();
    _outboxTimer = Timer(_outboxRetryDelay, _flushOutbox);
  }

  /// Runs one outbox pass inline. Test-only: the production path is
  /// the timer armed by _adoptOutbox; tests drive the pass directly so
  /// timing never leaks into assertions.
  Future<void> debugFlushOutboxForTests() => _flushOutbox();

  /// The outbox flush: re-write the whole desired list, then verify
  /// with the backend's own read. Each pass drains every tag the read
  /// now confirms; unconfirmed tags keep the timer armed. The plan leg
  /// runs per confirmed pin so the subscribe completes atomically
  /// (inventory + plan) whenever the burst finally drains. The retry
  /// budget bounds the loop: after [_outboxMaxAttempts] passes the
  /// outbox gives up and a resync realigns the UI with the backend —
  /// a genuinely broken backend shows its actual state rather than an
  /// infinitely optimistic one.
  Future<void> _flushOutbox() async {
    if (_outbox.isEmpty) return;
    _outboxAttempts++;
    if (_outboxAttempts > _outboxMaxAttempts) {
      debugPrint(
        'active-interest outbox exhausted after '
        '$_outboxMaxAttempts passes; resyncing',
      );
      _outbox.clear();
      await _resyncFromBackend();
      return;
    }
    try {
      await _writeBackend(state);
    } on Exception catch (e) {
      debugPrint('active-interest outbox write burned: $e');
    }
    // The confirmation read decides what is done: the backend's list
    // is the oracle, not the write's answer.
    List<String> confirmed;
    try {
      confirmed = await _readBackend();
    } on Exception catch (e) {
      debugPrint('active-interest outbox confirm failed: $e');
      _outboxTimer = Timer(_outboxRetryDelay, _flushOutbox);
      return;
    }
    final List<String> drained = _outbox
        .where((String tag) => confirmed.contains(tag) == state.contains(tag))
        .toList(growable: false);
    for (final String tag in drained) {
      _outbox.remove(tag);
      if (!state.contains(tag)) {
        // An absent-direction entry (an unpin the backend confirmed):
        // the plan-release leg rides the flush exactly as the pin's
        // plan leg does — the unsubscribe completes atomically.
        await ref
            .read(noticeSubscriptionsProvider.notifier)
            .remove(subject: noticeSubjectTag, value: tag);
        continue;
      }
      // The plan leg rides the flush: a pin the backend confirmed gets
      // its subscription plan here, completing the subscribe the burst
      // interrupted. ensureTagPlan reports, never throws; a refused
      // plan re-arms the outbox rather than dropping the pin.
      final bool planned = await ref
          .read(noticeSubscriptionsProvider.notifier)
          .ensureTagPlan(tag);
      if (!planned && state.contains(tag)) {
        _adoptOutbox(tag);
      }
    }
    if (_outbox.isNotEmpty) {
      _outboxTimer = Timer(_outboxRetryDelay, _flushOutbox);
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
      // Same timeout-vs-failure ambiguity as pinTag's — and the same
      // durability answer: the optimistic set STAYS, every fresh tag
      // joins the outbox, and the background flush re-writes the
      // whole-list set until the backend confirms, running each tag's
      // plan leg as the write lands. No resync here: it would only
      // drop rows the burst has not confirmed yet (the vanish).
      debugPrint('active-interest pinAll deferred to outbox: $e');
      for (final String tag in fresh) {
        _adoptOutbox(tag);
      }
      return true;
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
    // A pending outbox entry for this tag is void: the desired state no
    // longer includes it, and the flush writes the WHOLE list, so the
    // next flush would drop it anyway — canceling here just stops the
    // flush from re-adding a pin the user already removed.
    _outbox.remove(tag);
    final List<String> previous = state;
    _revision += 1;
    final List<String> next = state
        .where((String current) => current != tag)
        .toList();
    state = next;
    try {
      await _writeBackend(next);
    } on Exception catch (e) {
      // The same timeout-vs-failure ambiguity, with the same durability
      // answer: the tag joins the UNPIN outbox (a negative entry), so
      // the flush keeps re-writing the list until the backend's read
      // confirms the drop — a burned unpin must not leave the tag
      // subscribed (that is the resurrection half of the vanish).
      // The resync would show the stale pin and fight the flush.
      debugPrint('active-interest unpin deferred to outbox: $e');
      _adoptOutbox(tag);
      return true;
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
