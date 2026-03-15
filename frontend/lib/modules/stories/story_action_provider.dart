import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

final storyActionProvider =
    NotifierProvider.autoDispose<StoryActionController, bool>(
      StoryActionController.new,
    );

class StoryActionController extends Notifier<bool> {
  int _requestId = 0;

  @override
  bool build() => false;

  Future<void> react({required String storyId, int? rating}) async {
    state = true;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: ++_requestId,
              module: 'stories',
              operation: BackendEndpoints.storyReact,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'storyId': storyId,
                if (rating != null) 'wotRating': rating,
              },
            ),
          );
    } finally {
      state = false;
    }
  }

  Future<void> reply({required String storyId, required String message}) async {
    state = true;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: ++_requestId,
              module: 'stories',
              operation: BackendEndpoints.storyReply,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'storyId': storyId,
                'message': message,
              },
            ),
          );
    } finally {
      state = false;
    }
  }
}
