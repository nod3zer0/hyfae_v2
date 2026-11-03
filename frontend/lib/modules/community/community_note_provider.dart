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
///
/// Fact-checks ticket 06 wrapped the wire rows: community.list now
/// answers community.NoteVerdict — the note plus this viewer's tally
/// and tier ("hidden", "plain", or "prominent" — the reader's own
/// graph's verdict, never a global one). fromWire accepts both the
/// wrapped and the bare note shape.
class CommunityNoteView {
  const CommunityNoteView({
    required this.postId,
    required this.authorPubkey,
    required this.content,
    required this.anchor,
    required this.createdAt,
    this.tally = 0,
    this.tier = '',
    this.dissentersApproving = const <String>[],
  });

  factory CommunityNoteView.fromWire(Map<String, Object?> m) {
    // The NoteVerdict wrapper: {note, tally, tier, dissentersApproving}.
    final Map<String, Object?> verdict =
        (m['note'] as Map?)?.cast<String, Object?>() ?? m;
    final Object? anchor = verdict['anchor'];
    return CommunityNoteView(
      postId: verdict['postId']?.toString() ?? '',
      authorPubkey: verdict['authorPubkey']?.toString() ?? '',
      content: verdict['content']?.toString() ?? '',
      anchor: anchor is Map
          ? WikiAnchor.fromWire(anchor.cast<String, Object?>())
          : null,
      createdAt: DateTime.fromMillisecondsSinceEpoch(
          1000 * (verdict['createdAt'] as int? ?? 0)),
      tally: (m['tally'] as num?)?.toDouble() ?? 0,
      tier: m['tier']?.toString() ?? '',
      dissentersApproving:
          (m['dissentersApproving'] as List?)?.whereType<String>().toList() ??
              const <String>[],
    );
  }

  final String postId;
  final String authorPubkey;
  final String content;

  /// The note's text-span anchor into the post's prose; null on a
  /// whole-post note.
  final WikiAnchor? anchor;

  final DateTime createdAt;

  /// This viewer's WoT-weighted support tally for the note — the
  /// number behind the tier, kept for detail surfaces that want it.
  final double tally;

  /// The viewer's verdict tier: "prominent", "plain", or "hidden".
  /// Empty when the list path carried no verdict (a bare note row).
  final String tier;

  /// The author's feedback line's material (subjective-logic ticket
  /// 10): the supporters of this check who habitually disagree WITH
  /// THE AUTHOR. Populated only when the viewer is the author — for
  /// everyone else the field stays empty and the line never renders.
  /// Counted, not resolved: the copy says how many, never who.
  final List<String> dissentersApproving;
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
        // Ticket 07: store-local read — a timeout is a dropped/congested
        // answer, so the retry asks again instead of just waiting longer.
        retries: 2,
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

  /// Casts this viewer's verdict on one note as a check of the post
  /// (fact-checks ticket 06, kind:8823): the vote federates, so every
  /// node's tally — including this one's, which counts the voter's
  /// own vote at full weight — can move the note's tier. Refreshes so
  /// the caller's tiers re-render from the new tally.
  Future<void> vote(CommunityNoteView note, bool agree) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.communityModule,
      operation: BackendEndpoints.communityVote,
      payload: <String, Object?>{
        'postId': postId,
        'target': 'note',
        'checkAuthor': note.authorPubkey,
        'agree': agree,
      },
    );
    await refresh();
  }
}
