import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

final topicTreeProvider = NotifierProvider<TopicController, List<String>>(
  TopicController.new,
);

class TopicController extends Notifier<List<String>> {
  @override
  List<String> build() {
    _fetchTopicTree();
    return [];
  }

  Future<void> _fetchTopicTree() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: DateTime.now().millisecondsSinceEpoch,
        module: 'topic',
        operation: BackendEndpoints.coreGetTopicTree,
        type: EngineOperationType.query,
      ),
    );
    // Stub data for now
    state = [
      'tech',
      'tech/programming',
      'tech/programming/dart',
      'tech/programming/rust',
      'politics',
      'art',
    ];
  }

  List<String> search(String query) {
    if (query.isEmpty) return state;
    return state.where((topic) => topic.contains(query)).toList();
  }
}
