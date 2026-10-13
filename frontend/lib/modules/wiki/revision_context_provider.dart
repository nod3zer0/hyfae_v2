import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'wiki_anchors.dart';
import 'wiki_providers.dart';

/// Anchored context notes for one wiki revision (ui-rework ticket 04).
///
/// Reads the comment thread rooted at the revision event (ADR 0019's
/// "discuss any event" — the backend comment module resolves revision
/// roots through the wiki store) and re-anchors each note against the
/// revision the reader is viewing. Stale notes (quote gone) are carried
/// alongside, not dropped — the reading surface parks them visibly.
final revisionContextProvider = NotifierProvider.autoDispose
    .family<RevisionContextController, RevisionContextState, WikiArticleRef>(
  (WikiArticleRef article) => RevisionContextController(article),
);

class RevisionContextState {
  const RevisionContextState({
    this.notes = const <AnchoredNote>[],
    this.loading = true,
    this.error,
  });

  final List<AnchoredNote> notes;
  final bool loading;
  final String? error;

  RevisionContextState copyWith({
    List<AnchoredNote>? notes,
    bool? loading,
    String? error,
  }) {
    return RevisionContextState(
      notes: notes ?? this.notes,
      loading: loading ?? this.loading,
      error: error,
    );
  }
}

class RevisionContextController extends Notifier<RevisionContextState> {
  RevisionContextController(this.article);

  final WikiArticleRef article;

  @override
  RevisionContextState build() {
    // The notes are always anchored against what is rendered: watch the
    // article state, so a version switch (subjective view, pinning) swaps
    // the note thread to the newly selected revision automatically.
    ref.listen(wikiArticleProvider(article), (WikiArticleState? prev,
        WikiArticleState next) {
      final String? id = next.selected?.id;
      if (id != null && id != prev?.selected?.id) {
        unawaited(refresh(revisionId: id));
      }
    });
    final String? initialId = ref
        .read(wikiArticleProvider(article))
        .selected
        ?.id;
    if (initialId == null || initialId.isEmpty) {
      // No revision selected yet: not loading, just empty. Returning here
      // instead of calling refresh keeps build() free of any state write —
      // the version-switch listener above re-enters once a revision is
      // picked.
      return const RevisionContextState(loading: false);
    }
    unawaited(refresh(revisionId: initialId));
    return const RevisionContextState();
  }

  /// Re-reads the thread rooted at [revisionId] — the revision the reader
  /// is currently viewing.
  Future<void> refresh({String? revisionId}) async {
    final String? rootId = revisionId;
    if (rootId == null || rootId.isEmpty) {
      // The very first call comes from build(), before this provider's
      // state exists — a synchronous `state =` there reads uninitialized
      // state (the "circular dependency" Bad state error). scheduleMicrotask
      // defers the write until after build completes; a plain early return
      // would instead leave the loading flag stuck on for the no-selection
      // frame.
      scheduleMicrotask(() {
        if (!ref.mounted) return;
        state = state.copyWith(loading: false, notes: const <AnchoredNote>[]);
      });
      return;
    }
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentList,
        payload: <String, Object?>{'rootId': rootId},
      );
      final Object? raw = payload['comments'];
      final List<AnchoredNote> notes = raw is List
          ? raw.whereType<Map>().map(_noteToAnchored).toList(growable: false)
          : const <AnchoredNote>[];
      // State is only written after the await (provider pattern), and
      // only if this controller still lives — the autoDispose provider
      // can be torn down mid-load (WikiMergeRequestsController's rule).
      if (!ref.mounted) return;
      state = state.copyWith(notes: notes, loading: false);
    } on Exception catch (e) {
      if (ref.mounted) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  /// Maps one v3 network.Note row (comment.list's payload) to an
  /// AnchoredNote. Note's Go field names serialize as-is (Author, Node,
  /// Content, Timestamp) except its two tagged fields: the anchor lives
  /// under "anchor" (json tag, pointer with quote/prefix/suffix) and the
  /// language under "lang" — the lowercase keys the struct's own tags
  /// pin, unlike the rest.
  static AnchoredNote _noteToAnchored(Map item) {
    final Map<String, Object?> m = item.cast<String, Object?>();
    final Object? author = m['Author'];
    final Map<String, Object?> authorMap =
        author is Map ? author.cast<String, Object?>() : const <String, Object?>{};
    final Object? node = authorMap['Node'];
    final Map<String, Object?> nodeMap =
        node is Map ? node.cast<String, Object?>() : const <String, Object?>{};
    final Object? anchor = m['anchor'];
    final Map<String, Object?> anchorMap = anchor is Map
        ? anchor.cast<String, Object?>()
        : const <String, Object?>{};
    return AnchoredNote(
      authorPubkey: nodeMap['Pubkey']?.toString() ?? '',
      authorNickname: authorMap['Nickname']?.toString() ?? '',
      content: m['Content']?.toString() ?? '',
      createdAt: DateTime.tryParse(m['Timestamp']?.toString() ?? '') ??
          DateTime.fromMillisecondsSinceEpoch(0),
      anchor: WikiAnchor.fromWire(anchorMap),
    );
  }
}
