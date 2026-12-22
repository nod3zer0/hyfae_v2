import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/local_event.dart';
import '../models/post.dart';
import '../models/serializers/post_serializer.dart';
import 'session_data_cache.dart';

/// The saved-posts surface (pins-and-saves ticket 02): the local
/// custodianship the save affordance writes and the Saved screen reads.
/// Saves are pins - the backend keeps them against author deletions
/// through the deletion-ask flow - and this list is strictly local
/// state, this node's store, this user's verdict.
final savedPostsProvider =
    NotifierProvider.autoDispose<
      SavedPostsController,
      AsyncValue<List<Object>>
    >(SavedPostsController.new);

class SavedPostsController extends SessionQueryController<List<Object>> {
  @override
  Object get cacheKey => 'saved-posts';

  @override
  Future<List<Object>> fetch() async {
    final engine = ref.read(engineProvider);
    final payload = await engine.query(
      module: BackendEndpoints.postModule,
      operation: BackendEndpoints.postSavedList,
      retries: 2,
    );
    final notes = payload['notes'] as List? ?? const [];
    return <Object>[
      for (final note in notes)
        if (note is Map)
          (note['Kind'] == 31923
              ? LocalEvent.fromNote(Map<String, Object?>.from(note))
              : PostSerializer.fromNote(Map<String, Object?>.from(note))),
    ];
  }
}

/// One author's held posts and comments - the evidence picker's list
/// (pins-and-saves ticket 03): the rows this node actually holds, each
/// kind capped backend-side. Both legs deserialize through the note
/// serializer; either may be empty.
final personContentProvider = FutureProvider.autoDispose
    .family<({List<Post> posts, List<Post> comments}), String>((
      ref,
      pubkey,
    ) async {
      final engine = ref.watch(engineProvider);
      final payload = await engine.query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postPersonContent,
        payload: <String, Object?>{'pubkey': pubkey},
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      List<Post> rows(Object? raw) => <Post>[
        for (final note in (raw as List? ?? const []))
          if (note is Map)
            PostSerializer.fromNote(Map<String, Object?>.from(note)),
      ];
      return (
        posts: rows(payload['posts']),
        comments: rows(payload['comments']),
      );
    });

/// One note's pin state for the card's affordance: saved, and whether
/// an evidence pin also stands (the moderation flow owns that half).
final postPinStateProvider = FutureProvider.autoDispose
    .family<({bool saved, bool evidence}), String>((ref, noteId) async {
      final engine = ref.watch(engineProvider);
      final payload = await engine.query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postPinState,
        payload: <String, Object?>{'noteId': noteId},
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      return (
        saved: payload['saved'] as bool? ?? false,
        evidence: payload['evidence'] as bool? ?? false,
      );
    });

/// Saves one post (scope save, owner = self). The caller invalidates
/// [savedPostsProvider] and [postPinStateProvider] on success.
Future<void> savePost(HyfaeEngine engine, {required String noteId}) {
  return engine.command(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postPinNote,
    payload: <String, Object?>{'noteId': noteId, 'scope': 'save'},
  );
}

/// Unsaves one post.
Future<void> unsavePost(HyfaeEngine engine, {required String noteId}) {
  return engine.command(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postUnpinNote,
    payload: <String, Object?>{'noteId': noteId, 'scope': 'save'},
  );
}

/// Pins one note as flagged evidence (the evidence picker's fan-out
/// write; pins-and-saves ticket 03).
Future<void> pinEvidence(
  HyfaeEngine engine, {
  required String noteId,
  required String value,
}) {
  return engine.command(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postPinNote,
    payload: <String, Object?>{
      'noteId': noteId,
      'scope': 'evidence',
      'value': value,
    },
  );
}

/// Unpins every evidence pin one flag value owns - the person-flag
/// retraction's unpin-all leg.
Future<void> unpinEvidence(HyfaeEngine engine, {required String value}) {
  return engine.command(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postUnpinNote,
    payload: <String, Object?>{'scope': 'evidence', 'value': value},
  );
}

/// Answers one held deletion ask: keep stamps the pin kept (the row
/// stays held and served), delete removes the note and stamps the
/// tombstone. The notification centre's ask rows call this.
Future<void> answerDeletionAsk(
  HyfaeEngine engine, {
  required String noteId,
  required String answer,
}) {
  return engine.command(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postAnswerDeletionAsk,
    payload: <String, Object?>{'noteId': noteId, 'answer': answer},
  );
}
