import 'package:frontend/src/core/contracts/backend_contracts.dart';

class GetWikiSearchRequest extends EngineRequest {
  GetWikiSearchRequest({required String query})
      : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'wiki',
          operation: 'get_wiki_search',
          type: EngineOperationType.query,
          payload: {'query': query},
        );
}

class CreateWikiFromPostRequest extends EngineRequest {
  CreateWikiFromPostRequest({
    required String eventId,
    required String title,
    required String content,
  }) : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'wiki',
          operation: 'create_wiki_from_post',
          type: EngineOperationType.command,
          payload: {
            'eventId': eventId,
            'title': title,
            'content': content,
          },
        );
}

class GetTopicTreeRequest extends EngineRequest {
  GetTopicTreeRequest()
      : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'topic',
          operation: 'get_topic_tree',
          type: EngineOperationType.query,
          payload: {},
        );
}

class GetWikiVersionsRequest extends EngineRequest {
  GetWikiVersionsRequest({required String dTag})
      : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'wiki',
          operation: 'get_wiki_versions',
          type: EngineOperationType.query,
          payload: {'dTag': dTag},
        );
}

class AcceptWikiVersionRequest extends EngineRequest {
  AcceptWikiVersionRequest({
    required String authorPub,
    required String dTag,
    required int score,
  }) : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'wiki',
          operation: 'accept_wiki_version',
          type: EngineOperationType.command,
          payload: {
            'authorPub': authorPub,
            'dTag': dTag,
            'score': score,
          },
        );
}

class AddContextRequest extends EngineRequest {
  AddContextRequest({
    required String targetId,
    required String content,
    required int? rating,
  }) : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'post',
          operation: 'add_context',
          type: EngineOperationType.command,
          payload: {
            'targetId': targetId,
            'content': content,
            'rating': rating,
          },
        );
}
