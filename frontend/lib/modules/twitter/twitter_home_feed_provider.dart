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
    unawaited(_requestFeed());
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

  Future<void> _requestFeed() async {
    final int generation = ++_refreshGeneration;
    try {
      final HyfaeEngine engine = ref.read(engineProvider);

      final Map<String, Object?> followed = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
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
          );
          if (!_stillCurrent(generation)) return;
          posts.addAll(_parsePosts(payload));
          hidden = _widerHidden(
            hidden,
            HiddenFeedSummary.fromJson(payload['hidden']),
          );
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
            },
          );
          if (!_stillCurrent(generation)) return;
          posts.addAll(_parsePosts(payload));
          hidden = _widerHidden(
            hidden,
            HiddenFeedSummary.fromJson(payload['hidden']),
          );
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

  static List<Post> _mergePosts(List<Post> posts) {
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

  static HiddenFeedSummary _widerHidden(
    HiddenFeedSummary current,
    HiddenFeedSummary candidate,
  ) {
    return candidate.total > current.total ? candidate : current;
  }
}
