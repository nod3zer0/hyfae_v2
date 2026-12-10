import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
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
///
/// The v3 engine emits no push events (ticket 32 tracks a resync mechanism),
/// so the old `comment.new` subscription is gone — the thread only refreshes
/// when [refresh] runs (on build and after [post]).
class CommentThreadController extends Notifier<List<ThreadComment>> {
  CommentThreadController(this.root);

  final CommentRoot root;

  // The notification controller's own rules (its _refresh doc): the
  // generation counter drops a stale refresh's write (an out-of-order
  // response must not overwrite a newer one), and ref.mounted guards
  // the state write on the other side of the await (an autoDispose
  // family that disposes mid-flight turns a bare state= into
  // Riverpod's unmounted-ref error, an unhandled async throw).
  int _refreshGeneration = 0;

  @override
  List<ThreadComment> build() {
    unawaited(refresh());
    return const <ThreadComment>[];
  }

  Future<void> refresh() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentList,
        payload: {'rootId': root.eventId},
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final Object? items = payload['comments'];
      if (items is! List) return;
      state = items.whereType<Map>().map(_noteToComment).toList(growable: false);
    } catch (_) {
      // The thread's empty list is the honest degrade; the composer's
      // own error surfacing (commentPostFailed) covers the failure a
      // user can act on.
    }
  }

  /// Posts a top-level comment ([parentEventId] omitted) or a threaded reply.
  Future<void> post(String content, {String? parentEventId}) async {
    await ref.read(engineProvider).command(
      module: BackendEndpoints.commentModule,
      operation: BackendEndpoints.commentCreate,
      payload: {
        'rootId': root.eventId,
        if (parentEventId != null) 'parentId': parentEventId,
        'content': content,
      },
    );
    await refresh();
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
