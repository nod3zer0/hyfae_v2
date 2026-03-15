import 'package:frontend/src/core/contracts/backend_contracts.dart';

class CreateWikiContextArticleRequest extends EngineRequest {
  CreateWikiContextArticleRequest({
    required String boundPostId,
    required String title,
    required String content,
  }) : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'wiki',
          operation: 'create_wiki_from_post',
          type: EngineOperationType.command,
          payload: {
            'eventId': boundPostId,
            'title': title,
            'content': content,
            'anonymous': true,
          },
        );
}

class AttachWikiContextRequest extends EngineRequest {
  AttachWikiContextRequest({
    required String postId,
    required String articleId,
  }) : super(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'post',
          operation: 'attach_wiki_context',
          type: EngineOperationType.command,
          payload: {
            'postId': postId,
            'articleId': articleId,
          },
        );
}
