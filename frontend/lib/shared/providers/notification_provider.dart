import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine/engine_helper.dart';
import '../engine_provider.dart';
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
    NotifierProvider.autoDispose<NotificationCenterController, NotificationCenterState>(
      NotificationCenterController.new,
    );

/// The notification center's data source (lvp-finishing ticket 01):
/// refreshes on every notification EngineEvent — whatever module emitted
/// it — plus on app resume, covering anything missed while the app was
/// backgrounded. Same shape as DmConversationsController's, deliberately.
class NotificationCenterController extends Notifier<NotificationCenterState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _refreshGeneration = 0;

  @override
  NotificationCenterState build() {
    _subscription = ref.read(engineProvider).events.listen(_onNotification);
    ref.onDispose(() => unawaited(_subscription?.cancel()));
    _observeAppResume();
    unawaited(_refresh());
    return const NotificationCenterState(loading: true);
  }

  void _onNotification(EngineEvent event) {
    if (event.type != 'notification') {
      return;
    }
    unawaited(_refresh());
  }

  void _observeAppResume() {
    try {
      final binding = WidgetsBinding.instance;
      final observer = _ResumeObserver(onResumed: () => unawaited(_refresh()));
      binding.addObserver(observer);
      ref.onDispose(() => binding.removeObserver(observer));
    } catch (_) {
      // No WidgetsBinding available (a plain unit test) — the
      // notification subscription still covers live updates.
    }
  }

  Future<void> _refresh() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.notificationModule,
        operation: BackendEndpoints.notificationList,
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final raw = payload['items'] as List? ?? [];
      final items = raw
          .map((n) => AppNotification.fromJson(Map<String, dynamic>.from(n as Map)))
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
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.notificationModule,
        operation: BackendEndpoints.notificationMarkRead,
        payload: {'ids': ids ?? const <String>[]},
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

/// _ResumeObserver is defined per-module elsewhere in the app; this local
/// copy keeps this file self-contained, matching DmConversationsController's
/// shape. (See dm_provider.dart for the original.)
class _ResumeObserver extends WidgetsBindingObserver {
  final void Function() onResumed;

  _ResumeObserver({required this.onResumed});

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      onResumed();
    }
  }
}
