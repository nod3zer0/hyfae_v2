import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';

final redditPostActionProvider =
    NotifierProvider.autoDispose<RedditPostActionController, bool>(
      RedditPostActionController.new,
    );

class RedditPostActionController extends Notifier<bool> {
  int _requestId = 0;

  @override
  bool build() => false;

  Future<void> sendAction({
    required String postId,
    required String operation,
    int? rating,
    String? content,
    String? parentCommentId,
  }) async {
    state = true;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: ++_requestId,
              module: 'reddit',
              operation: operation,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'postId': postId,
                if (parentCommentId != null) 'parentCommentId': parentCommentId,
                if (rating != null) 'wotRating': rating,
                if (content != null) 'content': content,
              },
            ),
          );
    } finally {
      state = false;
    }
  }
}
