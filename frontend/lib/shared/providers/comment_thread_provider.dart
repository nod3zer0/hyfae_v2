import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine_provider.dart';
import '../models/post.dart';
import 'authored_delivery_provider.dart';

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
  const CommentRoot({
    required this.eventId,
    required this.kind,
    required this.authorPub,
  });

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
  List<ThreadComment> _remoteComments = const <ThreadComment>[];

  @override
  List<ThreadComment> build() {
    ref.listen(authoredDeliveryProvider, (_, _) => _mergeAuthored());
    unawaited(refresh());
    return _withAuthored(ref.read(authoredDeliveryProvider));
  }

  void _mergeAuthored() {
    if (ref.mounted) state = _withAuthored(ref.read(authoredDeliveryProvider));
  }

  List<ThreadComment> _withAuthored(Map<String, AuthoredAction> actions) {
    final additions = actions.values
        .where(
          (action) =>
              action.kind == AuthoredActionKind.comment &&
              action.rootId == root.eventId &&
              action.post != null &&
              _remoteComments.every(
                (comment) => comment.eventId != action.post!.id,
              ),
        )
        .map((action) => action.post!)
        .toList(growable: false);
    if (additions.isEmpty) return _remoteComments;
    additions.sort((a, b) => b.timestamp.compareTo(a.timestamp));
    return <ThreadComment>[
      for (final post in additions) _threadComment(post),
      ..._remoteComments,
    ];
  }

  ThreadComment _threadComment(Post post) => ThreadComment(
    eventId: post.id,
    parentEventId: post.parentId ?? root.eventId,
    authorPub: post.author.pubkey,
    authorNickname: post.author.nickname ?? post.author.pubkey,
    content: post.content,
    createdAt: post.timestamp,
  );

  Future<void> refresh() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.commentModule,
            operation: BackendEndpoints.commentList,
            payload: {'rootId': root.eventId},
            // Boot-window congestion: the read re-issues idempotently.
            retries: 2,
          );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final Object? items = payload['comments'];
      if (items is! List) return;
      _remoteComments = items
          .whereType<Map>()
          .map(_noteToComment)
          .toList(growable: false);
      state = _withAuthored(ref.read(authoredDeliveryProvider));
    } catch (_) {
      // The thread's empty list is the honest degrade; the composer's
      // own error surfacing (commentPostFailed) covers the failure a
      // user can act on.
    }
  }

  /// Posts a top-level comment or threaded reply. The returned future keeps
  /// the old await-and-refresh contract for callers that want it; UI composers
  /// may leave it unawaited because the optimistic row is already in state.
  Future<void> post(String content, {String? parentEventId}) {
    final parentId = parentEventId ?? root.eventId;
    final completion = ref
        .read(authoredDeliveryProvider.notifier)
        .publishComment(
          rootId: root.eventId,
          parentId: parentId,
          content: content,
          baseTargetCount: _remoteComments
              .where((comment) => comment.parentEventId == root.eventId)
              .length,
        );
    return completion.then((_) => refresh());
  }

  /// Maps one v3 network.Note (comment.list's payload rows) into a
  /// ThreadComment. network.Note serializes with Go's default field names on
  /// the wire; a comment's parent lives under ReplyTo.ID and a top-level
  /// comment's ReplyTo points at the root itself, matching ThreadComment's
  /// own convention.
  static ThreadComment _noteToComment(Map item) {
    final Map<String, Object?> m = item.cast<String, Object?>();
    final Object? replyTo = m['ReplyTo'];
    final Map<String, Object?> reply = replyTo is Map
        ? replyTo.cast<String, Object?>()
        : const <String, Object?>{};
    final Object? author = m['Author'];
    final Map<String, Object?> authorMap = author is Map
        ? author.cast<String, Object?>()
        : const <String, Object?>{};
    final Object? node = authorMap['Node'];
    final Map<String, Object?> nodeMap = node is Map
        ? node.cast<String, Object?>()
        : const <String, Object?>{};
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
