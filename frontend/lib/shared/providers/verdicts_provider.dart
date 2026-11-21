import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// The block-and-report ticket 03 verdict set's client halves: the
/// author block (store tier for a person), the tag mute (reading tier
/// for a topic), and the per-author tag cross of both tiers. The three
/// controllers mirror [BlockedTagsController] deliberately — optimistic
/// update, reverted on failure, generation-superseded loads — because
/// the sheet that takes the verdict reads the optimistic state in the
/// same frame it took it.
///
/// The verdict itself lives in the backend store (the author block
/// arms the ingest gate; the mutes arm the read exclusion), the same
/// locality the tag block has: this provider is the UI's mirror, never
/// the source of truth.

/// One standing (author, tag) verdict as the list op returns it.
/// [verdict] is 'block' (store tier) or 'mute' (reading tier) — the
/// same words the schema's CHECK constraint names.
class AuthorTagVerdict {
  const AuthorTagVerdict({
    required this.authorPubkey,
    required this.tag,
    required this.verdict,
  });

  factory AuthorTagVerdict.fromWire(Map<String, Object?> m) =>
      AuthorTagVerdict(
        authorPubkey: m['authorPubkey']?.toString() ?? '',
        tag: m['tag']?.toString() ?? '',
        verdict: m['verdict']?.toString() ?? '',
      );

  final String authorPubkey;
  final String tag;
  final String verdict;

  @override
  bool operator ==(Object other) =>
      other is AuthorTagVerdict &&
      other.authorPubkey == authorPubkey &&
      other.tag == tag &&
      other.verdict == verdict;

  @override
  int get hashCode => Object.hash(authorPubkey, tag, verdict);
}

/// The blocked-author set, newest first — the same wire shape
/// moderation.mutes returns, so the just-blocked state and the settings
/// list are the same data.
final blockedAuthorsProvider =
    NotifierProvider<BlockedAuthorsController, List<String>>(
      BlockedAuthorsController.new,
    );

class BlockedAuthorsController extends Notifier<List<String>> {
  int _loadGeneration = 0;

  @override
  List<String> build() {
    Future<void>(() => _load());
    return const <String>[];
  }

  Future<void> _load() async {
    final generation = ++_loadGeneration;
    try {
      final Map<String, dynamic> resp = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postBlockedAuthors,
      );
      final List<String> pubkeys = <String>[
        for (final dynamic p in (resp['pubkeys'] as List? ?? <dynamic>[]))
          p.toString(),
      ];
      if (!ref.mounted || generation != _loadGeneration) return;
      state = pubkeys;
    } on Exception catch (e) {
      debugPrint('blocked-authors load failed: $e');
    }
  }

  /// Blocks the author: the backend purges their held content (own
  /// posts excepted) and arms the ingest gate. Optimistic, reverted on
  /// failure.
  Future<bool> blockAuthor(String pubkey) async {
    if (pubkey.isEmpty || state.contains(pubkey)) {
      return state.contains(pubkey);
    }
    ++_loadGeneration;
    final List<String> previous = state;
    state = <String>[...state, pubkey];
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postBlockAuthor,
        payload: <String, Object?>{'pubkey': pubkey},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('blocked-authors persist failed: $e');
      return false;
    }
  }

  /// Unblocks (lossy: nothing arrived or stayed during the block, so
  /// the author starts cold). Same optimistic shape.
  Future<bool> unblockAuthor(String pubkey) async {
    ++_loadGeneration;
    final List<String> previous = state;
    state = state.where((p) => p != pubkey).toList();
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postUnblockAuthor,
        payload: <String, Object?>{'pubkey': pubkey},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('blocked-authors unblock failed: $e');
      return false;
    }
  }
}

/// The muted-tag set, newest first — the reading tier for a topic.
final mutedTagsProvider =
    NotifierProvider<MutedTagsController, List<String>>(
      MutedTagsController.new,
    );

class MutedTagsController extends Notifier<List<String>> {
  int _loadGeneration = 0;

  @override
  List<String> build() {
    Future<void>(() => _load());
    return const <String>[];
  }

  Future<void> _load() async {
    final generation = ++_loadGeneration;
    try {
      final Map<String, dynamic> resp = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postMutedTags,
      );
      final List<String> tags = <String>[
        for (final dynamic t in (resp['tags'] as List? ?? <dynamic>[]))
          t.toString(),
      ];
      if (!ref.mounted || generation != _loadGeneration) return;
      state = tags;
    } on Exception catch (e) {
      debugPrint('muted-tags load failed: $e');
    }
  }

  /// Mutes the tag: arrivals refused, held rows read-excluded, nothing
  /// deleted — an unmute is not lossy. Optimistic, reverted on failure.
  Future<bool> muteTag(String tag) async {
    final String t = tag.trim().toLowerCase();
    if (t.isEmpty || state.contains(t)) return state.contains(t);
    ++_loadGeneration;
    final List<String> previous = state;
    state = <String>[...state, t];
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postMuteTag,
        payload: <String, Object?>{'tag': t},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('muted-tags persist failed: $e');
      return false;
    }
  }

  /// Unmutes (not lossy: held rows never left, so they re-appear).
  Future<bool> unmuteTag(String tag) async {
    final String t = tag.trim().toLowerCase();
    ++_loadGeneration;
    final List<String> previous = state;
    state = state.where((x) => x != t).toList();
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postUnmuteTag,
        payload: <String, Object?>{'tag': t},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('muted-tags unmute failed: $e');
      return false;
    }
  }
}

/// The (author, tag) cross verdicts, both tiers, newest first.
final authorTagVerdictsProvider =
    NotifierProvider<AuthorTagVerdictsController, List<AuthorTagVerdict>>(
      AuthorTagVerdictsController.new,
    );

class AuthorTagVerdictsController extends Notifier<List<AuthorTagVerdict>> {
  int _loadGeneration = 0;

  @override
  List<AuthorTagVerdict> build() {
    Future<void>(() => _load());
    return const <AuthorTagVerdict>[];
  }

  Future<void> _load() async {
    final generation = ++_loadGeneration;
    try {
      final Map<String, dynamic> resp = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postAuthorTagVerdicts,
      );
      final List<AuthorTagVerdict> verdicts = <AuthorTagVerdict>[
        for (final dynamic v in (resp['verdicts'] as List? ?? <dynamic>[]))
          AuthorTagVerdict.fromWire((v as Map).cast<String, Object?>()),
      ];
      if (!ref.mounted || generation != _loadGeneration) return;
      state = verdicts;
    } on Exception catch (e) {
      debugPrint('author-tag verdicts load failed: $e');
    }
  }

  bool hasVerdict(String author, String tag, String verdict) => state.contains(
        AuthorTagVerdict(authorPubkey: author, tag: tag, verdict: verdict),
      );

  /// Blocks the cross: purge (the author's held notes carrying the tag)
  /// plus the ingest gate, scoped to the (author, tag) cell. Optimistic.
  Future<bool> blockTagFrom(String author, String tag) =>
      _mutate(author, tag, 'block', BackendEndpoints.postBlockTagFrom);

  /// Mutes the cross: the reading tier scoped to the cell. Optimistic.
  Future<bool> muteTagFrom(String author, String tag) =>
      _mutate(author, tag, 'mute', BackendEndpoints.postMuteTagFrom);

  /// Removes the cross's block verdict (lossy like every store tier's
  /// reversal). A standing mute row for the same cross is untouched.
  Future<bool> unblockTagFrom(String author, String tag) =>
      _revert(author, tag, 'block', BackendEndpoints.postUnblockTagFrom);

  /// Removes the cross's mute verdict (not lossy). A standing block
  /// row for the same cross is untouched.
  Future<bool> unmuteTagFrom(String author, String tag) =>
      _revert(author, tag, 'mute', BackendEndpoints.postUnmuteTagFrom);

  Future<bool> _mutate(
    String author,
    String tag,
    String verdict,
    String op,
  ) async {
    final String t = tag.trim().toLowerCase();
    if (author.isEmpty || t.isEmpty || hasVerdict(author, t, verdict)) {
      return hasVerdict(author, t, verdict);
    }
    ++_loadGeneration;
    final List<AuthorTagVerdict> previous = state;
    state = <AuthorTagVerdict>[
      AuthorTagVerdict(authorPubkey: author, tag: t, verdict: verdict),
      ...state,
    ];
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: op,
        payload: <String, Object?>{'pubkey': author, 'tag': t},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('author-tag verdict persist failed: $e');
      return false;
    }
  }

  Future<bool> _revert(
    String author,
    String tag,
    String verdict,
    String op,
  ) async {
    final String t = tag.trim().toLowerCase();
    ++_loadGeneration;
    final List<AuthorTagVerdict> previous = state;
    state = state
        .where(
          (v) =>
              !(v.authorPubkey == author && v.tag == t && v.verdict == verdict),
        )
        .toList();
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: op,
        payload: <String, Object?>{'pubkey': author, 'tag': t},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('author-tag verdict revert failed: $e');
      return false;
    }
  }
}
