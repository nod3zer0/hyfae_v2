import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../wiki/wiki_anchors.dart';

/// One community note on a post (sketch-gaps ticket 01), as the post
/// card renders it: the author's current note, anchored to a span of
/// the post's prose when the author selected one. Mirrors
/// repository.CommunityNote on the wire.
class CommunityNoteView {
  const CommunityNoteView({
    required this.postId,
    required this.authorPubkey,
    required this.content,
    required this.anchor,
    required this.createdAt,
  });

  factory CommunityNoteView.fromWire(Map<String, Object?> m) {
    final Object? anchor = m['anchor'];
    return CommunityNoteView(
      postId: m['postId']?.toString() ?? '',
      authorPubkey: m['authorPubkey']?.toString() ?? '',
      content: m['content']?.toString() ?? '',
      anchor: anchor is Map
          ? WikiAnchor.fromWire(anchor.cast<String, Object?>())
          : null,
      createdAt:
          DateTime.fromMillisecondsSinceEpoch(1000 * (m['createdAt'] as int? ?? 0)),
    );
  }

  final String postId;
  final String authorPubkey;
  final String content;

  /// The note's text-span anchor into the post's prose; null on a
  /// whole-post note.
  final WikiAnchor? anchor;

  final DateTime createdAt;
}

/// The community notes shown inline on one post (sketch-gaps ticket
/// 01): every author's current note on the post, re-anchored against
/// the post's text the same way wiki notes re-anchor against a
/// revision (the shared _findAnchor ladder in wiki_anchors). Family-
/// keyed by post id; invalidated by the composer after a successful
/// write so the card re-renders with the new note.
final communityNotesProvider = NotifierProvider.autoDispose
    .family<CommunityNotesController, CommunityNotesState, String>(
  (String postId) => CommunityNotesController(postId),
);

class CommunityNotesState {
  const CommunityNotesState({
    this.notes = const <CommunityNoteView>[],
    this.loading = true,
  });

  final List<CommunityNoteView> notes;
  final bool loading;
}

class CommunityNotesController extends Notifier<CommunityNotesState> {
  CommunityNotesController(this.postId);

  final String postId;

  @override
  CommunityNotesState build() {
    unawaited(refresh());
    return const CommunityNotesState();
  }

  Future<void> refresh() async {
    // Refresh-generation guard (comment_thread_provider's rule): the
    // autoDispose provider can be torn down while the query is in
    // flight (screen popped mid-load), and a bare state= after dispose
    // throws UnmountedRefException. Also supersedes an in-flight
    // refresh with the latest one, so a slow older load never
    // overwrites a newer one's result.
    final generation = ++_refreshGeneration;
    try {
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.communityModule,
        operation: BackendEndpoints.communityList,
        payload: <String, Object?>{'postId': postId},
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final List<CommunityNoteView> notes =
          (payload['notes'] as List? ?? <Object>[])
              .whereType<Map>()
              .map((raw) => CommunityNoteView.fromWire(
                  raw.cast<String, Object?>()))
              .toList();
      state = CommunityNotesState(notes: notes, loading: false);
    } catch (_) {
      // Degrade to an empty note row, never a stuck spinner — the
      // author's own rating card's rule.
      if (!ref.mounted || generation != _refreshGeneration) return;
      state = const CommunityNotesState(loading: false);
    }
  }

  int _refreshGeneration = 0;

  /// Attaches (or replaces, by address — one note per person per
  /// post) this user's community note on the post. [anchor] carries
  /// the selected span when the composer opened from a selection.
  Future<void> create(String content, WikiAnchor? anchor) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.communityModule,
      operation: BackendEndpoints.communityCreate,
      payload: <String, Object?>{
        'postId': postId,
        'content': content,
        if (anchor != null) ...<String, Object?>{
          'quote': anchor.quote,
          'prefix': anchor.prefix,
          'suffix': anchor.suffix,
        },
      },
    );
    await refresh();
  }
}
