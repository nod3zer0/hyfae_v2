import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// The tag-block verdicts (wayfinder ticket 03): a personal, local-only
/// list of tags whose content is never stored on this device. The
/// backend enforces the verdict at the ingest gate (nothing carrying a
/// blocked tag is ever saved); this provider is the frontend's mirror
/// for the UI surfaces — the census rows' struck-through rendering,
/// the tag browser's blocked section, and the mutual exclusion with
/// pinned tags (blocking unpins; a tag cannot be both).
///
/// Not device-local storage like pinned tags: the verdict itself lives
/// in the backend store (it must, to gate ingest), so this provider
/// reads it back through post.tagCounts' blocked list and writes it
/// through post.blockTag / post.unblockTag.
final blockedTagsProvider =
    NotifierProvider<BlockedTagsController, List<String>>(
  BlockedTagsController.new,
);

class BlockedTagsController extends Notifier<List<String>> {
  // The load-generation rule (the comment thread's own fix): _load runs
  // a 4s engine query, and a block/unblock during that window left the
  // load's write landing AFTER the optimistic mutation - silently
  // reverting the UI to the stale backend list until the next reload
  // (the backend held the true verdict; only the UI lied). A mutation
  // bumps the generation, so the in-flight load's write is dropped.
  int _loadGeneration = 0;

  @override
  List<String> build() {
    unawaited(_load());
    return const <String>[];
  }

  Future<void> _load() async {
    final generation = ++_loadGeneration;
    try {
      final Map<String, dynamic> resp = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postTagCounts,
        payload: <String, Object?>{'prefix': ''},
      );
      final List<String> blocked = <String>[
        for (final dynamic t in (resp['blocked'] as List? ?? <dynamic>[]))
          t.toString(),
      ];
      if (!ref.mounted || generation != _loadGeneration) return;
      state = blocked;
    } on Exception catch (e) {
      // A failed read leaves the list empty; blocking again rewrites it.
      debugPrint('blocked-tags load failed: $e');
    }
  }

  /// Blocks a tag: the backend purges held content (own posts excepted)
  /// and arms the ingest gate. Optimistic update, reverted on failure,
  /// so the UI never claims a block the store does not hold. The
  /// caller's surfaces (feed, census) refresh through their own
  /// invalidations; this provider's state is what they read.
  Future<bool> blockTag(String tag) async {
    if (tag.isEmpty || state.contains(tag)) return state.contains(tag);
    // Supersede any in-flight load: the optimistic write below is the
    // freshest verdict the UI will see until the next explicit load.
    ++_loadGeneration;
    final List<String> previous = state;
    state = <String>[...state, tag];
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postBlockTag,
        payload: <String, Object?>{'tag': tag},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('blocked-tags persist failed: $e');
      return false;
    }
  }

  /// Unblocks a tag (lossy: nothing carrying it was stored during the
  /// block, so it starts cold). Same optimistic shape as blockTag.
  Future<bool> unblockTag(String tag) async {
    // Same supersede rule as blockTag.
    ++_loadGeneration;
    final List<String> previous = state;
    state = state.where((t) => t != tag).toList();
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postUnblockTag,
        payload: <String, Object?>{'tag': tag},
      );
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('blocked-tags unblock failed: $e');
      return false;
    }
  }
}
