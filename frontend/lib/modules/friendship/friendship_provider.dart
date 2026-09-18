import 'dart:async';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';

class FriendRequest {
  final String counterpartPub;
  final String direction;
  final String status;
  final int updatedAt;

  const FriendRequest({
    required this.counterpartPub,
    required this.direction,
    required this.status,
    required this.updatedAt,
  });

  factory FriendRequest.fromJson(Map<String, dynamic> json) {
    return FriendRequest(
      counterpartPub: json['peerPubkey'] as String,
      direction: json['direction'] == 'incoming' ? 'received' : 'sent',
      status: json['status'] as String,
      updatedAt: (json['updatedAt'] as num?)?.toInt() ?? 0,
    );
  }
}

class FriendshipState {
  final List<FriendRequest> requests;
  final bool loading;
  final String? error;

  const FriendshipState({
    this.requests = const [],
    this.loading = false,
    this.error,
  });

  FriendshipState copyWith({
    List<FriendRequest>? requests,
    bool? loading,
    String? error,
  }) {
    return FriendshipState(
      requests: requests ?? this.requests,
      loading: loading ?? this.loading,
      error: error,
    );
  }

  List<FriendRequest> get pendingIncoming =>
      requests.where((r) => r.direction == 'received' && r.status == 'pending').toList();

  List<FriendRequest> get pendingSent =>
      requests.where((r) => r.direction == 'sent' && r.status == 'pending').toList();

  List<String> get friends =>
      requests.where((r) => r.status == 'accepted').map((r) => r.counterpartPub).toList();
}

final friendshipProvider =
    NotifierProvider.autoDispose<FriendshipController, FriendshipState>(
      FriendshipController.new,
    );

/// The new engine has no push-delivery mechanism yet (module.MemoryNotifier
/// has nowhere to forward a module-initiated notification to across the
/// FFI boundary) — see cmd/hyfae_ffi/engine.go's own doc comment. Polling
/// friendship.list on this interval is the substitute for the old engine's
/// request.incoming/request.accepted push events, until push delivery
/// lands with a later ticket.
const _pollInterval = Duration(seconds: 5);

class FriendshipController extends Notifier<FriendshipState> {
  Timer? _pollTimer;
  int _refreshGeneration = 0;

  @override
  FriendshipState build() {
    _pollTimer = Timer.periodic(_pollInterval, (_) {
      // The nav shell keeps every tab mounted (IndexedStack), so this
      // provider stays watched — and this timer running — well beyond
      // whenever the profile tab is actually on screen. Skipping ticks
      // while the app itself isn't in the foreground at least avoids
      // polling a backgrounded/suspended app indefinitely.
      if (_appIsInForeground()) unawaited(_refresh());
    });
    ref.onDispose(() => _pollTimer?.cancel());
    unawaited(_refresh());
    return const FriendshipState(loading: true);
  }

  bool _appIsInForeground() {
    try {
      final lifecycleState = WidgetsBinding.instance.lifecycleState;
      return lifecycleState == null || lifecycleState == AppLifecycleState.resumed;
    } catch (_) {
      // No WidgetsBinding available (e.g. a plain unit test) — default to
      // polling rather than silently never refreshing.
      return true;
    }
  }

  Future<void> _refresh() async {
    // Timer.periodic doesn't wait for a slow prior round trip before
    // firing again, and sendRequest/acceptRequest/rejectRequest each
    // trigger their own out-of-band refresh too — tagging each call with
    // a generation number and only applying the result if it's still the
    // most recent call prevents an older, slower response from
    // overwriting fresher data that already landed.
    final generation = ++_refreshGeneration;
    try {
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: 'friendship',
        operation: 'list',
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final raw = payload['friendships'] as List? ?? [];
      final all = raw.map((f) => FriendRequest.fromJson(Map<String, dynamic>.from(f as Map))).toList();
      state = state.copyWith(requests: all, loading: false, error: null);
    } catch (e) {
      if (ref.mounted && generation == _refreshGeneration) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  Future<void> sendRequest(String peerPubkey) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'friendship',
      operation: 'request',
      payload: {'peerPubkey': peerPubkey},
    );
    unawaited(_refresh());
  }

  Future<void> acceptRequest(String peerPubkey) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'friendship',
      operation: 'respond',
      payload: {'peerPubkey': peerPubkey, 'accept': true},
    );
    unawaited(_refresh());
  }

  Future<void> rejectRequest(String peerPubkey) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'friendship',
      operation: 'respond',
      payload: {'peerPubkey': peerPubkey, 'accept': false},
    );
    unawaited(_refresh());
  }
}
