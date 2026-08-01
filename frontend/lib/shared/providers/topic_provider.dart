import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

final topicTreeProvider = NotifierProvider<TopicController, List<String>>(
  TopicController.new,
);

class TopicController extends Notifier<List<String>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  @override
  List<String> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    _fetchTopicTree();
    return [];
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'core') return;
    if (event.operation == BackendEndpoints.coreGetTopicTree &&
        event.type == 'result') {
      final topics = (event.payload['topics'] as List?)
              ?.map((t) => t.toString())
              .toList() ??
          [];
      state = topics;
    }
  }

  Future<void> _fetchTopicTree() async {
    await ref.read(engineProvider).send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'core',
            operation: BackendEndpoints.coreGetTopicTree,
            type: EngineOperationType.query,
          ),
        );
  }

  Future<void> createTag(String name) async {
    await ref.read(engineProvider).send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'core',
            operation: BackendEndpoints.coreTagCreate,
            type: EngineOperationType.command,
            payload: {'name': name},
          ),
        );
    if (!state.contains(name.toLowerCase())) {
      state = [...state, name.toLowerCase()]..sort();
    }
  }

  List<String> search(String query) {
    if (query.isEmpty) return state;
    final q = query.toLowerCase();
    return state.where((topic) => topic.contains(q)).toList();
  }

  int _nextRequestId() => ++_requestCounter;
}
