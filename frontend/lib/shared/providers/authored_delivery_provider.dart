import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/post.dart';
import '../models/profile.dart';
import '../models/serializers/post_serializer.dart';
import '../services/post_pin_service.dart';
import '../services/sync_service.dart';

enum AuthoredActionKind { post, comment, boost, quote }

enum AuthoredDeliveryStatus { sending, sent, failed, retrying }

@immutable
class AuthoredMutationResult {
  const AuthoredMutationResult({this.post, required this.published});

  final Post? post;
  final bool published;
}

@immutable
class AuthoredAction {
  const AuthoredAction({
    required this.id,
    required this.kind,
    required this.status,
    this.post,
    this.targetId,
    this.rootId,
    this.baseTargetCount = 0,
    this.error,
  });

  final String id;
  final AuthoredActionKind kind;
  final AuthoredDeliveryStatus status;

  /// The optimistic draft first, then the signed note returned by the engine.
  /// Null for a plain boost, which changes the target rather than adding a post.
  final Post? post;
  final String? targetId;
  final String? rootId;
  final int baseTargetCount;
  final String? error;

  AuthoredAction copyWith({
    AuthoredDeliveryStatus? status,
    Post? post,
    String? error,
    bool clearError = false,
  }) {
    return AuthoredAction(
      id: id,
      kind: kind,
      status: status ?? this.status,
      post: post ?? this.post,
      targetId: targetId,
      rootId: rootId,
      baseTargetCount: baseTargetCount,
      error: clearError ? null : error ?? this.error,
    );
  }
}

typedef _AuthoredOperation = Future<AuthoredMutationResult> Function();

final authoredDeliveryProvider =
    NotifierProvider<AuthoredDeliveryController, Map<String, AuthoredAction>>(
      AuthoredDeliveryController.new,
    );

/// Session-local authored work. A draft is visible before the first engine
/// await; completion reconciles it with the signed note. Once that note exists,
/// retry republishes its exact event instead of creating a duplicate.
class AuthoredDeliveryController extends Notifier<Map<String, AuthoredAction>> {
  final Map<String, _AuthoredOperation> _operations =
      <String, _AuthoredOperation>{};
  int _sequence = 0;

  @override
  Map<String, AuthoredAction> build() {
    ref.onDispose(_operations.clear);
    return const <String, AuthoredAction>{};
  }

  String _localId() =>
      'local-${DateTime.now().microsecondsSinceEpoch}-${_sequence++}';

  Profile _self() => Profile(
    pubkey: ref.read(identityProvider).value?['pubkey']?.toString() ?? '',
  );

  Future<AuthoredAction> publishPost({
    required String content,
    List<String> tags = const <String>[],
    List<MediaAttachment> media = const <MediaAttachment>[],
    List<String> contentWarnings = const <String>[],
    String? mentionsPostId,
    List<String> mentionPubkeys = const <String>[],
    String? lang,
    String? translateOf,
    String? geohash,
    String? eventId,
    String? eventCoordinate,
    String? quoteId,
    bool quoteAction = false,
    int baseTargetCount = 0,
  }) {
    final String localId = _localId();
    final draft = Post(
      id: localId,
      author: _self(),
      content: content,
      timestamp: DateTime.now().toUtc(),
      media: media,
      tags: tags,
      contentWarnings: contentWarnings,
      parentId: null,
      quoteId: quoteId,
      lang: lang,
      geohash: geohash ?? '',
      eventCoordinate: eventCoordinate,
    );
    Map<String, Object?>? persistedNote;

    return _start(
      AuthoredAction(
        id: localId,
        kind: quoteAction ? AuthoredActionKind.quote : AuthoredActionKind.post,
        status: AuthoredDeliveryStatus.sending,
        post: draft,
        targetId: quoteId,
        baseTargetCount: baseTargetCount,
      ),
      () async {
        final String? persistedId = persistedNote?['ID']?.toString();
        if (persistedId != null && persistedId.isNotEmpty) {
          final published = await _republish(persistedId);
          return AuthoredMutationResult(
            post: PostSerializer.fromNote(persistedNote!),
            published: published,
          );
        }

        final EngineEvent event = await ref
            .read(engineProvider)
            .request(
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postCreate,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'content': content,
                if (tags.isNotEmpty) 'tags': tags,
                if (media.isNotEmpty)
                  'media': media
                      .map((attachment) => attachment.toJson())
                      .toList(growable: false),
                if (contentWarnings.isNotEmpty)
                  'contentWarnings': contentWarnings,
                if (mentionsPostId?.isNotEmpty == true)
                  'mentionsPostId': mentionsPostId,
                if (mentionPubkeys.isNotEmpty) 'mentionPubkeys': mentionPubkeys,
                if (translateOf?.isNotEmpty == true) 'translateOf': translateOf,
                if (geohash?.isNotEmpty == true) 'g': geohash,
                if (eventId?.isNotEmpty == true) 'eventId': eventId,
                if (lang?.isNotEmpty == true) 'lang': lang,
                if (quoteId?.isNotEmpty == true) 'quoteId': quoteId,
              },
              timeout: const Duration(seconds: 10),
            );
        _throwOnError(event, 'create failed');
        final Object? note = event.payload['note'];
        if (note is Map) {
          persistedNote = note.cast<String, Object?>();
          await _recordOutbox(persistedNote!);
          return AuthoredMutationResult(
            post: PostSerializer.fromNote(persistedNote!),
            published: event.payload['published'] == true,
          );
        }
        return AuthoredMutationResult(
          post: draft,
          published: event.payload['published'] == true,
        );
      },
    );
  }

  Future<AuthoredAction> publishComment({
    required String rootId,
    required String parentId,
    required String content,
    List<MediaAttachment> media = const <MediaAttachment>[],
    List<String> mentionPubkeys = const <String>[],
    double? agreement,
    double? quality,
    int baseTargetCount = 0,
  }) {
    final String localId = _localId();
    final draft = Post(
      id: localId,
      author: _self(),
      content: content,
      timestamp: DateTime.now().toUtc(),
      media: media,
      parentId: parentId,
    );
    Map<String, Object?>? persistedNote;

    return _start(
      AuthoredAction(
        id: localId,
        kind: AuthoredActionKind.comment,
        status: AuthoredDeliveryStatus.sending,
        post: draft,
        targetId: rootId,
        rootId: rootId,
        baseTargetCount: baseTargetCount,
      ),
      () async {
        final String? persistedId = persistedNote?['ID']?.toString();
        if (persistedId != null && persistedId.isNotEmpty) {
          final published = await _republish(persistedId);
          return AuthoredMutationResult(
            post: PostSerializer.fromNote(persistedNote!),
            published: published,
          );
        }

        final EngineEvent event = await ref
            .read(engineProvider)
            .request(
              module: BackendEndpoints.commentModule,
              operation: BackendEndpoints.commentCreate,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'rootId': rootId,
                'parentId': parentId,
                'content': content,
                if (media.isNotEmpty)
                  'media': media
                      .map((attachment) => attachment.toJson())
                      .toList(growable: false),
                if (mentionPubkeys.isNotEmpty) 'mentionPubkeys': mentionPubkeys,
                if (agreement != null) 'agreement': agreement,
                if (quality != null) 'quality': quality,
              },
              timeout: const Duration(seconds: 10),
            );
        _throwOnError(event, 'comment failed');
        final Object? comment = event.payload['comment'];
        if (comment is Map) {
          persistedNote = comment.cast<String, Object?>();
          await _recordOutbox(persistedNote!);
          return AuthoredMutationResult(
            post: PostSerializer.fromNote(persistedNote!),
            published: event.payload['published'] == true,
          );
        }
        return AuthoredMutationResult(
          post: draft,
          published: event.payload['published'] == true,
        );
      },
    );
  }

  Future<AuthoredAction> boost({
    required Post target,
    int baseTargetCount = 0,
  }) {
    final String localId = _localId();
    String? repostEventId;
    return _start(
      AuthoredAction(
        id: localId,
        kind: AuthoredActionKind.boost,
        status: AuthoredDeliveryStatus.sending,
        targetId: target.id,
        baseTargetCount: baseTargetCount,
      ),
      () async {
        if (repostEventId != null) {
          return AuthoredMutationResult(
            published: await _republish(repostEventId!),
          );
        }
        await ensurePostHeld(ref.read(engineProvider), target.id);
        final EngineEvent event = await ref
            .read(engineProvider)
            .request(
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postRepost,
              type: EngineOperationType.command,
              payload: <String, Object?>{'postId': target.id},
              timeout: const Duration(seconds: 10),
            );
        _throwOnError(event, 'repost failed');
        final Object? repost = event.payload['repost'];
        if (repost is Map) {
          repostEventId = repost['repostEventId']?.toString();
        }
        return AuthoredMutationResult(
          published: event.payload['published'] == true,
        );
      },
    );
  }

  Future<AuthoredAction> _start(
    AuthoredAction action,
    _AuthoredOperation operation,
  ) {
    _operations[action.id] = operation;
    state = <String, AuthoredAction>{...state, action.id: action};
    return _run(action.id);
  }

  Future<AuthoredAction?> retry(String id) {
    final AuthoredAction? action = state[id];
    if (action == null) return Future<AuthoredAction?>.value();
    if (action.status == AuthoredDeliveryStatus.sending ||
        action.status == AuthoredDeliveryStatus.retrying ||
        action.status == AuthoredDeliveryStatus.sent) {
      return Future<AuthoredAction?>.value(action);
    }
    return _run(id, retry: true);
  }

  Future<AuthoredAction> _run(String id, {bool retry = false}) async {
    final AuthoredAction initial = state[id]!;
    if (retry) {
      state = <String, AuthoredAction>{
        ...state,
        id: initial.copyWith(
          status: AuthoredDeliveryStatus.retrying,
          clearError: true,
        ),
      };
    }
    try {
      final AuthoredMutationResult result = await _operations[id]!();
      final AuthoredAction current = state[id]!;
      final bool published = result.published;
      final AuthoredAction completed = current.copyWith(
        status: published
            ? AuthoredDeliveryStatus.sent
            : AuthoredDeliveryStatus.failed,
        post: result.post,
        error: published ? null : 'publication failed',
        clearError: published,
      );
      state = <String, AuthoredAction>{...state, id: completed};
      return completed;
    } catch (error) {
      final AuthoredAction current = state[id]!;
      final AuthoredAction failed = current.copyWith(
        status: AuthoredDeliveryStatus.failed,
        error: error.toString(),
      );
      state = <String, AuthoredAction>{...state, id: failed};
      return failed;
    }
  }

  Future<bool> _republish(String noteId) async {
    final EngineEvent event = await ref
        .read(engineProvider)
        .request(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postRepublish,
          type: EngineOperationType.command,
          payload: <String, Object?>{'noteId': noteId},
          timeout: const Duration(seconds: 10),
        );
    _throwOnError(event, 'republish failed');
    return event.payload['published'] == true;
  }

  Future<void> _recordOutbox(Map<String, Object?> note) async {
    try {
      await SyncService.outbox(ref.read(engineProvider), note);
    } catch (error) {
      debugPrint('authored outbox sync failed: $error');
    }
  }

  static void _throwOnError(EngineEvent event, String fallback) {
    if (event.type == 'error') {
      throw Exception(event.payload['message'] ?? fallback);
    }
  }
}

AuthoredAction? authoredActionForPost(
  Map<String, AuthoredAction> actions,
  String postId,
) {
  AuthoredAction? found;
  for (final AuthoredAction action in actions.values) {
    if (action.post?.id == postId) found = action;
  }
  return found;
}

AuthoredAction? authoredActionForTarget(
  Map<String, AuthoredAction> actions,
  String targetId,
) {
  AuthoredAction? found;
  for (final AuthoredAction action in actions.values) {
    if (action.targetId == targetId) found = action;
  }
  return found;
}

int authoredRepostCount(
  int held,
  Map<String, AuthoredAction> actions,
  String targetId,
) {
  var count = held;
  for (final AuthoredAction action in actions.values) {
    if (action.targetId != targetId ||
        (action.kind != AuthoredActionKind.boost &&
            action.kind != AuthoredActionKind.quote)) {
      continue;
    }
    final optimistic = action.baseTargetCount + 1;
    if (optimistic > count) count = optimistic;
  }
  return count;
}

int authoredReplyCount(
  int held,
  Map<String, AuthoredAction> actions,
  String rootId,
) {
  var count = held;
  for (final AuthoredAction action in actions.values) {
    if (action.kind != AuthoredActionKind.comment || action.rootId != rootId) {
      continue;
    }
    final optimistic = action.baseTargetCount + 1;
    if (optimistic > count) count = optimistic;
  }
  return count;
}

/// Prepends authored rows not already present by signed ID. The backend row
/// wins after reconciliation, preserving its fresher engagement fields.
List<Post> mergeAuthoredPosts(List<Post> held, Iterable<Post> authored) {
  final List<Post> additions = authored
      .where((candidate) => held.every((post) => post.id != candidate.id))
      .toList(growable: false);
  if (additions.isEmpty) return held;
  additions.sort((a, b) => b.timestamp.compareTo(a.timestamp));
  return <Post>[...additions, ...held];
}
