import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import 'app_resume_observer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/contracts/backend_contracts.dart';

/// One stored notification row — the backend's write side is the FFI
/// root's persisting notifier (every module notification the sink
/// already forwards also lands in the store), and this is its read
/// side. Payload is the emitting module's own JSON, passed through
/// verbatim.
class AppNotification {
  final String id;
  final String module;
  final String type;
  final Map<String, dynamic> payload;
  final int createdAt;
  final bool read;

  const AppNotification({
    required this.id,
    required this.module,
    required this.type,
    required this.payload,
    required this.createdAt,
    required this.read,
  });

  factory AppNotification.fromJson(Map<String, dynamic> json) {
    return AppNotification(
      id: json['id'] as String,
      module: json['module'] as String,
      type: json['type'] as String,
      payload: _unwrapPayload(json['payload']),
      createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
      read: json['read'] as bool? ?? false,
    );
  }

  /// Rows written before the stored-payload fix carry the {for, payload}
  /// wrapper the live event uses (the backend's sinkNotifier used to
  /// store it verbatim); this reads the inner payload out of them so old
  /// rows still render. New rows store the module's payload directly and
  /// skip this path — a payload whose ONLY recognizable keys are "for"
  /// and "payload" is a wrapper; no module payload uses either key.
  static Map<String, dynamic> _unwrapPayload(Object? raw) {
    final map = (raw as Map?)?.cast<String, dynamic>() ?? <String, dynamic>{};
    final inner = map['payload'];
    if (map.keys.length == 2 && map.containsKey('for') && inner is Map) {
      return Map<String, dynamic>.from(inner.cast<String, dynamic>());
    }
    return map;
  }
}

class NotificationCenterState {
  final List<AppNotification> items;
  final int unreadCount;
  final bool loading;
  final String? error;

  const NotificationCenterState({
    this.items = const [],
    this.unreadCount = 0,
    this.loading = false,
    this.error,
  });

  /// The sentinel for copyWith's error leg: a plain `?? this.error` could
  /// never clear the error (a successful refresh passing `error: null`
  /// kept the stale string), so "not passed" and "passed as null" must be
  /// distinguishable — the standard Dart null-sentinel copyWith.
  static const Object _unset = Object();

  NotificationCenterState copyWith({
    List<AppNotification>? items,
    int? unreadCount,
    bool? loading,
    Object? error = _unset,
  }) {
    return NotificationCenterState(
      items: items ?? this.items,
      unreadCount: unreadCount ?? this.unreadCount,
      loading: loading ?? this.loading,
      error: identical(error, _unset) ? this.error : error as String?,
    );
  }
}

final notificationCenterProvider =
    NotifierProvider.autoDispose<
      NotificationCenterController,
      NotificationCenterState
    >(NotificationCenterController.new);

/// The event-storm debounce window: long enough that an ingest burst's
/// event pile collapses into one refresh (the pump's own note pace
/// gaps well under this only when idle), short enough that a real
/// arrival's badge/list update still feels live.
const Duration _refreshDebounceDelay = Duration(milliseconds: 500);

/// The notification center's data source (lvp-finishing ticket 01):
/// refreshes on every notification EngineEvent — whatever module emitted
/// it — plus on app resume, covering anything missed while the app was
/// backgrounded. Same shape as DmConversationsController's, deliberately.
class NotificationCenterController extends Notifier<NotificationCenterState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _refreshGeneration = 0;
  Future<void>? _refreshInFlight;
  bool _refreshPending = false;
  // The event-storm debounce (the wasm-tier freeze fix): a backfill's
  // every ingested note emits a notification event, and _refresh per
  // event queued one notification.list per ingest — dozens of
  // concurrent reads racing the same store work that produced them.
  // One trailing timer: the burst coalesces into a single refresh
  // after a beat's quiet, and the list only ever needs the LATEST
  // state. Direct user actions (markRead, resume) still refresh at
  // once through _refreshNow.
  Timer? _refreshDebounce;

  @override
  NotificationCenterState build() {
    _subscription = ref.read(engineProvider).events.listen(_onNotification);
    ref.onDispose(() {
      unawaited(_subscription?.cancel());
      _refreshDebounce?.cancel();
    });
    _observeAppResume();
    unawaited(_refresh());
    return const NotificationCenterState(loading: true);
  }

  void _onNotification(EngineEvent event) {
    if (event.type != 'notification') {
      return;
    }
    // The debounce is TRAILING-RESET (cancel + re-arm), so a steady
    // ingest stream delayed every refresh forever — and during a storm
    // each delayed refresh burned its ladder and retried (the 17:0x
    // idle run: notification.list 29 timeouts/30s, ~100% CPU at idle).
    // LEADING+trailing: refresh now if none is in flight in this
    // window; the trailing timer only covers the rest of the window.
    final now = DateTime.now();
    if (_lastRefresh.isBefore(now.subtract(_refreshMinInterval))) {
      _lastRefresh = now;
      _refreshDebounce?.cancel();
      _refreshDebounce = null;
      unawaited(_refresh());
      return;
    }
    _refreshDebounce ??= Timer(_refreshDebounceDelay, () {
      _refreshDebounce = null;
      _lastRefresh = DateTime.now();
      unawaited(_refresh());
    });
  }

  /// The refresh rate's floor: at most one notification.list per this
  /// window no matter how dense the ingest stream is. The unread badge
  /// tolerates a second of lag; the retry storm did not.
  static const Duration _refreshMinInterval = Duration(seconds: 2);
  DateTime _lastRefresh = DateTime.fromMillisecondsSinceEpoch(0);

  void _observeAppResume() {
    observeAppResume(ref, () => unawaited(_refresh()));
  }

  Future<void> _refresh() {
    final Future<void>? current = _refreshInFlight;
    if (current != null) {
      _refreshPending = true;
      return current;
    }
    final Future<void> run = _drainRefreshes();
    _refreshInFlight = run;
    return run;
  }

  Future<void> _drainRefreshes() async {
    try {
      do {
        _refreshPending = false;
        await _refreshOnce();
      } while (ref.mounted && _refreshPending);
    } finally {
      _refreshInFlight = null;
    }
  }

  Future<void> _refreshOnce() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.notificationModule,
            operation: BackendEndpoints.notificationList,
            // OPFS congestion family (ticket 09): idempotent read, retry.
            retries: 2,
          );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final raw = payload['items'] as List? ?? [];
      final items = raw
          .map(
            (n) =>
                AppNotification.fromJson(Map<String, dynamic>.from(n as Map)),
          )
          .toList();
      final unread = (payload['unreadCount'] as num?)?.toInt() ?? 0;
      state = state.copyWith(
        items: items,
        unreadCount: unread,
        loading: false,
        error: null,
      );
    } catch (e) {
      if (ref.mounted && generation == _refreshGeneration) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  /// Marks specific notifications read (null/empty ids = all), then
  /// refreshes the unread count.
  Future<void> markRead({List<String>? ids}) async {
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.notificationModule,
            operation: BackendEndpoints.notificationMarkRead,
            payload: {'ids': ids ?? const <String>[]},
            // OPFS congestion family (ticket 09): the read-back rides the
            // same budget; mark-read on the same ids is idempotent.
            retries: 2,
          );
      if (!ref.mounted) return;
      final unread = (payload['unreadCount'] as num?)?.toInt() ?? 0;
      // Refresh the list too so the read/unread styling updates in one
      // pass rather than waiting for the next event-driven refresh.
      unawaited(_refresh());
      if (unread != state.unreadCount) {
        state = state.copyWith(unreadCount: unread);
      }
    } catch (e) {
      if (ref.mounted) {
        state = state.copyWith(error: e.toString());
      }
    }
  }
}

/// Watches the badge count alone — the bell in the app bar stays mounted
/// across screens while the full center list comes and goes, so the count
/// gets its own subscription to the same event stream.
final notificationUnreadCountProvider = Provider.autoDispose<int>((ref) {
  // Listen to the center's state so opening the center once is enough to
  // keep the badge live everywhere.
  return ref.watch(notificationCenterProvider.select((s) => s.unreadCount));
});
