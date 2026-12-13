import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One reposter's boosts, newest first — the profile's Boosts section
/// (feed-integrity ticket 06). Backed by `post.boosts`, the read back
/// of the kind:6 acts the repost op stores; rows whose note this node
/// no longer holds are dropped server-side, so the section renders what
/// is actually on the device.
class BoostsState {
  const BoostsState({
    this.posts = const <Post>[],
    this.loading = true,
    this.hasMore = false,
    this.error,
    this.loadingMore = false,
  });

  final List<Post> posts;
  final bool loading;
  final bool hasMore;
  final String? error;
  final bool loadingMore;

  BoostsState copyWith({
    List<Post>? posts,
    bool? loading,
    bool? hasMore,
    String? error,
    bool? loadingMore,
  }) {
    return BoostsState(
      posts: posts ?? this.posts,
      loading: loading ?? this.loading,
      hasMore: hasMore ?? this.hasMore,
      error: error,
      loadingMore: loadingMore ?? this.loadingMore,
    );
  }
}

/// The boosts page size: small on purpose — the act list is a profile
/// section, not a feed.
const int boostsPageSize = 20;

/// Family-keyed by the reposter's pubkey; null resolves to self
/// server-side (the own profile's default), so the caller needs no
/// whoami round trip first.
final boostsProvider = NotifierProvider.autoDispose
    .family<BoostsController, BoostsState, String?>(
      (String? reposter) => BoostsController(reposter),
    );

class BoostsController extends Notifier<BoostsState> {
  BoostsController(this.reposter);

  /// The viewed profile's pubkey; null renders self's boosts — the
  /// backend resolves the empty key to self, so the frontend passes
  /// the null through and needs no whoami round trip first.
  final String? reposter;

  /// Same disposed-ref guard as the author-posts controller: the
  /// profile can close while a round trip is in flight.
  int _generation = 0;

  /// The last returned row's (createdAt, postId) tuple, the older-page
  /// cursor. Null while the first page is in flight or exhausted.
  ({int createdAt, String postId})? _cursor;

  @override
  BoostsState build() {
    unawaited(refresh());
    return const BoostsState();
  }

  Future<void> refresh() async {
    final generation = ++_generation;
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postBoosts,
            payload: <String, Object?>{
              if (reposter != null && reposter!.isNotEmpty)
                'reposter': reposter,
              'limit': boostsPageSize,
              '_priority': 'interactive',
            },
            // Boot-burst contention (wasm-reload ticket): the profile screen's
            // boosts section mounts inside the restore-replay window that
            // holds the single SQLite connection; the read is idempotent, so
            // re-issue instead of caching "Could not load boosts".
            retries: 2,
          );
      if (!ref.mounted || generation != _generation) return;
      final page = _parsePage(payload);
      _cursor = page.cursor;
      state = BoostsState(
        posts: page.posts,
        loading: false,
        hasMore: page.hasMore,
      );
    } catch (e) {
      if (!ref.mounted || generation != _generation) return;
      state = BoostsState(loading: false, error: e.toString());
    }
  }

  /// Fetches the next older page, appending to the held list. A no-op
  /// while a page is already loading or the tail was reached.
  Future<void> loadMore() async {
    if (state.loading || state.loadingMore || !state.hasMore) return;
    final cursor = _cursor;
    if (cursor == null) return;
    final generation = _generation;
    state = state.copyWith(loadingMore: true);
    try {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postBoosts,
            payload: <String, Object?>{
              if (reposter != null && reposter!.isNotEmpty)
                'reposter': reposter,
              'limit': boostsPageSize,
              '_priority': 'interactive',
              'before': <String, Object?>{
                'createdAt': cursor.createdAt,
                'postId': cursor.postId,
              },
            },
          );
      if (!ref.mounted || generation != _generation) return;
      final page = _parsePage(payload);
      _cursor = page.cursor;
      final held = <String, Post>{
        for (final post in state.posts) post.id: post,
        for (final post in page.posts) post.id: post,
      };
      state = state.copyWith(
        posts: held.values.toList(growable: false),
        loading: false,
        hasMore: page.hasMore,
        loadingMore: false,
      );
    } catch (e) {
      if (!ref.mounted || generation != _generation) return;
      state = state.copyWith(loadingMore: false, error: e.toString());
    }
  }
}

class _BoostsPage {
  const _BoostsPage(this.posts, this.hasMore, this.cursor);

  final List<Post> posts;
  final bool hasMore;
  final ({int createdAt, String postId})? cursor;
}

_BoostsPage _parsePage(Map<String, Object?> payload) {
  final raw = payload['posts'] as List? ?? const <dynamic>[];
  final posts = raw
      .whereType<Map>()
      .map((row) => PostSerializer.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
  final rawHasMore = payload['hasMore'];
  final hasMore = rawHasMore is bool && rawHasMore;
  final rawCursor = payload['nextCursor'];
  ({int createdAt, String postId})? cursor;
  if (rawCursor is Map) {
    final createdAt = rawCursor['createdAt'];
    final postId = rawCursor['postId'];
    if (createdAt is num && postId is String) {
      cursor = (createdAt: createdAt.toInt(), postId: postId);
    }
  }
  return _BoostsPage(posts, hasMore, cursor);
}
