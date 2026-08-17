import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One comment on some root event (a wiki merge request today; any future event
/// tomorrow - see pkg/comment). [parentEventId] equals [rootEventId] for a top-level
/// comment.
class ThreadComment {
  const ThreadComment({
    required this.eventId,
    required this.parentEventId,
    required this.authorPub,
    required this.authorNickname,
    required this.content,
    required this.createdAt,
  });

  final String eventId;
  final String parentEventId;
  final String authorPub;
  final String authorNickname;
  final String content;
  final DateTime createdAt;
}

/// Identifies a comment thread's root - the generic primitive doesn't assume a wiki
/// merge request specifically, any (eventId, kind, authorPub) triple works.
class CommentRoot {
  const CommentRoot({required this.eventId, required this.kind, required this.authorPub});

  final String eventId;
  final int kind;
  final String authorPub;
}

final commentThreadProvider = NotifierProvider.autoDispose
    .family<CommentThreadController, List<ThreadComment>, CommentRoot>(
  (CommentRoot root) => CommentThreadController(root),
);

class CommentThreadController extends Notifier<List<ThreadComment>> {
  CommentThreadController(this.root);

  final CommentRoot root;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<ThreadComment> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(refresh());
    return const <ThreadComment>[];
  }

  Future<void> refresh() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'comment',
        operation: BackendEndpoints.commentList,
        type: EngineOperationType.query,
        payload: {'rootEventId': root.eventId},
      ),
    );
  }

  /// Posts a top-level comment ([parentEventId] omitted) or a threaded reply.
  Future<void> post(String content, {String? parentEventId}) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'comment',
      operation: BackendEndpoints.commentAdd,
      payload: {
        'rootEventId': root.eventId,
        'rootKind': root.kind,
        'rootAuthorPub': root.authorPub,
        if (parentEventId != null) 'parentEventId': parentEventId,
        'content': content,
      },
    );
    await refresh();
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'comment') return;

    if (event.operation == 'comment.new') {
      if (event.payload['rootEventId']?.toString() == root.eventId) {
        unawaited(refresh());
      }
      return;
    }
    if (event.operation != BackendEndpoints.commentList || event.type != 'result') {
      return;
    }
    final Object? items = event.payload['items'];
    if (items is! List) return;
    state = items.whereType<Map>().map((Map item) {
      final Map<String, Object?> m = item.cast<String, Object?>();
      return ThreadComment(
        eventId: m['eventId']?.toString() ?? '',
        parentEventId: m['parentEventId']?.toString() ?? '',
        authorPub: m['authorPub']?.toString() ?? '',
        authorNickname: m['authorNickname']?.toString() ?? 'anon',
        content: m['content']?.toString() ?? '',
        createdAt: DateTime.tryParse(m['createdAt']?.toString() ?? '') ?? DateTime.now(),
      );
    }).toList(growable: false);
  }
}
