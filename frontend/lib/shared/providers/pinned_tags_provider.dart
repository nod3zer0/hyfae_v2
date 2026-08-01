import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

const _pinnedTagPrefix = 'pinned_tag:';

final pinnedTagsProvider = NotifierProvider<PinnedTagsController, List<String>>(
  PinnedTagsController.new,
);

class PinnedTagsController extends Notifier<List<String>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestCounter = 0;

  @override
  List<String> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    _loadPinnedTags();
    return [];
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'core') return;
    if (event.operation == BackendEndpoints.coreConfigGetPrefix &&
        event.type == 'result') {
      final items = event.payload['items'] as List? ?? [];
      final tags = <String>[];
      for (final item in items) {
        if (item is Map) {
          final key = item['key']?.toString() ?? '';
          if (key.startsWith(_pinnedTagPrefix)) {
            tags.add(key.substring(_pinnedTagPrefix.length));
          }
        }
      }
      state = tags;
    }
  }

  Future<void> _loadPinnedTags() async {
    await ref.read(engineProvider).send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'core',
            operation: BackendEndpoints.coreConfigGetPrefix,
            type: EngineOperationType.query,
            payload: {'prefix': _pinnedTagPrefix},
          ),
        );
  }

  Future<void> pinTag(String tag) async {
    if (state.contains(tag)) return;
    state = [...state, tag];
    await ref.read(engineProvider).send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'core',
            operation: BackendEndpoints.coreConfigSet,
            type: EngineOperationType.command,
            payload: {'key': '$_pinnedTagPrefix$tag', 'value': '1'},
          ),
        );
  }

  Future<void> unpinTag(String tag) async {
    state = state.where((t) => t != tag).toList();
    await ref.read(engineProvider).send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'core',
            operation: BackendEndpoints.coreConfigSet,
            type: EngineOperationType.command,
            payload: {'key': '$_pinnedTagPrefix$tag', 'value': ''},
          ),
        );
  }

  int _nextRequestId() => ++_requestCounter;
}
