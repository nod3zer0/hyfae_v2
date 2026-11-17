import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import 'feed_page_size.dart';
import 'hidden_feed_summary.dart';
import 'twitter_feed_provider.dart';
import 'twitter_multi_tag_feed_provider.dart';

/// Home is the union surface: posts from people the viewer follows plus
/// posts carrying any subscribed tag. Friends stays the follow-only
/// slice, so Home is where the two interests merge.
///
/// The backend's post.feed op cannot express the union in one request
/// (Authors is an intersection with Tag, not an OR), so this provider
/// issues the two bounded reads and merges them client-side: dedup by
/// note id, newest-first, one page.

final twitterHomeFeedProvider = NotifierProvider.autoDispose
    .family<TwitterHomeFeedController, TwitterFeedState, MultiTagFeedKey>(
      (MultiTagFeedKey key) => TwitterHomeFeedController(key.tags),
    );

class TwitterHomeFeedController extends Notifier<TwitterFeedState> {
  TwitterHomeFeedController(this.tags);

  final List<String> tags;

  int _pageSize = defaultFeedPageSize;
  int _refreshGeneration = 0;

  @override
  TwitterFeedState build() {
    // The build-time request widens (the tag slice's own pattern): a
    // fresh node's subscribed tags read empty until the tags REQ
    // delivers, and the widen pulls the relays' answer on the first
    // open. refresh() never widens — the standing tags REQ is the
    // continuous source, widen is the cold-start fallback
    // (network-pooling ticket 11, bug 01).
    unawaited(_requestFeed(widen: true));
    // Network-pooling ticket 11 (bug 02): the slice keeps its loaded
    // state across navigation — re-entering a tab re-renders instantly
    // from the held page instead of a blank re-fetch.
    ref.keepAlive();
    return const TwitterFeedState(posts: <Post>[], loading: true);
  }

  void setPageSize(int size) {
    if (size <= _pageSize) {
      _pageSize = size;
      return;
    }
    _pageSize = size;
    unawaited(refresh());
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestFeed();
  }

  Future<void> _requestFeed({bool widen = false}) async {
    final int generation = ++_refreshGeneration;
    try {
      final HyfaeEngine engine = ref.read(engineProvider);

      final Map<String, Object?> followed = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
        timeout: const Duration(seconds: 8),
      );
      if (!_stillCurrent(generation)) return;
      final List<String> authors = (followed['pubkeys'] as List? ?? <String>[])
          .map((dynamic pk) => pk as String)
          .toList();

      final List<Post> posts = <Post>[];
      HiddenFeedSummary hidden = const HiddenFeedSummary();

      if (authors.isEmpty && tags.isEmpty) {
        final Map<String, Object?> payload = await EngineHelper.sendQuery(
          engine: engine,
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.twitterFeedGet,
          payload: <String, Object?>{'limit': _pageSize},
          timeout: const Duration(seconds: 12),
        );
        if (!_stillCurrent(generation)) return;
        posts.addAll(_parsePosts(payload));
        hidden = HiddenFeedSummary.fromJson(payload['hidden']);
      } else {
        if (authors.isNotEmpty) {
          final Map<String, Object?> payload = await EngineHelper.sendQuery(
            engine: engine,
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.twitterFeedGet,
            payload: <String, Object?>{'authors': authors, 'limit': _pageSize},
            timeout: const Duration(seconds: 12),
          );
          if (!_stillCurrent(generation)) return;
          posts.addAll(_parsePosts(payload));
          if (tags.isEmpty) {
            hidden = HiddenFeedSummary.fromJson(payload['hidden']);
          }
          // With both scopes, their hidden sets can overlap, so neither
          // response's count is a truthfully scoped Home total.
        }
        if (tags.isNotEmpty) {
          final Map<String, Object?> payload = await EngineHelper.sendQuery(
            engine: engine,
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.twitterFeedGet,
            payload: <String, Object?>{
              'tags': tags,
              'matchAll': false,
              'limit': _pageSize,
              // The cold-start fallback (network-pooling ticket 11,
              // bug 01): pulls the relays' tagged answer on the first
              // open, while the standing tags REQ is the continuous
              // source afterwards.
              if (widen) 'widen': true,
            },
            timeout: const Duration(seconds: 12),
          );
          if (!_stillCurrent(generation)) return;
          posts.addAll(_parsePosts(payload));
          if (authors.isEmpty) {
            hidden = HiddenFeedSummary.fromJson(payload['hidden']);
          }
        }
      }

      final List<Post> merged = _mergePosts(posts);
      if (!_stillCurrent(generation)) return;
      state = state.copyWith(posts: merged, loading: false, hidden: hidden);
    } catch (error) {
      debugPrint('twitter home feed refresh failed: $error');
      if (_stillCurrent(generation)) {
        state = state.copyWith(posts: <Post>[], loading: false);
      }
    }
  }

  bool _stillCurrent(int generation) =>
      ref.mounted && generation == _refreshGeneration;

  static List<Post> _parsePosts(Map<String, Object?> payload) {
    final List<dynamic> rawPosts = payload['posts'] as List? ?? <dynamic>[];
    return rawPosts
        .map(
          (dynamic raw) =>
              PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
        )
        .toList(growable: false);
  }

  /// Dedup by note id (the two reads overlap on followed authors who
  /// also carry the tag), then newest-first — the same ordering every
  /// slice's backend composition supplies, so the merge never re-orders
  /// a scope against itself.
  List<Post> _mergePosts(List<Post> posts) {
    final Map<String, Post> byId = <String, Post>{};
    for (final Post post in posts) {
      byId[post.id] = post;
    }
    final List<Post> merged = byId.values.toList(growable: false)
      ..sort((Post a, Post b) {
        final int byTime = b.timestamp.compareTo(a.timestamp);
        if (byTime != 0) return byTime;
        return b.id.compareTo(a.id);
      });
    return merged;
  }
}
