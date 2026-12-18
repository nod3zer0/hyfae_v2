import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/app_resume_observer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/contracts/backend_contracts.dart';

/// One direct message (ADR 0025: append-only, gift-wrapped on the wire,
/// stored idempotently by its content-derived id).
class DmMessage {
  final String id;
  final String author;
  final String peer;
  final String content;
  final List<String> refs;
  final int createdAt;

  const DmMessage({
    required this.id,
    required this.author,
    required this.peer,
    required this.content,
    this.refs = const [],
    required this.createdAt,
  });

  factory DmMessage.fromJson(Map<String, dynamic> json) {
    return DmMessage(
      id: json['id'] as String,
      author: json['author'] as String,
      peer: json['peer'] as String,
      content: json['content'] as String,
      refs: (json['refs'] as List? ?? const []).whereType<String>().toList(
        growable: false,
      ),
      createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
    );
  }
}

/// The conversation list: one entry per peer, carrying their most
/// recent message (the backend derives it — the client just maps it).
class DmConversation {
  final String peer;
  final DmMessage lastMessage;

  const DmConversation({required this.peer, required this.lastMessage});

  factory DmConversation.fromJson(Map<String, dynamic> json) {
    return DmConversation(
      peer: json['peer'] as String,
      lastMessage: DmMessage.fromJson(json),
    );
  }
}

class DmConversationsState {
  final List<DmConversation> conversations;
  final bool loading;
  final String? error;

  const DmConversationsState({
    this.conversations = const [],
    this.loading = false,
    this.error,
  });

  DmConversationsState copyWith({
    List<DmConversation>? conversations,
    bool? loading,
    String? error,
  }) {
    return DmConversationsState(
      conversations: conversations ?? this.conversations,
      loading: loading ?? this.loading,
      error: error,
    );
  }
}

final dmConversationsProvider =
    NotifierProvider.autoDispose<
      DmConversationsController,
      DmConversationsState
    >(DmConversationsController.new);

/// Push delivery (ticket 32 / ADR 0024): the dm module emits
/// `dm.message.received` when a gift wrap lands, and this controller
/// refreshes the conversation list when one arrives — plus on app
/// resume, covering anything the missed-while-backgrounded window.
///
/// The DM event-storm debounce window: the same coalescing beat the
/// notification center's refresh keeps (an ingest burst's arrivals
/// collapse into one conversations read).
const Duration _dmRefreshDebounceDelay = Duration(milliseconds: 500);

class DmConversationsController extends Notifier<DmConversationsState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _refreshGeneration = 0;
  // The event-storm debounce (the wasm-tier freeze fix): an ingest
  // burst can deliver several dm messages back-to-back, and a refresh
  // per event queued one dm.conversations read per arrival. One
  // trailing timer coalesces the burst into a single refresh; direct
  // user actions still refresh immediately through _refresh.
  Timer? _refreshDebounce;

  @override
  DmConversationsState build() {
    _subscription = ref.read(engineProvider).events.listen(_onNotification);
    ref.onDispose(() {
      unawaited(_subscription?.cancel());
      _refreshDebounce?.cancel();
    });
    _observeAppResume();
    unawaited(_refresh());
    return const DmConversationsState(loading: true);
  }

  void _onNotification(EngineEvent event) {
    if (event.type != 'notification' || event.module != 'dm') {
      return;
    }
    _refreshDebounce?.cancel();
    _refreshDebounce = Timer(_dmRefreshDebounceDelay, () {
      _refreshDebounce = null;
      unawaited(_refresh());
    });
  }

  void _observeAppResume() {
    observeAppResume(ref, () => unawaited(_refresh()));
  }

  Future<void> _refresh() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.dmModule,
            operation: BackendEndpoints.dmConversations,
            // OPFS congestion family (ticket 09): idempotent read, retry.
            retries: 2,
          );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final raw = payload['conversations'] as List? ?? [];
      final conversations = raw
          .map(
            (c) => DmConversation.fromJson(Map<String, dynamic>.from(c as Map)),
          )
          .toList();
      state = state.copyWith(
        conversations: conversations,
        loading: false,
        error: null,
      );
    } catch (e) {
      if (ref.mounted && generation == _refreshGeneration) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }
}

class DmThreadState {
  final List<DmMessage> messages;
  final bool loading;
  final String? error;

  const DmThreadState({
    this.messages = const [],
    this.loading = false,
    this.error,
  });

  DmThreadState copyWith({
    List<DmMessage>? messages,
    bool? loading,
    String? error,
  }) {
    return DmThreadState(
      messages: messages ?? this.messages,
      loading: loading ?? this.loading,
      error: error,
    );
  }
}

/// One provider instance per peer (autoDispose family), so two chat
/// screens never share state and leaving a chat releases it.
final dmThreadProvider = NotifierProvider.autoDispose
    .family<DmThreadController, DmThreadState, String>(DmThreadController.new);

class DmThreadController extends Notifier<DmThreadState> {
  /// The peer this thread talks to — the family's argument, passed in
  /// by the provider's constructor wiring.
  DmThreadController(this._peer);

  final String _peer;

  StreamSubscription<EngineEvent>? _subscription;
  int _refreshGeneration = 0;

  @override
  DmThreadState build() {
    _subscription = ref.read(engineProvider).events.listen(_onNotification);
    ref.onDispose(() => unawaited(_subscription?.cancel()));
    _observeAppResume();
    unawaited(_refresh());
    return const DmThreadState(loading: true);
  }

  void _onNotification(EngineEvent event) {
    if (event.type != 'notification' || event.module != 'dm') {
      return;
    }
    // Any dm notification could touch this thread; the refresh is one
    // cheap query, cheaper than parsing the payload's `from` and being
    // wrong about a future notification type.
    unawaited(_refresh());
  }

  void _observeAppResume() {
    observeAppResume(ref, () => unawaited(_refresh()));
  }

  Future<void> _refresh() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.dmModule,
            operation: BackendEndpoints.dmHistory,
            payload: {'peerPubkey': _peer},
          );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final raw = payload['messages'] as List? ?? [];
      final messages = raw
          .map((m) => DmMessage.fromJson(Map<String, dynamic>.from(m as Map)))
          .toList();
      state = state.copyWith(messages: messages, loading: false, error: null);
    } catch (e) {
      if (ref.mounted && generation == _refreshGeneration) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  Future<void> send(String content, {List<String> refs = const []}) async {
    await ref
        .read(engineProvider)
        .command(
          module: BackendEndpoints.dmModule,
          operation: BackendEndpoints.dmSend,
          payload: {
            'peerPubkey': _peer,
            'content': content,
            if (refs.isNotEmpty) 'refs': refs,
          },
        );
    unawaited(_refresh());
  }
}
