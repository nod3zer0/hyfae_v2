import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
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

/// Thread controller, backed by the v3 comment module (comment.create /
/// comment.list); see pkg/v3/modules/comment for the wire shape this mirrors.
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
        operation: 'list',
        type: EngineOperationType.query,
        payload: {'rootId': root.eventId},
      ),
    );
  }

  /// Posts a top-level comment ([parentEventId] omitted) or a threaded reply.
  Future<void> post(String content, {String? parentEventId}) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'comment',
      operation: 'create',
      payload: {
        'rootId': root.eventId,
        if (parentEventId != null) 'parentId': parentEventId,
        'content': content,
      },
    );
    await refresh();
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'comment') return;

    if (event.operation == 'list' && event.type == 'result') {
      final Object? items = event.payload['comments'];
      if (items is! List) return;
      state = items.whereType<Map>().map(_noteToComment).toList(growable: false);
      return;
    }
    if (event.operation == 'comment.new') {
      if (event.payload['rootId']?.toString() == root.eventId) {
        unawaited(refresh());
      }
    }
  }

  /// Maps one v3 network.Note (comment.list's payload rows) into a
  /// ThreadComment. network.Note serializes with Go's default field names on
  /// the wire; a comment's parent lives under ReplyTo.ID and a top-level
  /// comment's ReplyTo points at the root itself, matching ThreadComment's
  /// own convention.
  static ThreadComment _noteToComment(Map item) {
    final Map<String, Object?> m = item.cast<String, Object?>();
    final Object? replyTo = m['ReplyTo'];
    final Map<String, Object?> reply =
        replyTo is Map ? replyTo.cast<String, Object?>() : const <String, Object?>{};
    final Object? author = m['Author'];
    final Map<String, Object?> authorMap =
        author is Map ? author.cast<String, Object?>() : const <String, Object?>{};
    final Object? node = authorMap['Node'];
    final Map<String, Object?> nodeMap =
        node is Map ? node.cast<String, Object?>() : const <String, Object?>{};
    final String pub = nodeMap['Pubkey']?.toString() ?? '';
    return ThreadComment(
      eventId: m['ID']?.toString() ?? '',
      parentEventId: reply['ID']?.toString() ?? '',
      authorPub: pub,
      authorNickname: pub.isEmpty ? 'anon' : pub,
      content: m['Content']?.toString() ?? '',
      createdAt:
          DateTime.tryParse(m['Timestamp']?.toString() ?? '') ?? DateTime.now(),
    );
  }
}
