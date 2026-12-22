import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/services/sync_service.dart';
import '../../shared/models/post.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// The post mutations the old All-feed controller used to host
/// (materialized-pools spec, owner decision 2026-12-02: the All surface
/// is removed, so its provider dies and the generic post ops it carried
/// re-home here — they are post writes, not feed reads).
///
/// Both helpers take the engine directly rather than a [WidgetRef]: the
/// call sites (always inside a ConsumerWidget) pass `ref.read(engineProvider)`
/// and supply their own feedback path.

/// Deletes one of the user's own posts (post-lifecycle ticket 02):
/// post.delete signs and publishes a NIP-09 kind:5 naming the post and
/// removes it (plus its held comment tree) locally. Returns whether the
/// engine applied the delete — false propagates a non-own-post or
/// unheld-id error to the caller, which shows the failure snackbar.
Future<bool> deletePostById({
  required HyfaeEngine engine,
  required String postId,
}) async {
  try {
    // EngineHelper owns the subscription lifecycle: a hand-rolled
    // firstWhere().timeout() leaves its predicate listener attached to
    // the broadcast stream forever when a response never arrives.
    final EngineEvent event = await engine.request(
      module: BackendEndpoints.postModule,
      operation: BackendEndpoints.postDelete,
      type: EngineOperationType.command,
      payload: <String, Object?>{'id': postId},
      timeout: const Duration(seconds: 10),
    );
    return event.type != 'error';
  } on TimeoutException {
    return false;
  }
}

/// Creates a post and returns its created id — the id the composer
/// needs to chain compose-time translations (i18n ticket 10): each
/// subsequent version's translateOf points at the previous one's id.
/// Null when the create result did not carry a note (the local-first
/// path answers a local placeholder id, so callers without a wire
/// answer can still chain locally).
///
/// Throws on a failed create: the caller surfaces the error (returning
/// a non-null id here made every failure invisible — the caller treated
/// any non-null id as success and popped the composer).
Future<String?> createPostNow({
  required HyfaeEngine engine,
  required String content,
  List<String>? tags,
  List<MediaAttachment>? media,
  List<String>? contentWarnings,
  String? mentionsPostId,
  List<String>? mentionPubkeys,
  String? lang,
  String? translateOf,
  String? geohash,
  String? eventId,

  /// Not a thread parent: an editing/translation preserves the source's
  /// NIP-18 q target independently of its own edition link.
  String? quoteId,
  String? localId,
}) async {
  final EngineEvent event = await engine.request(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postCreate,
    type: EngineOperationType.command,
    payload: <String, Object?>{
      'content': content,
      if (tags != null && tags.isNotEmpty) 'tags': tags,
      if (media != null && media.isNotEmpty)
        'media': media.map((m) => m.toJson()).toList(),
      if (contentWarnings != null && contentWarnings.isNotEmpty)
        'contentWarnings': contentWarnings,
      if (mentionsPostId != null && mentionsPostId.isNotEmpty)
        'mentionsPostId': mentionsPostId,
      if (mentionPubkeys != null && mentionPubkeys.isNotEmpty)
        'mentionPubkeys': mentionPubkeys,
      if (translateOf != null && translateOf.isNotEmpty)
        'translateOf': translateOf,
      if (geohash != null && geohash.isNotEmpty) 'g': geohash,
      if (eventId != null && eventId.isNotEmpty) 'eventId': eventId,
      if (lang != null && lang.isNotEmpty) 'lang': lang,
      if (quoteId != null && quoteId.isNotEmpty) 'quoteId': quoteId,
    },
    timeout: const Duration(seconds: 10),
  );
  if (event.type == 'error') {
    throw Exception(event.payload['message'] ?? 'create failed');
  }
  // CreateResponse on the wire: {"note": {"ID": ...}, ...}. The note's
  // id chains the next translation.
  final Object? note = event.payload['note'];
  if (note is Map && note['ID'] is String) {
    try {
      await SyncService.outbox(engine, note);
    } catch (error) {
      debugPrint('post outbox sync failed: $error');
    }
    return note['ID'] as String;
  }
  return localId;
}

/// The compose flow's local placeholder id (the optimistic post the
/// feed shows until the wire note reconciles it).
String localPostId() => 'local-${DateTime.now().microsecondsSinceEpoch}';
