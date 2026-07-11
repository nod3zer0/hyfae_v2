import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';

class FriendRequest {
  final String counterpartPub;
  final String direction;
  final String status;
  final int createdAt;

  const FriendRequest({
    required this.counterpartPub,
    required this.direction,
    required this.status,
    required this.createdAt,
  });

  factory FriendRequest.fromJson(Map<String, dynamic> json) {
    return FriendRequest(
      counterpartPub: json['counterpartPub'] as String,
      direction: json['direction'] as String,
      status: json['status'] as String,
      createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
    );
  }
}

class FriendshipState {
  final List<FriendRequest> requests;
  final List<String> friends;
  final bool loading;

  const FriendshipState({
    this.requests = const [],
    this.friends = const [],
    this.loading = false,
  });

  FriendshipState copyWith({
    List<FriendRequest>? requests,
    List<String>? friends,
    bool? loading,
  }) {
    return FriendshipState(
      requests: requests ?? this.requests,
      friends: friends ?? this.friends,
      loading: loading ?? this.loading,
    );
  }

  List<FriendRequest> get pendingIncoming =>
      requests.where((r) => r.direction == 'received' && r.status == 'pending').toList();

  List<FriendRequest> get pendingSent =>
      requests.where((r) => r.direction == 'sent' && r.status == 'pending').toList();
}

final friendshipProvider =
    NotifierProvider.autoDispose<FriendshipController, FriendshipState>(
      FriendshipController.new,
    );

class FriendshipController extends Notifier<FriendshipState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  @override
  FriendshipState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_loadRequests());
    unawaited(_loadFriends());
    return const FriendshipState(loading: true);
  }

  Future<void> _loadRequests() async {
    try {
      await ref.read(engineProvider).send(
        EngineRequest(
          requestId: _nextRequestId(),
          module: 'friendship',
          operation: 'request.list',
          type: EngineOperationType.query,
          payload: const {},
        ),
      );
    } catch (_) {}
  }

  Future<void> _loadFriends() async {
    try {
      await ref.read(engineProvider).send(
        EngineRequest(
          requestId: _nextRequestId(),
          module: 'friendship',
          operation: 'friends.list',
          type: EngineOperationType.query,
          payload: const {},
        ),
      );
    } catch (_) {}
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'friendship') return;

    if (event.operation == 'request.list' && event.type == 'result') {
      final raw = event.payload['requests'] as List? ?? [];
      final requests = raw
          .map((r) => FriendRequest.fromJson(r as Map<String, dynamic>))
          .toList();
      state = state.copyWith(requests: requests, loading: false);
    }

    if (event.operation == 'friends.list' && event.type == 'result') {
      final raw = event.payload['friends'] as List? ?? [];
      state = state.copyWith(
        friends: raw.map((f) => f.toString()).toList(),
        loading: false,
      );
    }

    if (event.operation == 'request.incoming' && event.type == 'push') {
      unawaited(_loadRequests());
    }

    if (event.operation == 'request.accepted' && event.type == 'push') {
      unawaited(_loadRequests());
      unawaited(_loadFriends());
    }
  }

  Future<void> sendRequest(String targetPub, String activePriv, {String message = ''}) async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: _nextRequestId(),
        module: 'friendship',
        operation: 'request.send',
        type: EngineOperationType.command,
        payload: {
          'targetPub': targetPub,
          'message': message,
          'activePriv': activePriv,
        },
      ),
    );
    unawaited(_loadRequests());
  }

  Future<void> acceptRequest(String counterpartPub, String activePriv) async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: _nextRequestId(),
        module: 'friendship',
        operation: 'request.accept',
        type: EngineOperationType.command,
        payload: {
          'counterpartPub': counterpartPub,
          'activePriv': activePriv,
        },
      ),
    );
    unawaited(_loadRequests());
    unawaited(_loadFriends());
  }

  Future<void> rejectRequest(String counterpartPub) async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: _nextRequestId(),
        module: 'friendship',
        operation: 'request.reject',
        type: EngineOperationType.command,
        payload: {'counterpartPub': counterpartPub},
      ),
    );
    unawaited(_loadRequests());
  }

  int _nextRequestId() => ++_requestCounter;
}
