import 'dart:async';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/contracts/backend_contracts.dart';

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

/// Push delivery (ticket 32 / ADR 0024): the engine forwards module
/// notifications over the FFI event stream as `notification` events
/// (module = source module, operation = the notification's type). This
/// controller refreshes when one arrives for the friendship module, and
/// again when the app returns to the foreground — anything that happened
/// while the app was killed/backgrounded before this provider existed is
/// covered by the build-time refresh. The old 5 s poll is gone: with a
/// live notification stream it was pure load.
class FriendshipController extends Notifier<FriendshipState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _refreshGeneration = 0;

  @override
  FriendshipState build() {
    _subscription = ref.read(engineProvider).events.listen(_onNotification);
    ref.onDispose(() => unawaited(_subscription?.cancel()));
    _observeAppResume();
    unawaited(_refresh());
    return const FriendshipState(loading: true);
  }

  void _onNotification(EngineEvent event) {
    // Only module notifications concern us — result/error/ack belong to
    // request/response waiters, and other modules' notifications
    // (wiki's, today) don't change the friendship list.
    if (event.type != 'notification' || event.module != 'friendship') {
      return;
    }
    unawaited(_refresh());
  }

  void _observeAppResume() {
    // A push the app missed while backgrounded is answered by re-query
    // on resume (ADR 0024's stated replay semantics) — the subscription
    // above covers everything while the isolate lives, this covers the
    // gap the OS suspension creates.
    try {
      final binding = WidgetsBinding.instance;
      final observer = _ResumeObserver(onResumed: () => unawaited(_refresh()));
      binding.addObserver(observer);
      ref.onDispose(() => binding.removeObserver(observer));
    } catch (_) {
      // No WidgetsBinding available (e.g. a plain unit test) — the
      // notification subscription still covers live updates.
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
        module: BackendEndpoints.friendshipModule,
        operation: BackendEndpoints.friendshipList,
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
      module: BackendEndpoints.friendshipModule,
      operation: BackendEndpoints.friendshipRequest,
      payload: {'peerPubkey': peerPubkey},
    );
    unawaited(_refresh());
  }

  Future<void> acceptRequest(String peerPubkey) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.friendshipModule,
      operation: BackendEndpoints.friendshipRespond,
      payload: {'peerPubkey': peerPubkey, 'accept': true},
    );
    unawaited(_refresh());
  }

  Future<void> rejectRequest(String peerPubkey) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.friendshipModule,
      operation: BackendEndpoints.friendshipRespond,
      payload: {'peerPubkey': peerPubkey, 'accept': false},
    );
    unawaited(_refresh());
  }
}

/// Calls back when the app returns to the foreground, so
/// FriendshipController can re-query without owning a Timer.
class _ResumeObserver with WidgetsBindingObserver {
  _ResumeObserver({required this.onResumed});

  final void Function() onResumed;

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      onResumed();
    }
  }
}
